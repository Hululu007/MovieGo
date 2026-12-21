package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSettingsDialogPreferences(t *testing.T) {
	cacheDir := t.TempDir()
	t.Setenv("MOVIEGO_CACHE_DIR", cacheDir)
	if err := os.WriteFile(filepath.Join(cacheDir, "cached.jpg"), make([]byte, 1<<20), 0o644); err != nil {
		t.Fatal(err)
	}

	a := demoApp(t)
	tt := ui.NewTester(func() { a.View() }, 1420, 900)
	defer tt.Close()
	tt.Frame()

	if err := tt.Click("设置"); err != nil {
		t.Fatalf("click 设置: %v", err)
	}
	tt.Frame()
	if !a.showSettings.Peek() {
		t.Fatal("settings dialog did not open")
	}
	for _, want := range []string{"通用", "播放", "缓存", "实验性功能", "更新", "语言", "外观", "关闭按钮最小化到托盘", "跟随系统", "浅色", "深色"} {
		if !tt.HasText(want) {
			t.Fatalf("general settings missing %q: %v", want, tt.Texts())
		}
	}

	// Appearance follows our light/dark palette and is saved.
	if err := tt.Click("深色"); err != nil {
		t.Fatalf("click 深色: %v", err)
	}
	tt.Frame()
	if got := a.store.Settings().Appearance; got != "dark" {
		t.Fatalf("appearance = %q, want dark", got)
	}
	if !a.ctx.Theme().Dark || colBg != darkAppPalette.bg {
		t.Fatalf("dark theme not applied: dark=%v bg=%v", a.ctx.Theme().Dark, colBg)
	}
	if err := tt.Click("浅色"); err != nil {
		t.Fatalf("click 浅色: %v", err)
	}
	tt.Frame()
	if got := a.store.Settings().Appearance; got != "light" {
		t.Fatalf("appearance = %q, want light", got)
	}
	if a.ctx.Theme().Dark || colBg != lightAppPalette.bg {
		t.Fatalf("light theme not applied: dark=%v bg=%v", a.ctx.Theme().Dark, colBg)
	}
	if !a.store.Settings().CloseToTray {
		t.Fatal("CloseToTray should default to true")
	}
	a.closeToTray.Set(false)
	tt.Frame()
	if a.store.Settings().CloseToTray {
		t.Fatal("CloseToTray = true, want persisted false")
	}
	a.closeToTray.Set(true)
	tt.Frame()
	a.appearance.Set(0)
	tt.Frame()
	if got := a.store.Settings().Appearance; got != "system" {
		t.Fatalf("appearance = %q, want system", got)
	}
	tt.SetDark(true)
	if !a.ctx.Theme().Dark || colBg != darkAppPalette.bg {
		t.Fatalf("system dark theme not followed: dark=%v bg=%v", a.ctx.Theme().Dark, colBg)
	}
	tt.SetDark(false)
	if a.ctx.Theme().Dark || colBg != lightAppPalette.bg {
		t.Fatalf("system light theme not followed: dark=%v bg=%v", a.ctx.Theme().Dark, colBg)
	}

	// Language switches the interface and is saved.
	a.language.Set("en")
	tt.Frame()
	for _, want := range []string{"Settings", "General", "Language", "Appearance", "Follow System", "Light", "Dark"} {
		if !tt.HasText(want) {
			t.Fatalf("english settings missing %q: %v", want, tt.Texts())
		}
	}
	if got := a.store.Settings().Language; got != "en" {
		t.Fatalf("language = %q, want en", got)
	}
	a.language.Set("zh")
	tt.Frame()
	if !tt.HasText("通用") {
		t.Fatalf("settings did not switch back to Chinese: %v", tt.Texts())
	}

	// Playback tab: volume normalization.
	if err := tt.Click("播放"); err != nil {
		t.Fatalf("click 播放: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"音量均衡", "播放结束后自动播放下一集"} {
		if !tt.HasText(want) {
			t.Fatalf("playback tab missing %q: %v", want, tt.Texts())
		}
	}
	a.volumeNorm.Set(true)
	tt.Frame()
	if got := a.store.Settings().VolumeNormalize; !got {
		t.Fatal("volume normalization not saved")
	}
	if audioNormalizationFilter(true) == "" || audioNormalizationFilter(false) != "" {
		t.Fatal("audio normalization filter is wrong")
	}

	// Cache tab: size, limit and clear.
	if err := tt.Click("缓存"); err != nil {
		t.Fatalf("click 缓存: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"本地缓存上限", "当前缓存", "清除缓存", "当前占用 1.0 MB"} {
		if !tt.HasText(want) {
			t.Fatalf("cache tab missing %q: %v", want, tt.Texts())
		}
	}
	a.cacheLimit.Set("128")
	tt.Frame()
	if got := a.store.Settings().CacheLimitMB; got != 128 {
		t.Fatalf("cache limit = %d, want 128", got)
	}
	if err := tt.Click("清除缓存"); err != nil {
		t.Fatalf("click 清除缓存: %v", err)
	}
	tt.Frame()
	if got := cacheDirSize(cacheDir); got != 0 {
		t.Fatalf("cache size after clear = %d, want 0", got)
	}
	if !tt.HasText("当前占用 0 B") {
		t.Fatalf("cache size label not refreshed: %v", tt.Texts())
	}

	// Experimental tab stays empty for now.
	if err := tt.Click("实验性功能"); err != nil {
		t.Fatalf("click 实验性功能: %v", err)
	}
	tt.Frame()
	if !tt.HasText("这里暂时没有可用的实验性功能，后续版本会逐步开放。") {
		t.Fatalf("experimental placeholder missing: %v", tt.Texts())
	}
	if tt.HasText("音量均衡") {
		t.Fatal("experimental tab should not contain other settings yet")
	}

	// Update tab: version, check button and automatic install switch.
	if err := tt.Click("更新"); err != nil {
		t.Fatalf("click 更新: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"自动下载并安装", "当前版本", "v" + currentAppVersion(), "检查更新"} {
		if !tt.HasText(want) {
			t.Fatalf("update tab missing %q: %v", want, tt.Texts())
		}
	}
	a.autoUpdate.Set(false)
	tt.Frame()
	if got := a.store.Settings().AutoUpdate; got {
		t.Fatal("auto update should be persisted as false")
	}
	if err := tt.Click("检查更新"); err != nil {
		t.Fatalf("click 检查更新: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		st := a.updateState.Peek()
		if !a.updateBusy.Peek() && st != "checking" && st != "idle" && st != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if st := a.updateState.Peek(); st != "disabled" && st != "latest" && st != "error" {
		t.Fatalf("unexpected update state: %q detail=%q", st, a.updateDetail.Peek())
	}

	// The config source section lives inside the settings dialog.
	if err := tt.Click("配置源与桥接"); err != nil {
		t.Fatalf("click 配置源与桥接: %v", err)
	}
	tt.Frame()
	if !a.showSettings.Peek() {
		t.Fatal("settings dialog closed after picking config section")
	}
	if a.settingsTab.Peek() != settingsTabConfig {
		t.Fatalf("settings tab = %d, want config", a.settingsTab.Peek())
	}
	for _, want := range []string{"导入配置", "已保存的配置", "数据与存储"} {
		if !tt.HasText(want) {
			t.Fatalf("config section missing %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText("重启桥接") || tt.HasText("重新桥接") {
		t.Fatalf("config section still shows bridge controls: %v", tt.Texts())
	}
}

func TestPruneCacheDir(t *testing.T) {
	dir := t.TempDir()
	oldBody := filepath.Join(dir, "old.jpg")
	oldMeta := oldBody + ".json"
	newBody := filepath.Join(dir, "new.jpg")
	newMeta := newBody + ".json"
	if err := os.WriteFile(oldBody, make([]byte, 600), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldMeta, make([]byte, 100), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newBody, make([]byte, 600), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newMeta, make([]byte, 100), 0o644); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-time.Hour)
	if err := os.Chtimes(oldBody, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	orphan := filepath.Join(dir, "orphan.json")
	if err := os.WriteFile(orphan, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	tmp := filepath.Join(dir, "tmp-crash")
	if err := os.WriteFile(tmp, []byte("partial"), 0o644); err != nil {
		t.Fatal(err)
	}

	pruneCacheDir(dir, 800)
	if _, err := os.Stat(oldBody); !os.IsNotExist(err) {
		t.Fatalf("old cache body was not removed: %v", err)
	}
	if _, err := os.Stat(oldMeta); !os.IsNotExist(err) {
		t.Fatalf("old cache metadata was not removed: %v", err)
	}
	if _, err := os.Stat(newBody); err != nil {
		t.Fatalf("new cache body should remain: %v", err)
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatalf("orphan metadata was not removed: %v", err)
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Fatalf("temp cache file was not removed: %v", err)
	}
}
