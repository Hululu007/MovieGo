//go:build !windows

package tmdb

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDecodePackagedKey(t *testing.T) {
	if got := decodePackagedKey("MzIxY2Jh"); got != "abc123" {
		t.Fatalf("decodePackagedKey() = %q, want abc123", got)
	}
	if got := decodePackagedKey(""); got != "" {
		t.Fatalf("decodePackagedKey(empty) = %q, want empty", got)
	}
	if got := decodePackagedKey("not-base64!"); got != "" {
		t.Fatalf("decodePackagedKey(invalid) = %q, want empty", got)
	}
}

func TestUserEnvKeyReadsShellProfile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	rc := filepath.Join(home, ".bashrc")
	content := "# comment\ncase $- in\n  *i*) ;;\n  *) return;;\nesac\nexport MOVIEGO_TMDB_API_KEY=\"abc123\" # key\n"
	if err := os.WriteFile(rc, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := userEnvKey(); got != "abc123" {
		t.Fatalf("userEnvKey() = %q, want abc123", got)
	}
}

func TestUserEnvKeyReadsEnvironmentD(t *testing.T) {
	home := t.TempDir()
	xdg := filepath.Join(home, "xdg")
	dir := filepath.Join(xdg, "environment.d")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "10-tmdb.conf"), []byte("TMDB_API_KEY='xyz789'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", xdg)
	if got := userEnvKey(); got != "xyz789" {
		t.Fatalf("userEnvKey() = %q, want xyz789", got)
	}
}
