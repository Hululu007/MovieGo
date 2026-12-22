package moviego

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// BridgeState is the lifecycle state of the bridge service process.
type BridgeState string

const (
	BridgeStopped  BridgeState = "stopped"
	BridgeStarting BridgeState = "starting"
	BridgeRunning  BridgeState = "running"
	BridgeFailed   BridgeState = "failed"
)

// BridgeStatus is a snapshot of the bridge service for the UI.
type BridgeStatus struct {
	State       BridgeState
	Port        int
	JavaPath    string
	JavaVersion string
	LastError   string
	BridgeDir   string
	LogPath     string
}

// BridgeError is a structured failure returned by the bridge service.
type BridgeError struct {
	Message    string
	Stage      string
	Detail     string
	HTTPStatus int
}

func (e *BridgeError) Error() string { return e.Message }

type bridgeProc struct {
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	logFile   *os.File
	ready     chan struct{}
	readyDone bool
	done      chan struct{}
	stopping  bool
}

// Bridge manages the companion companion process and talks to its HTTP RPC server.
type Bridge struct {
	mu       sync.Mutex
	resDir   string
	dataDir  string
	distDir  string
	javaPath string
	javaVer  string
	proc     *bridgeProc
	port     int
	state    BridgeState
	lastErr  string
	logPath  string
	client   *http.Client
	seq      atomic.Int64
	closed   bool
	paused   bool
	// resumeCh is closed by Resume or Close to wake calls waiting in Start
	// while paused for an update.
	resumeCh chan struct{}
}

var javaVersionRe = regexp.MustCompile(`version "([^"]+)"`)

// NewBridge creates a bridge manager. resDir is the app's resources directory.
func NewBridge(resDir, dataDir string) *Bridge {
	return &Bridge{
		resDir:  resDir,
		dataDir: dataDir,
		state:   BridgeStopped,
		client:  &http.Client{},
		logPath: filepath.Join(dataDir, "logs", "bridge.log"),
	}
}

func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(exe)
}

func hasBridgeJar(dir string) bool {
	if dir == "" {
		return false
	}
	st, err := os.Stat(filepath.Join(dir, "companion-service.jar"))
	return err == nil && !st.IsDir()
}

// resolveBridgeDirLocked finds the directory that holds companion-service.jar.
func (b *Bridge) resolveBridgeDirLocked() string {
	if b.distDir != "" && hasBridgeJar(b.distDir) {
		return b.distDir
	}
	var candidates []string
	if env := strings.TrimSpace(os.Getenv("MOVIEGO_BRIDGE")); env != "" {
		candidates = append(candidates, env)
	}
	candidates = append(candidates,
		filepath.Join(b.resDir, "bridge"),
		filepath.Join(b.resDir, "bridge", "dist"),
		b.resDir,
		filepath.Join(exeDir(), "bridge"),
		filepath.Join(exeDir(), "bridge", "dist"),
	)
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(wd, "bridge", "dist"),
			filepath.Join(wd, "bridge"),
			filepath.Join(wd, "resources", "bridge"),
		)
	}
	for _, c := range candidates {
		if hasBridgeJar(c) {
			if abs, err := filepath.Abs(c); err == nil {
				c = abs
			}
			b.distDir = c
			return c
		}
	}
	return ""
}

// resolveJavaLocked finds a Java 25+ executable.
func (b *Bridge) resolveJavaLocked() (string, string) {
	if b.javaPath != "" {
		return b.javaPath, b.javaVer
	}
	javaName := "java"
	if runtime.GOOS == "windows" {
		javaName = "java.exe"
	}
	var candidates []string
	if env := strings.TrimSpace(os.Getenv("MOVIEGO_JAVA")); env != "" {
		candidates = append(candidates, env)
	}
	if jh := strings.TrimSpace(os.Getenv("JAVA_HOME")); jh != "" {
		candidates = append(candidates, filepath.Join(jh, "bin", javaName))
	}
	for _, base := range []string{
		filepath.Join(b.resDir, "runtime", "jre"),
		filepath.Join(exeDir(), "runtime", "jre"),
		filepath.Join(b.resDir, "runtime"),
		filepath.Join(exeDir(), "runtime"),
	} {
		candidates = append(candidates, filepath.Join(base, "bin", javaName))
	}
	if p, err := exec.LookPath(javaName); err == nil {
		candidates = append(candidates, p)
	}
	if runtime.GOOS == "windows" {
		for _, base := range []string{`C:\Program Files\Java`, `C:\Program Files\Eclipse Adoptium`, `C:\Program Files\Microsoft`} {
			if entries, err := os.ReadDir(base); err == nil {
				for _, e := range entries {
					if e.IsDir() {
						candidates = append(candidates, filepath.Join(base, e.Name(), "bin", javaName))
					}
				}
			}
		}
	}
	seen := map[string]bool{}
	var bestPath, bestVer string
	bestMajor := 0
	for _, cand := range candidates {
		if cand == "" || seen[cand] {
			continue
		}
		seen[cand] = true
		st, err := os.Stat(cand)
		if err != nil || st.IsDir() {
			continue
		}
		major, ver := javaMajor(cand)
		if major >= 25 && major > bestMajor {
			bestPath, bestVer, bestMajor = cand, ver, major
		}
	}
	if bestPath != "" {
		b.javaPath, b.javaVer = bestPath, bestVer
	}
	return bestPath, bestVer
}

func javaMajor(path string) (int, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-version")
	// Probing candidates must not flash a console window on Windows.
	cmd.SysProcAttr = bridgeSysProcAttr()
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return 0, ""
	}
	m := javaVersionRe.FindStringSubmatch(out.String())
	if len(m) < 2 {
		return 0, ""
	}
	ver := m[1]
	return javaMajorFromVersion(ver), ver
}

// javaMajorFromVersion parses the major version from a java -version string.
func javaMajorFromVersion(ver string) int {
	if strings.HasPrefix(ver, "1.") {
		parts := strings.Split(ver[2:], ".")
		if len(parts) > 0 {
			n, _ := strconv.Atoi(parts[0])
			return n
		}
		return 0
	}
	parts := strings.SplitN(ver, ".", 2)
	parts2 := strings.SplitN(parts[0], "-", 2)
	n, _ := strconv.Atoi(parts2[0])
	return n
}

// Status returns a snapshot of the bridge state.
func (b *Bridge) Status() BridgeStatus {
	b.mu.Lock()
	defer b.mu.Unlock()
	return BridgeStatus{
		State:       b.state,
		Port:        b.port,
		JavaPath:    b.javaPath,
		JavaVersion: b.javaVer,
		LastError:   b.lastErr,
		BridgeDir:   b.distDir,
		LogPath:     b.logPath,
	}
}

// IsRunning reports whether the RPC server is ready.
func (b *Bridge) IsRunning() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.state == BridgeRunning && b.port != 0
}

// BaseURL returns the RPC base URL when running.
func (b *Bridge) BaseURL() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.state != BridgeRunning || b.port == 0 {
		return ""
	}
	return "http://127.0.0.1:" + strconv.Itoa(b.port)
}

// Start launches the bridge service if it is not already running. While the
// bridge is paused for an update it waits for the pause to end, so callers
// during an update download do not fail; if the update installs, the app
// restarts before that matters.
func (b *Bridge) Start() error {
	b.mu.Lock()
	for b.paused && !b.closed {
		ch := b.resumeCh
		b.mu.Unlock()
		<-ch
		b.mu.Lock()
	}
	if b.closed {
		b.mu.Unlock()
		return errors.New("应用正在退出")
	}
	if b.state == BridgeRunning && b.port != 0 {
		b.mu.Unlock()
		return nil
	}
	if b.state == BridgeStarting && b.proc != nil {
		ready := b.proc.ready
		b.mu.Unlock()
		timer := time.NewTimer(45 * time.Second)
		defer timer.Stop()
		select {
		case <-ready:
		case <-timer.C:
			return errors.New("桥接服务启动超时")
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.state == BridgeRunning {
			return nil
		}
		if b.lastErr != "" {
			return errors.New(b.lastErr)
		}
		return errors.New("桥接服务启动失败")
	}
	proc, err := b.launchLocked()
	b.mu.Unlock()
	if err != nil {
		return err
	}
	timer := time.NewTimer(40 * time.Second)
	defer timer.Stop()
	timedOut := false
	select {
	case <-proc.ready:
	case <-timer.C:
		timedOut = true
	}
	b.mu.Lock()
	if timedOut && b.proc == proc && b.state == BridgeStarting {
		b.state = BridgeFailed
		b.lastErr = "桥接服务启动超时"
		if proc.cmd.Process != nil {
			_ = proc.cmd.Process.Kill()
		}
		if !proc.readyDone {
			proc.readyDone = true
			close(proc.ready)
		}
	}
	defer b.mu.Unlock()
	if b.state == BridgeRunning {
		return nil
	}
	if b.lastErr != "" {
		return errors.New(b.lastErr)
	}
	return errors.New("桥接服务启动失败")
}

func (b *Bridge) launchLocked() (*bridgeProc, error) {
	fail := func(msg string) (*bridgeProc, error) {
		b.state = BridgeFailed
		b.lastErr = msg
		return nil, errors.New(msg)
	}
	distDir := b.resolveBridgeDirLocked()
	if distDir == "" {
		return fail("未找到桥接组件（companion-service.jar）")
	}
	javaPath, javaVer := b.resolveJavaLocked()
	if javaPath == "" {
		return fail("未找到 Java 25 或更高版本的运行时，请安装 JRE 并加入 PATH")
	}
	b.javaVer = javaVer
	_ = os.MkdirAll(filepath.Dir(b.logPath), 0o755)
	logFile, err := os.OpenFile(b.logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		logFile = nil
	}
	major := javaMajorFromVersion(javaVer)
	args := []string{
		"-Xms16m", "-Xmx768m", "-XX:MaxMetaspaceSize=128m", "-XX:+UseSerialGC",
		"-Dfile.encoding=UTF-8",
	}
	if major < 24 {
		args = append(args, "-Djava.security.manager=allow")
	}
	args = append(args,
		"-jar", filepath.Join(distDir, "companion-service.jar"),
		"--port=0",
		"--stdin-watch=on",
		fmt.Sprintf("--parent-pid=%d", os.Getpid()),
	)
	cmd := exec.Command(javaPath, args...)
	cmd.Dir = distDir
	cmd.SysProcAttr = bridgeSysProcAttr()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fail("无法创建桥接输出管道: " + err.Error())
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return fail("无法创建桥接输出管道: " + err.Error())
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fail("无法创建桥接输入管道: " + err.Error())
	}
	if err := cmd.Start(); err != nil {
		return fail("启动桥接服务失败: " + err.Error())
	}
	proc := &bridgeProc{cmd: cmd, stdin: stdin, logFile: logFile, ready: make(chan struct{}), done: make(chan struct{})}
	b.proc = proc
	b.port = 0
	b.state = BridgeStarting
	b.lastErr = ""

	writeLog := func(line string) {
		if logFile != nil {
			fmt.Fprintf(logFile, "[%s] %s\n", time.Now().Format("15:04:05"), line)
		}
	}
	go func() {
		defer close(proc.done)
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for sc.Scan() {
			line := sc.Text()
			writeLog(line)
			if idx := strings.Index(line, "[COMPANION_READY] PORT="); idx >= 0 {
				portStr := strings.TrimSpace(line[idx+len("[COMPANION_READY] PORT="):])
				if n, err := strconv.Atoi(portStr); err == nil && n > 0 {
					b.mu.Lock()
					if b.proc == proc && b.state == BridgeStarting {
						b.port = n
						b.state = BridgeRunning
						b.lastErr = ""
						if !proc.readyDone {
							proc.readyDone = true
							close(proc.ready)
						}
					}
					b.mu.Unlock()
				}
			}
		}
		// stdout closed: wait for the process and publish the exit.
		waitErr := cmd.Wait()
		b.mu.Lock()
		if b.proc == proc {
			if proc.logFile != nil {
				_ = proc.logFile.Close()
				proc.logFile = nil
			}
			if proc.stdin != nil {
				_ = proc.stdin.Close()
				proc.stdin = nil
			}
			b.proc = nil
			b.port = 0
			if b.state == BridgeStarting {
				b.state = BridgeFailed
				b.lastErr = "桥接服务启动失败"
				if waitErr != nil {
					b.lastErr += "：" + waitErr.Error()
				}
				if tail := b.logTailLocked(4); tail != "" {
					b.lastErr += "（" + tail + "）"
				}
			} else if b.state == BridgeRunning && !proc.stopping {
				b.state = BridgeFailed
				b.lastErr = "桥接服务意外退出"
			} else if proc.stopping {
				b.state = BridgeStopped
			}
			if !proc.readyDone {
				proc.readyDone = true
				close(proc.ready)
			}
		}
		b.mu.Unlock()
	}()
	go func() {
		sc := bufio.NewScanner(stderr)
		sc.Buffer(make([]byte, 0, 16*1024), 256*1024)
		for sc.Scan() {
			writeLog("[stderr] " + sc.Text())
		}
	}()
	return proc, nil
}

func (b *Bridge) logTailLocked(lines int) string {
	data, err := os.ReadFile(b.logPath)
	if err != nil {
		return ""
	}
	all := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(all) > lines {
		all = all[len(all)-lines:]
	}
	var out []string
	for _, l := range all {
		if i := strings.Index(l, "] "); i > 0 && strings.HasPrefix(l, "[") {
			l = l[i+2:]
		}
		out = append(out, strings.TrimSpace(l))
	}
	return strings.Join(out, " | ")
}

// Stop shuts the bridge service down.
func (b *Bridge) Stop() {
	b.mu.Lock()
	proc := b.proc
	base := ""
	if b.port != 0 {
		base = "http://127.0.0.1:" + strconv.Itoa(b.port)
	}
	if proc != nil {
		proc.stopping = true
	}
	b.mu.Unlock()

	if base != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, base+"/shutdown", nil)
		if resp, err := (&http.Client{}).Do(req); err == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
		cancel()
	}
	if proc == nil {
		b.mu.Lock()
		if b.state != BridgeFailed {
			b.state = BridgeStopped
		}
		b.mu.Unlock()
		return
	}
	if proc.stdin != nil {
		_ = proc.stdin.Close()
	}
	select {
	case <-proc.done:
	case <-time.After(3500 * time.Millisecond):
		if proc.cmd.Process != nil {
			_ = proc.cmd.Process.Kill()
		}
		select {
		case <-proc.done:
		case <-time.After(2 * time.Second):
		}
	}
	b.mu.Lock()
	if b.proc == proc {
		b.proc = nil
		b.port = 0
		b.state = BridgeStopped
	}
	b.mu.Unlock()
}

// Close stops the bridge and refuses later starts. Used when the app quits.
func (b *Bridge) Close() {
	b.mu.Lock()
	b.closed = true
	b.wakePausedLocked()
	b.mu.Unlock()
	b.Stop()
}

// PauseForUpdate stops the bridge and keeps it from starting again until
// Resume. The service runs from files in the install directory (its jar,
// the bundled runtime, and its working directory is the bridge folder),
// which Windows cannot replace while the service runs, so an in-place
// update needs it stopped first.
func (b *Bridge) PauseForUpdate() {
	b.mu.Lock()
	if !b.paused {
		b.paused = true
		b.resumeCh = make(chan struct{})
	}
	b.mu.Unlock()
	b.Stop()
}

// Resume lets Start launch the bridge again after PauseForUpdate.
func (b *Bridge) Resume() {
	b.mu.Lock()
	b.paused = false
	b.wakePausedLocked()
	b.mu.Unlock()
}

// wakePausedLocked wakes calls waiting in Start while paused. b.mu is held.
func (b *Bridge) wakePausedLocked() {
	if b.resumeCh != nil {
		close(b.resumeCh)
		b.resumeCh = nil
	}
}

// Health checks the bridge's /health endpoint.
func (b *Bridge) Health(ctx context.Context) error {
	base := b.BaseURL()
	if base == "" {
		return errors.New("桥接服务未运行")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/health", nil)
	if err != nil {
		return err
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != 200 {
		return fmt.Errorf("健康检查返回 %d", resp.StatusCode)
	}
	return nil
}

// Reset releases all spiders and class loaders in the running bridge.
func (b *Bridge) Reset(ctx context.Context) error {
	base := b.BaseURL()
	if base == "" {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/spider/reset", strings.NewReader("{}"))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	return nil
}

// Call runs one spider RPC through POST /spider/call.
func (b *Bridge) Call(ctx context.Context, site Site, method string, params map[string]string, timeout time.Duration) (string, error) {
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	if err := b.Start(); err != nil {
		return "", err
	}
	base := b.BaseURL()
	if base == "" {
		return "", errors.New("桥接服务未就绪")
	}
	flags, _ := json.Marshal(emptyIfNil(site.Flags))
	body := map[string]string{
		"siteKey":     site.Key,
		"originalKey": site.OriginalKey,
		"flags":       string(flags),
		"rules":       "[]",
		"ads":         "[]",
		"api":         site.API,
		"ext":         site.Ext,
		"jar":         site.Jar,
		"method":      method,
		"rpcId":       fmt.Sprintf("%s@%s#%d", method, site.Key, b.seq.Add(1)),
		"timeoutMs":   strconv.FormatInt(timeout.Milliseconds(), 10),
	}
	for k, v := range params {
		body[k] = v
	}
	payload, _ := json.Marshal(body)
	reqCtx, cancel := context.WithTimeout(ctx, timeout+12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, base+"/spider/call", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(reqCtx.Err(), context.DeadlineExceeded) {
			return "", &BridgeError{Message: "站源请求超时，请稍后重试", Stage: "timeout"}
		}
		return "", &BridgeError{Message: "无法连接站源服务，请重试", Stage: "transport", Detail: err.Error()}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return "", &BridgeError{Message: "读取站源服务响应失败", Stage: "transport", Detail: err.Error()}
	}
	var envelope map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&envelope); err != nil {
		return "", &BridgeError{Message: "站源服务响应格式无效", Stage: "service", Detail: string(data)}
	}
	if code := asInt(envelope["code"], -1); code == 0 {
		raw := envelope["data"]
		switch t := raw.(type) {
		case string:
			return t, nil
		case nil:
			return "", nil
		default:
			out, _ := json.Marshal(t)
			return string(out), nil
		}
	}
	be := &BridgeError{
		Stage:      mapStr(envelope, "stage"),
		Detail:     mapStr(envelope, "detail"),
		HTTPStatus: resp.StatusCode,
	}
	if be.Stage == "" && resp.StatusCode == 504 {
		be.Stage = "timeout"
	}
	serverMsg := mapStr(envelope, "error")
	switch be.Stage {
	case "timeout":
		be.Message = "站源请求超时，请稍后重试"
	case "class", "init", "instantiate", "decrypt", "dex2jar", "download", "resolve", "md5":
		be.Message = "站点插件加载失败，请重试或更换站源"
	case "empty", "upstream", "interaction":
		if be.Detail != "" {
			be.Message = be.Detail
		} else if be.Stage == "interaction" {
			be.Message = "站点需要在弹窗中完成操作后才能继续"
		} else {
			be.Message = "站点未返回内容"
		}
	case "runtime_unsupported":
		if be.Detail != "" {
			be.Message = be.Detail
		} else {
			be.Message = "此站点插件不支持当前平台"
		}
	case "call":
		switch {
		case resp.StatusCode == 503:
			be.Message = "站源服务繁忙，请稍后重试"
		case be.Detail != "":
			be.Message = "站点请求失败：" + be.Detail
		case serverMsg != "":
			be.Message = serverMsg
		default:
			be.Message = "站点请求失败"
		}
	default:
		switch {
		case resp.StatusCode == 503:
			be.Message = "站源服务繁忙，请稍后重试"
		case serverMsg != "":
			be.Message = serverMsg
		case be.Detail != "":
			be.Message = be.Detail
		default:
			be.Message = "站点请求失败"
		}
	}
	return "", be
}

func emptyIfNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
