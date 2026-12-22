//go:build !windows

package tmdb

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// userEnvKey reads the persistent user environment so a process launched
// from an older shell or a desktop launcher still sees a newly set variable.
func userEnvKey() string {
	home, _ := os.UserHomeDir()
	var files []string
	configHome := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))
	if configHome == "" && home != "" {
		configHome = filepath.Join(home, ".config")
	}
	if configHome != "" {
		matches, _ := filepath.Glob(filepath.Join(configHome, "environment.d", "*.conf"))
		sort.Strings(matches)
		files = append(files, matches...)
	}
	if home != "" {
		for _, name := range []string{".profile", ".bash_profile", ".bash_login", ".bashrc", ".zshrc"} {
			files = append(files, filepath.Join(home, name))
		}
	}
	values := make(map[string]string)
	for _, path := range files {
		for key, value := range readEnvFile(path) {
			if _, ok := values[key]; !ok {
				values[key] = value
			}
		}
	}
	for _, name := range []string{"MOVIEGO_TMDB_API_KEY", "TMDB_API_KEY"} {
		if v := strings.TrimSpace(values[name]); v != "" {
			return v
		}
	}
	return ""
}

// readEnvFile extracts simple KEY=value assignments without executing the
// file, accepting the "export " prefix used by shell profiles and the quoted
// syntax of systemd environment.d files.
func readEnvFile(path string) map[string]string {
	out := make(map[string]string)
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") || strings.HasPrefix(line, "export\t") {
			line = strings.TrimSpace(line[len("export"):])
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		if !validEnvName(key) {
			continue
		}
		if value := parseEnvValue(strings.TrimSpace(line[eq+1:])); value != "" {
			out[key] = value
		}
	}
	return out
}

func validEnvName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || i > 0 && c >= '0' && c <= '9' {
			continue
		}
		return false
	}
	return true
}

func parseEnvValue(raw string) string {
	if raw == "" {
		return ""
	}
	switch raw[0] {
	case '\'':
		if end := strings.IndexByte(raw[1:], '\''); end >= 0 {
			return raw[1 : end+1]
		}
		return ""
	case '"':
		var b strings.Builder
		escaped := false
		for i := 1; i < len(raw); i++ {
			c := raw[i]
			if escaped {
				b.WriteByte(c)
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == '"' {
				return b.String()
			}
			b.WriteByte(c)
		}
		return ""
	}
	if i := strings.IndexByte(raw, '#'); i >= 0 && (i == 0 || raw[i-1] == ' ' || raw[i-1] == '\t') {
		raw = strings.TrimSpace(raw[:i])
	}
	return raw
}
