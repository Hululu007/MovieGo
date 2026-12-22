package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Settings holds user preferences persisted between runs.
type Settings struct {
	ConfigSource    string   `json:"configSource"`
	ConfigLabel     string   `json:"configLabel"`
	Volume          float64  `json:"volume"`
	Muted           bool     `json:"muted"`
	AutoNext        bool     `json:"autoNext"`
	Language        string   `json:"language,omitempty"`
	Appearance      string   `json:"appearance,omitempty"`
	VolumeNormalize bool     `json:"volumeNormalize,omitempty"`
	CacheLimitMB    int      `json:"cacheLimitMB,omitempty"`
	AutoUpdate      bool     `json:"autoUpdate"`
	CloseToTray     bool     `json:"closeToTray"`
	Danmaku         bool     `json:"danmaku"`
	DanmakuSize     float64  `json:"danmakuSize,omitempty"`
	DanmakuArea     float64  `json:"danmakuArea,omitempty"`
	SearchScope     string   `json:"searchScope"`
	SearchSites     []string `json:"searchSites,omitempty"`
	RememberWindow  bool     `json:"rememberWindow"`
	LiveSource      string   `json:"liveSource,omitempty"`
	LiveFavorites   []string `json:"liveFavorites,omitempty"`
	SearchHistory   []string `json:"searchHistory,omitempty"`
	// OpeningSkips maps an episode key to the end of its opening, in seconds.
	OpeningSkips map[string]float64 `json:"openingSkips,omitempty"`
}

// Preference values for Language and Appearance.
const (
	LanguageSystem  = "system"
	LanguageChinese = "zh"
	LanguageEnglish = "en"

	AppearanceSystem = "system"
	AppearanceLight  = "light"
	AppearanceDark   = "dark"

	DefaultCacheLimitMB = 512

	DefaultDanmakuSize = 20.0
	MinDanmakuSize     = 14.0
	MaxDanmakuSize     = 34.0
	DefaultDanmakuArea = 0.75
	MinDanmakuArea     = 0.25
)

// DefaultSettings returns the initial settings and the defaults that fill
// fields missing from an older state file.
func DefaultSettings() Settings {
	return Settings{
		Volume:         0.8,
		AutoNext:       true,
		Language:       LanguageChinese,
		Appearance:     AppearanceLight,
		CacheLimitMB:   DefaultCacheLimitMB,
		AutoUpdate:     true,
		CloseToTray:    true,
		Danmaku:        true,
		DanmakuSize:    DefaultDanmakuSize,
		DanmakuArea:    DefaultDanmakuArea,
		SearchScope:    "all",
		RememberWindow: true,
	}
}

func normalizeSettings(s *Settings) {
	switch s.Language {
	case LanguageSystem, LanguageChinese, LanguageEnglish:
	default:
		s.Language = LanguageChinese
	}
	switch s.Appearance {
	case AppearanceSystem, AppearanceLight, AppearanceDark:
	default:
		s.Appearance = AppearanceLight
	}
	if s.CacheLimitMB <= 0 {
		s.CacheLimitMB = DefaultCacheLimitMB
	}
	switch {
	case s.DanmakuSize <= 0:
		s.DanmakuSize = DefaultDanmakuSize
	case s.DanmakuSize < MinDanmakuSize:
		s.DanmakuSize = MinDanmakuSize
	case s.DanmakuSize > MaxDanmakuSize:
		s.DanmakuSize = MaxDanmakuSize
	}
	switch {
	case s.DanmakuArea <= 0:
		s.DanmakuArea = DefaultDanmakuArea
	case s.DanmakuArea < MinDanmakuArea:
		s.DanmakuArea = MinDanmakuArea
	case s.DanmakuArea > 1:
		s.DanmakuArea = 1
	}
}

// SavedConfig is a configuration source the user added.
type SavedConfig struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Location string `json:"location"`
	Kind     string `json:"kind"` // "url" or "file"
	Raw      string `json:"raw,omitempty"`
	BaseURL  string `json:"baseUrl,omitempty"`
	SavedAt  int64  `json:"savedAt"`
}

// HistoryItem is one playback progress record.
type HistoryItem struct {
	SiteKey      string  `json:"siteKey"`
	SiteName     string  `json:"siteName"`
	VodID        string  `json:"vodId"`
	VodName      string  `json:"vodName"`
	Pic          string  `json:"pic,omitempty"`
	Flag         string  `json:"flag"`
	FlagName     string  `json:"flagName"`
	EpisodeName  string  `json:"episodeName"`
	EpisodeIndex int     `json:"episodeIndex"`
	SourceIndex  int     `json:"sourceIndex"`
	Position     float64 `json:"position"`
	Duration     float64 `json:"duration"`
	UpdatedAt    int64   `json:"updatedAt"`
}

// FavoriteItem is one saved video.
type FavoriteItem struct {
	SiteKey  string `json:"siteKey"`
	SiteName string `json:"siteName"`
	VodID    string `json:"vodId"`
	Name     string `json:"name"`
	Pic      string `json:"pic,omitempty"`
	Remarks  string `json:"remarks,omitempty"`
	Year     string `json:"year,omitempty"`
	Area     string `json:"area,omitempty"`
	TypeName string `json:"typeName,omitempty"`
	SavedAt  int64  `json:"savedAt"`
}

// HistoryKey identifies a video across sites.
func HistoryKey(siteKey, vodID string) string { return siteKey + "\x00" + vodID }

// DefaultDir returns the data directory used when none is given.
func DefaultDir() string {
	if env := strings.TrimSpace(os.Getenv("MOVIEGO_DATA_DIR")); env != "" {
		return env
	}
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		return filepath.Join(dir, "MovieGo")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".moviego")
	}
	return "moviego-data"
}

// Store is a small JSON-file backed persistence layer.
type Store struct {
	mu        sync.Mutex
	dir       string
	settings  Settings
	configs   []SavedConfig
	history   []HistoryItem
	favorites []FavoriteItem
}

type diskState struct {
	Settings  Settings       `json:"settings"`
	Configs   []SavedConfig  `json:"configs"`
	History   []HistoryItem  `json:"history"`
	Favorites []FavoriteItem `json:"favorites"`
}

// New loads (or creates) the store in dir.
func New(dir string) (*Store, error) {
	if dir == "" {
		dir = DefaultDir()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	st := &Store{dir: dir}
	st.settings = DefaultSettings()
	if err := st.load(); err != nil {
		return nil, err
	}
	return st, nil
}

// Dir returns the data directory.
func (s *Store) Dir() string { return s.dir }

func (s *Store) load() error {
	data, err := os.ReadFile(filepath.Join(s.dir, "state.json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	d := diskState{Settings: DefaultSettings()}
	if err := json.Unmarshal(data, &d); err != nil {
		// Keep a copy of an unreadable state file and start fresh.
		_ = os.WriteFile(filepath.Join(s.dir, "state.json.bak"), data, 0o644)
		return nil
	}
	if d.Settings.Volume < 0 || d.Settings.Volume > 1 {
		d.Settings.Volume = 0.8
	}
	if d.Settings.SearchScope == "" {
		d.Settings.SearchScope = "all"
	}
	normalizeSettings(&d.Settings)
	s.settings = d.Settings
	s.configs = d.Configs
	s.history = d.History
	s.favorites = d.Favorites
	return nil
}

func (s *Store) saveLocked() error {
	d := diskState{
		Settings:  s.settings,
		Configs:   s.configs,
		History:   s.history,
		Favorites: s.favorites,
	}
	if d.Configs == nil {
		d.Configs = []SavedConfig{}
	}
	if d.History == nil {
		d.History = []HistoryItem{}
	}
	if d.Favorites == nil {
		d.Favorites = []FavoriteItem{}
	}
	payload, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(s.dir, "state.json"), payload)
}

func atomicWrite(path string, payload []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(name)
		}
	}()
	if _, err := tmp.Write(payload); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func newID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return time.Now().Format("20060102150405.000000000")
	}
	return hex.EncodeToString(b[:])
}

// Settings returns a copy of the current settings.
func (s *Store) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.settings
	out.SearchSites = append([]string(nil), s.settings.SearchSites...)
	out.SearchHistory = append([]string(nil), s.settings.SearchHistory...)
	if s.settings.OpeningSkips != nil {
		out.OpeningSkips = make(map[string]float64, len(s.settings.OpeningSkips))
		for k, v := range s.settings.OpeningSkips {
			out.OpeningSkips[k] = v
		}
	}
	return out
}

// UpdateSettings mutates and persists settings.
func (s *Store) UpdateSettings(fn func(*Settings)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.settings)
	return s.saveLocked()
}

// Configs returns all saved configuration sources, newest first.
func (s *Store) Configs() []SavedConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]SavedConfig(nil), s.configs...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].SavedAt > out[j].SavedAt })
	return out
}

// ConfigByID finds one saved configuration.
func (s *Store) ConfigByID(id string) (SavedConfig, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.configs {
		if c.ID == id {
			return c, true
		}
	}
	return SavedConfig{}, false
}

// SaveConfig adds or updates a configuration by location.
func (s *Store) SaveConfig(c SavedConfig) (SavedConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c.Location = strings.TrimSpace(c.Location)
	if c.Location == "" {
		return c, errors.New("配置地址不能为空")
	}
	now := time.Now().Unix()
	for i := range s.configs {
		if s.configs[i].Location == c.Location {
			if c.Name != "" {
				s.configs[i].Name = c.Name
			}
			if c.Raw != "" {
				s.configs[i].Raw = c.Raw
				s.configs[i].BaseURL = c.BaseURL
			}
			if c.Kind != "" {
				s.configs[i].Kind = c.Kind
			}
			s.configs[i].SavedAt = now
			if err := s.saveLocked(); err != nil {
				return s.configs[i], err
			}
			return s.configs[i], nil
		}
	}
	if c.ID == "" {
		c.ID = newID()
	}
	if c.Name == "" {
		c.Name = c.Location
	}
	c.SavedAt = now
	s.configs = append(s.configs, c)
	if err := s.saveLocked(); err != nil {
		return c, err
	}
	return c, nil
}

// RemoveConfig deletes a saved configuration.
func (s *Store) RemoveConfig(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.configs[:0]
	for _, c := range s.configs {
		if c.ID != id {
			out = append(out, c)
		}
	}
	s.configs = out
	return s.saveLocked()
}

// History returns playback history, most recent first.
func (s *Store) History() []HistoryItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]HistoryItem(nil), s.history...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out
}

// HistoryFor returns the record for one video, if any.
func (s *Store) HistoryFor(siteKey, vodID string) (HistoryItem, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, h := range s.history {
		if h.SiteKey == siteKey && h.VodID == vodID {
			return h, true
		}
	}
	return HistoryItem{}, false
}

// SaveHistory inserts or updates a playback record.
func (s *Store) SaveHistory(h HistoryItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if h.SiteKey == "" || h.VodID == "" {
		return errors.New("记录缺少影片标识")
	}
	h.UpdatedAt = time.Now().Unix()
	for i := range s.history {
		if s.history[i].SiteKey == h.SiteKey && s.history[i].VodID == h.VodID {
			s.history[i] = h
			return s.saveLocked()
		}
	}
	s.history = append(s.history, h)
	if len(s.history) > 500 {
		sort.SliceStable(s.history, func(i, j int) bool { return s.history[i].UpdatedAt > s.history[j].UpdatedAt })
		s.history = s.history[:500]
	}
	return s.saveLocked()
}

// RemoveHistory deletes one history record.
func (s *Store) RemoveHistory(siteKey, vodID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.history[:0]
	for _, h := range s.history {
		if h.SiteKey != siteKey || h.VodID != vodID {
			out = append(out, h)
		}
	}
	s.history = out
	return s.saveLocked()
}

// ClearHistory removes every history record.
func (s *Store) ClearHistory() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history = nil
	return s.saveLocked()
}

// Favorites returns all favorites, most recent first.
func (s *Store) Favorites() []FavoriteItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]FavoriteItem(nil), s.favorites...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].SavedAt > out[j].SavedAt })
	return out
}

// IsFavorite reports whether a video is saved.
func (s *Store) IsFavorite(siteKey, vodID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range s.favorites {
		if f.SiteKey == siteKey && f.VodID == vodID {
			return true
		}
	}
	return false
}

// ToggleFavorite adds or removes a favorite and returns the new state.
func (s *Store) ToggleFavorite(f FavoriteItem) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.favorites {
		if s.favorites[i].SiteKey == f.SiteKey && s.favorites[i].VodID == f.VodID {
			s.favorites = append(s.favorites[:i], s.favorites[i+1:]...)
			return false, s.saveLocked()
		}
	}
	if f.SiteKey == "" || f.VodID == "" {
		return false, errors.New("收藏缺少影片标识")
	}
	f.SavedAt = time.Now().Unix()
	s.favorites = append(s.favorites, f)
	return true, s.saveLocked()
}

// RemoveFavorite deletes one favorite.
func (s *Store) RemoveFavorite(siteKey, vodID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.favorites[:0]
	for _, f := range s.favorites {
		if f.SiteKey != siteKey || f.VodID != vodID {
			out = append(out, f)
		}
	}
	s.favorites = out
	return s.saveLocked()
}
