package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettingsDefaultsForOldStateFile(t *testing.T) {
	dir := t.TempDir()
	old := `{"settings":{"configSource":"https://example.com/tv.json","configLabel":"旧配置","volume":0.6,"muted":false,"searchScope":"all","rememberWindow":true},"configs":[],"history":[],"favorites":[]}`
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	settings := st.Settings()
	if !settings.AutoNext {
		t.Fatalf("AutoNext = false, want true default for old state")
	}
	if settings.Volume != 0.6 || settings.ConfigLabel != "旧配置" {
		t.Fatalf("settings = %+v", settings)
	}
	if settings.Language != LanguageChinese || settings.Appearance != AppearanceLight {
		t.Fatalf("language/appearance defaults = %q/%q", settings.Language, settings.Appearance)
	}
	if settings.CacheLimitMB != DefaultCacheLimitMB || !settings.AutoUpdate {
		t.Fatalf("cache/update defaults = %d/%v", settings.CacheLimitMB, settings.AutoUpdate)
	}
	if !settings.CloseToTray {
		t.Fatal("CloseToTray should default to true for old state")
	}
	if settings.VolumeNormalize {
		t.Fatal("VolumeNormalize should default to false")
	}
	if settings.DanmakuSize != DefaultDanmakuSize || settings.DanmakuArea != DefaultDanmakuArea {
		t.Fatalf("danmaku style defaults = %v/%v", settings.DanmakuSize, settings.DanmakuArea)
	}
}

func TestPreferencesPersist(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateSettings(func(s *Settings) {
		s.Language = LanguageEnglish
		s.Appearance = AppearanceDark
		s.VolumeNormalize = true
		s.CacheLimitMB = 1024
		s.AutoUpdate = false
		s.DanmakuSize = 28
		s.DanmakuArea = 0.5
	}); err != nil {
		t.Fatal(err)
	}
	reloaded, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := reloaded.Settings()
	if got.Language != LanguageEnglish || got.Appearance != AppearanceDark {
		t.Fatalf("language/appearance = %q/%q", got.Language, got.Appearance)
	}
	if !got.VolumeNormalize || got.CacheLimitMB != 1024 || got.AutoUpdate {
		t.Fatalf("prefs = %+v", got)
	}
	if got.DanmakuSize != 28 || got.DanmakuArea != 0.5 {
		t.Fatalf("danmaku style prefs = %v/%v", got.DanmakuSize, got.DanmakuArea)
	}
}

func TestInvalidPreferencesNormalized(t *testing.T) {
	dir := t.TempDir()
	raw := `{"settings":{"language":"fr","appearance":"neon","cacheLimitMB":-5,"volume":0.8,"autoNext":true,"autoUpdate":false}}`
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := st.Settings()
	if got.Language != LanguageChinese || got.Appearance != AppearanceLight || got.CacheLimitMB != DefaultCacheLimitMB {
		t.Fatalf("normalized prefs = %+v", got)
	}
	if got.DanmakuSize != DefaultDanmakuSize || got.DanmakuArea != DefaultDanmakuArea {
		t.Fatalf("danmaku style normalization = %v/%v", got.DanmakuSize, got.DanmakuArea)
	}
	if got.AutoUpdate {
		t.Fatal("explicit autoUpdate=false was not preserved")
	}
}

func TestSettingsAutoNextFalseAndLiveSourcePersist(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Settings().AutoNext {
		t.Fatal("new store AutoNext should default to true")
	}
	if err := st.UpdateSettings(func(s *Settings) {
		s.AutoNext = false
		s.LiveSource = "https://example.com/live.m3u"
	}); err != nil {
		t.Fatal(err)
	}
	reloaded, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	settings := reloaded.Settings()
	if settings.AutoNext {
		t.Fatal("AutoNext = true, want persisted false")
	}
	if settings.LiveSource != "https://example.com/live.m3u" {
		t.Fatalf("LiveSource = %q", settings.LiveSource)
	}
}
