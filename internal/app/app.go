package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	mpv "github.com/arixbit/mygo-player"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"moviego/internal/danmaku"
	"moviego/internal/doubanmeta"
	"moviego/internal/moviego"
	"moviego/internal/store"
	"moviego/internal/tmdb"
)

// Routes of the main content area.
const (
	routeHome      = "home"
	routeSearch    = "search"
	routeCatalog   = "catalog"
	routeMine      = "mine"
	routeHistory   = "history"
	routeFavorites = "favorites"
	routeSettings  = "settings"
	routeDetail    = "detail"
	routeFolder    = "folder"
	routeLive      = "live"
)

// card is a poster shown in a grid, with a stable key for list updates.
type card struct {
	Key string
	Vod moviego.VodItem
}

// detailState is what the detail page shows.
type detailState struct {
	Site    moviego.Site
	Vod     moviego.VodItem
	Detail  *moviego.VodDetail
	Meta    *doubanmeta.Detail
	TMDB    *tmdb.Detail
	Recs    []tmdb.Recommendation
	Loading bool
	Waiting bool
	Error   string
}

// playSession describes the episode being played.
type playSession struct {
	Site         moviego.Site
	Vod          moviego.VodItem
	Sources      []moviego.PlaySource
	SourceIdx    int
	EpIdx        int
	Resume       float64
	IsLive       bool
	LiveURL      string
	LiveHeader   map[string]string
	LineSwitched bool
	Refreshed    bool
	// ResolveRetries counts automatic retries of the spider's play lookup
	// when it timed out or came back empty, before switching lines.
	ResolveRetries int
}

// pipWindowState remembers the window bounds to restore when leaving PiP.
type pipWindowState struct {
	valid       bool
	bounds      mygo.Rectangle
	maximized   bool
	alwaysOnTop bool
}

// App holds the model of the window: services, signals and actions.
type App struct {
	store  *store.Store
	bridge *moviego.Bridge
	svc    *moviego.Service
	meta   *doubanmeta.Client
	tmdb   *tmdb.Client
	danmu  *danmaku.Client
	loader *moviego.SourceLoader
	win    *mygo.Window
	tray   *mygo.Tray
	ctx    *ui.Context

	bootOnce sync.Once

	uiCtx         context.Context
	uiCancel      context.CancelFunc
	spiderUIOnce  sync.Once
	spiderDialog  *ui.Signal[*moviego.UIDialog]
	spiderDialogs map[int]*moviego.UIDialog
	spiderOrder   []int
	spiderInputs  map[int]map[int]*ui.Signal[string]

	route     *ui.Signal[string]
	prevRoute *ui.Signal[string]
	// searchBackDetail is true while the search page was opened from a
	// detail page, so its back button returns to that detail page.
	searchBackDetail bool
	homeScroll       *ui.ScrollState
	configName       *ui.Signal[string]
	configMeta       *ui.Signal[string]
	sites            *ui.Signal[[]moviego.Site]
	siteKey          *ui.Signal[string]
	siteName         *ui.Signal[string]

	homeLoading   *ui.Signal[bool]
	homeError     *ui.Signal[string]
	cats          *ui.Signal[[]moviego.Category]
	activeCat     *ui.Signal[string]
	activeCatName *ui.Signal[string]
	cards         *ui.Signal[[]card]
	cardSeq       int
	homeGen       atomic.Int64
	homeCache     *moviego.PageResult
	homeCacheSite string
	page          *ui.Signal[int]
	pageCount     *ui.Signal[int]
	total         *ui.Signal[int]
	loadingMore   *ui.Signal[bool]
	moreError     *ui.Signal[string]
	filters       *ui.Signal[[]moviego.Filter]
	filterSel     *ui.Signal[map[string]string]
	catFilters    map[string][]moviego.Filter

	heroItems    *ui.Signal[[]doubanmeta.Subject]
	heroIndex    *ui.Signal[int]
	heroPaused   *ui.Signal[bool]
	heroStills   *ui.Signal[map[string]string]
	heroTMDB     *ui.Signal[map[string]string]
	heroIntros   *ui.Signal[map[string]string]
	heroDetails  *ui.Signal[map[string]*doubanmeta.Detail]
	hotMovies    *ui.Signal[[]doubanmeta.Subject]
	hotTV        *ui.Signal[[]doubanmeta.Subject]
	hotShows     *ui.Signal[[]doubanmeta.Subject]
	hotAnime     *ui.Signal[[]doubanmeta.Subject]
	feedsLoading *ui.Signal[bool]
	feedsOnce    sync.Once

	cardIntros       *ui.Signal[map[string]string]
	cardIntroPending map[string]bool

	detail             *ui.Signal[*detailState]
	detailHistory      *ui.Signal[*store.HistoryItem]
	detailSource       *ui.Signal[int]
	detailPlayEp       *ui.Signal[int]
	lineFailed         *ui.Signal[map[string]bool]
	playTried          map[string]bool
	playErrGen         int64
	playSwitchPending  bool
	playSwitchGen      int64
	playSwitchBase     float64
	playSwitchToken    int
	playForce          bool
	playForceTried     bool
	detailExpanded     *ui.Signal[bool]
	detailBackdrop     *ui.Signal[string]
	detailScroll       *ui.ScrollState
	detailSectionSizes [detailSectionCount]ui.Reader[ui.Size]
	episodeDesc        *ui.Signal[bool]
	otherSites         *ui.Signal[[]moviego.VodItem]
	otherLoading       *ui.Signal[bool]
	otherError         *ui.Signal[string]
	otherGen           atomic.Int64
	comments           *ui.Signal[[]doubanmeta.Comment]
	commentsBusy       *ui.Signal[bool]
	commentsError      *ui.Signal[string]
	commentsGen        atomic.Int64
	detailGen          atomic.Int64

	// Actor profile dialog opened from the cast rail.
	showActor *ui.Signal[bool]
	actorSel  *ui.Signal[*actorProfile]
	actorBusy *ui.Signal[bool]
	actorErr  *ui.Signal[string]
	actorData *ui.Signal[*actorInfo]
	actorGen  atomic.Int64

	query           *ui.Signal[string]
	showSearchPanel *ui.Signal[bool]
	searchHistory   *ui.Signal[[]string]
	hotSearch       *ui.Signal[[]string]
	hotCount        *ui.Signal[int]
	searchScope     *ui.Signal[string]
	searchState     *ui.Signal[string]
	searchSummary   *ui.Signal[string]
	searchCards     *ui.Signal[[]card]
	searchDone      *ui.Signal[int]
	searchTotal     *ui.Signal[int]
	searchFilter    *ui.Signal[string]
	searchGen       atomic.Int64

	folderSiteKey string
	folderStack   []moviego.VodItem
	folder        *ui.Signal[*folderState]
	folderGen     atomic.Int64

	playerOpen             *ui.Signal[bool]
	playerInfo             *ui.Signal[*playSession]
	player                 *ui.Signal[*mpv.Player]
	pStatus                *ui.Signal[playerStatus]
	playerDur              *ui.Signal[float64]
	pRanges                *ui.Signal[[]mpv.CacheRange]
	playerLoading          *ui.Signal[bool]
	playerErr              *ui.Signal[string]
	seekBusy               *ui.Signal[bool]
	seekTarget             float64
	seekAt                 time.Time
	seekLanded             bool
	seekLandPos            float64
	seekGen                atomic.Int64
	audioTracks            *ui.Signal[[]mpv.Track]
	subTracks              *ui.Signal[[]mpv.Track]
	audioTrackID           *ui.Signal[int64]
	subTrackID             *ui.Signal[int64]
	audioOpen              *ui.Signal[bool]
	subOpen                *ui.Signal[bool]
	aspectOpen             *ui.Signal[bool]
	aspect                 *ui.Signal[string]
	playGen                atomic.Int64
	danmakuOn              *ui.Signal[bool]
	danmakuSize            *ui.Signal[float64]
	danmakuArea            *ui.Signal[float64]
	danmakuTrack           *ui.Signal[*danmaku.Track]
	danmakuFailed          *ui.Signal[bool]
	danmakuKey             string
	danmakuLoading         bool
	danmakuGen             atomic.Int64
	danmakuCancel          context.CancelFunc
	danmakuView            danmakuOverlay
	danmakuManualKey       string
	danmakuManualCandidate danmaku.Candidate
	danmakuOpen            *ui.Signal[bool]
	danmakuKeyword         *ui.Signal[string]
	danmakuCandidates      *ui.Signal[[]danmaku.Candidate]
	danmakuSearching       *ui.Signal[bool]
	danmakuSearched        *ui.Signal[bool]
	danmakuSearchErr       *ui.Signal[string]
	danmakuOnlyEp          *ui.Signal[bool]
	danmakuSearchKey       string
	danmakuSearchGen       atomic.Int64
	danmakuSearchCancel    context.CancelFunc
	// Baseline for measuring the loading speed from the forward cache.
	speedBaseBytes int64
	speedBaseAt    time.Time
	relayMu        sync.Mutex
	relay          *mediaRelay
	hlsMu          sync.Mutex
	hlsSrv         *hlsRepairServer
	volume         *ui.Signal[float64]
	muted          *ui.Signal[bool]
	rate           *ui.Signal[float64]
	fullscreen     *ui.Signal[bool]
	chromeVisible  *ui.Signal[bool]
	chromeHideTok  int
	chromeMoveAt   time.Time
	autoNext       *ui.Signal[bool]
	closeToTray    *ui.Signal[bool]
	pipMode        *ui.Signal[bool]
	pipSaved       pipWindowState
	introEnd       *ui.Signal[float64]
	introOpen      *ui.Signal[bool]
	introSkipped   bool
	introEligible  bool

	// Pointer position in window DIPs, tracked so the player can grow out
	// of the point it was opened from. Plain fields: nothing renders from
	// them until the player opens.
	pointerX, pointerY float32
	pointerSeen        bool
	playerOriginX      float32
	playerOriginY      float32

	showSettings   *ui.Signal[bool]
	settingsTab    *ui.Signal[int]
	language       *ui.Signal[string]
	appearance     *ui.Signal[int]
	volumeNorm     *ui.Signal[bool]
	cacheLimit     *ui.Signal[string]
	cacheBytes     *ui.Signal[int64]
	autoUpdate     *ui.Signal[bool]
	updateBusy     *ui.Signal[bool]
	updateState    *ui.Signal[string]
	updateDetail   *ui.Signal[string]
	updateAvail    *ui.Signal[string]
	updateProgress *ui.Signal[string]
	pendingUpdate  *mygo.Update
	cacheDir       string

	history        *ui.Signal[[]store.HistoryItem]
	favs           *ui.Signal[[]store.FavoriteItem]
	historyArt     *ui.Signal[map[string]string]
	historyArtBusy map[string]bool

	liveQuery    *ui.Signal[string]
	liveState    *ui.Signal[*liveViewState]
	liveLimit    *ui.Signal[int]
	liveSelected *ui.Signal[string]
	liveGen      atomic.Int64

	configs         *ui.Signal[[]store.SavedConfig]
	activeConfigLoc *ui.Signal[string]
	configInput     *ui.Signal[string]
	configBusy      *ui.Signal[bool]
	configError     *ui.Signal[string]

	showSitePicker *ui.Signal[bool]
	siteFilter     *ui.Signal[string]

	showDepot    *ui.Signal[bool]
	depotTitle   *ui.Signal[string]
	depotEntries *ui.Signal[[]moviego.DepotEntry]
	depotBusy    *ui.Signal[bool]
	depotError   *ui.Signal[string]

	bridgeStatus *ui.Signal[moviego.BridgeStatus]

	// pendingImport remembers where a depot document came from.
	pendingImportURL  string
	pendingImportKind string
}

// New builds the application model around the data store.
func New(resDir string, st *store.Store) (*App, error) {
	bridge := moviego.NewBridge(resDir, st.Dir())
	settings := st.Settings()
	configs := st.Configs()
	uiCtx, uiCancel := context.WithCancel(context.Background())

	a := &App{
		store:         st,
		bridge:        bridge,
		svc:           moviego.NewService(bridge),
		meta:          doubanmeta.NewClient(),
		tmdb:          tmdb.NewClient(),
		danmu:         danmaku.NewClient(),
		loader:        moviego.NewSourceLoader(),
		cacheDir:      resolveAppCacheDir(st.Dir()),
		uiCtx:         uiCtx,
		uiCancel:      uiCancel,
		spiderDialog:  ui.NewSignalFunc[*moviego.UIDialog](nil, nil),
		spiderDialogs: map[int]*moviego.UIDialog{},
		spiderInputs:  map[int]map[int]*ui.Signal[string]{},

		route:      ui.NewSignal(routeHome),
		prevRoute:  ui.NewSignal(routeHome),
		homeScroll: ui.NewScrollState(),
		configName: ui.NewSignal(""),
		configMeta: ui.NewSignal(""),
		sites:      ui.NewSignalFunc[[]moviego.Site](nil, nil),
		siteKey:    ui.NewSignal(""),
		siteName:   ui.NewSignal(""),

		homeLoading:   ui.NewSignal(false),
		homeError:     ui.NewSignal(""),
		cats:          ui.NewSignalFunc[[]moviego.Category](nil, nil),
		activeCat:     ui.NewSignal(""),
		activeCatName: ui.NewSignal(""),
		cards:         ui.NewSignalFunc[[]card](nil, nil),
		page:          ui.NewSignal(1),
		pageCount:     ui.NewSignal(1),
		total:         ui.NewSignal(0),
		loadingMore:   ui.NewSignal(false),
		moreError:     ui.NewSignal(""),
		filters:       ui.NewSignalFunc[[]moviego.Filter](nil, nil),
		filterSel:     ui.NewSignalFunc[map[string]string](map[string]string{}, nil),

		heroItems:    ui.NewSignalFunc[[]doubanmeta.Subject](nil, nil),
		heroIndex:    ui.NewSignal(0),
		heroPaused:   ui.NewSignal(false),
		heroStills:   ui.NewSignalFunc[map[string]string](map[string]string{}, nil),
		heroTMDB:     ui.NewSignalFunc[map[string]string](map[string]string{}, nil),
		heroIntros:   ui.NewSignalFunc[map[string]string](map[string]string{}, nil),
		heroDetails:  ui.NewSignalFunc[map[string]*doubanmeta.Detail](map[string]*doubanmeta.Detail{}, nil),
		hotMovies:    ui.NewSignalFunc[[]doubanmeta.Subject](nil, nil),
		hotTV:        ui.NewSignalFunc[[]doubanmeta.Subject](nil, nil),
		hotShows:     ui.NewSignalFunc[[]doubanmeta.Subject](nil, nil),
		hotAnime:     ui.NewSignalFunc[[]doubanmeta.Subject](nil, nil),
		feedsLoading: ui.NewSignal(false),

		cardIntros:       ui.NewSignalFunc[map[string]string](map[string]string{}, nil),
		cardIntroPending: map[string]bool{},

		detail:         ui.NewSignalFunc[*detailState](nil, nil),
		detailHistory:  ui.NewSignalFunc[*store.HistoryItem](nil, nil),
		detailSource:   ui.NewSignal(0),
		detailPlayEp:   ui.NewSignal(-1),
		lineFailed:     ui.NewSignalFunc[map[string]bool](map[string]bool{}, nil),
		detailExpanded: ui.NewSignal(false),
		detailBackdrop: ui.NewSignal(""),
		detailScroll:   ui.NewScrollState(),
		episodeDesc:    ui.NewSignal(false),
		otherSites:     ui.NewSignalFunc[[]moviego.VodItem](nil, nil),
		otherLoading:   ui.NewSignal(false),
		otherError:     ui.NewSignal(""),
		comments:       ui.NewSignalFunc[[]doubanmeta.Comment](nil, nil),
		commentsBusy:   ui.NewSignal(false),
		commentsError:  ui.NewSignal(""),

		showActor: ui.NewSignal(false),
		actorSel:  ui.NewSignalFunc[*actorProfile](nil, nil),
		actorBusy: ui.NewSignal(false),
		actorErr:  ui.NewSignal(""),
		actorData: ui.NewSignalFunc[*actorInfo](nil, nil),

		query:           ui.NewSignal(""),
		showSearchPanel: ui.NewSignal(false),
		searchHistory:   ui.NewSignalFunc[[]string](nil, nil),
		hotSearch:       ui.NewSignalFunc[[]string](nil, nil),
		hotCount:        ui.NewSignal(10),
		searchScope:     ui.NewSignal(scopeOrDefault(settings.SearchScope)),
		searchState:     ui.NewSignal("idle"),
		searchSummary:   ui.NewSignal(""),
		searchCards:     ui.NewSignalFunc[[]card](nil, nil),
		searchDone:      ui.NewSignal(0),
		searchTotal:     ui.NewSignal(0),
		searchFilter:    ui.NewSignal(""),
		folder:          ui.NewSignalFunc[*folderState](nil, nil),

		playerOpen:        ui.NewSignal(false),
		playerInfo:        ui.NewSignalFunc[*playSession](nil, nil),
		player:            ui.NewSignal[*mpv.Player](nil),
		pStatus:           ui.NewSignal(playerStatus{}),
		playerDur:         ui.NewSignal(0.0),
		pRanges:           ui.NewSignalFunc[[]mpv.CacheRange](nil, nil),
		playerLoading:     ui.NewSignal(false),
		playerErr:         ui.NewSignal(""),
		seekBusy:          ui.NewSignal(false),
		seekTarget:        -1,
		audioTracks:       ui.NewSignalFunc[[]mpv.Track](nil, equalTrackList),
		subTracks:         ui.NewSignalFunc[[]mpv.Track](nil, equalTrackList),
		audioTrackID:      ui.NewSignal(int64(0)),
		subTrackID:        ui.NewSignal(int64(0)),
		audioOpen:         ui.NewSignal(false),
		subOpen:           ui.NewSignal(false),
		aspectOpen:        ui.NewSignal(false),
		aspect:            ui.NewSignal("auto"),
		volume:            ui.NewSignal(clamp01(settings.Volume)),
		muted:             ui.NewSignal(settings.Muted),
		rate:              ui.NewSignal(1.0),
		fullscreen:        ui.NewSignal(false),
		chromeVisible:     ui.NewSignal(true),
		autoNext:          ui.NewSignal(settings.AutoNext),
		closeToTray:       ui.NewSignal(settings.CloseToTray),
		pipMode:           ui.NewSignal(false),
		danmakuOn:         ui.NewSignal(settings.Danmaku),
		danmakuSize:       ui.NewSignal(clampDanmakuSize(settings.DanmakuSize)),
		danmakuArea:       ui.NewSignal(clampDanmakuArea(settings.DanmakuArea)),
		danmakuTrack:      ui.NewSignalFunc[*danmaku.Track](nil, nil),
		danmakuFailed:     ui.NewSignal(false),
		danmakuOpen:       ui.NewSignal(false),
		danmakuKeyword:    ui.NewSignal(""),
		danmakuCandidates: ui.NewSignalFunc[[]danmaku.Candidate](nil, nil),
		danmakuSearching:  ui.NewSignal(false),
		danmakuSearched:   ui.NewSignal(false),
		danmakuSearchErr:  ui.NewSignal(""),
		danmakuOnlyEp:     ui.NewSignal(false),
		introEnd:          ui.NewSignal(0.0),
		introOpen:         ui.NewSignal(false),

		showSettings:   ui.NewSignal(false),
		settingsTab:    ui.NewSignal(0),
		language:       ui.NewSignal(settings.Language),
		appearance:     ui.NewSignal(appearanceIndex(settings.Appearance)),
		volumeNorm:     ui.NewSignal(settings.VolumeNormalize),
		cacheLimit:     ui.NewSignal(mbString(settings.CacheLimitMB)),
		cacheBytes:     ui.NewSignal(int64(0)),
		autoUpdate:     ui.NewSignal(settings.AutoUpdate),
		updateBusy:     ui.NewSignal(false),
		updateState:    ui.NewSignal("idle"),
		updateDetail:   ui.NewSignal(""),
		updateAvail:    ui.NewSignal(""),
		updateProgress: ui.NewSignal(""),

		history:    ui.NewSignalFunc[[]store.HistoryItem](nil, nil),
		favs:       ui.NewSignalFunc[[]store.FavoriteItem](nil, nil),
		historyArt: ui.NewSignalFunc[map[string]string](map[string]string{}, nil),

		historyArtBusy: map[string]bool{},

		liveQuery:    ui.NewSignal(""),
		liveState:    ui.NewSignalFunc[*liveViewState](nil, nil),
		liveLimit:    ui.NewSignal(120),
		liveSelected: ui.NewSignal(""),

		configs:         ui.NewSignalFunc[[]store.SavedConfig](nil, nil),
		activeConfigLoc: ui.NewSignal(""),
		configInput:     ui.NewSignal(""),
		configBusy:      ui.NewSignal(false),
		configError:     ui.NewSignal(""),

		showSitePicker: ui.NewSignal(false),
		siteFilter:     ui.NewSignal(""),

		showDepot:    ui.NewSignal(false),
		depotTitle:   ui.NewSignal(""),
		depotEntries: ui.NewSignalFunc[[]moviego.DepotEntry](nil, nil),
		depotBusy:    ui.NewSignal(false),
		depotError:   ui.NewSignal(""),

		bridgeStatus: ui.NewSignal(bridge.Status()),
	}
	a.history.Set(st.History())
	a.favs.Set(st.Favorites())
	a.searchHistory.Set(append([]string(nil), settings.SearchHistory...))
	a.configs.Set(configs)
	if settings.ConfigSource != "" || len(configs) > 0 {
		a.homeLoading.Set(true)
	}
	return a, nil
}

// SetWindow attaches the native window used for full screen control.
func (a *App) SetWindow(w *mygo.Window) {
	a.win = w
	w.OnMinimize(func() {
		if a.pipMode != nil && a.pipMode.Peek() {
			return
		}
		a.hideToTray()
	})
	w.OnClose(func(e *mygo.CloseEvent) {
		if e.Quitting || (a.pipMode != nil && a.pipMode.Peek()) {
			return
		}
		if a.closeToTray != nil && a.closeToTray.Peek() && a.tray != nil {
			e.PreventDefault()
			a.hideToTray()
		}
	})
	a.setupTray()
}

// setupTray creates the notification-area icon with show/quit actions.
func (a *App) setupTray() {
	if a.tray != nil {
		return
	}
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "moviego",
		Icon:    TrayIconPNG(),
		ToolTip: "MovieGo",
		Menu: mygo.NewMenu([]*mygo.MenuItem{
			{Label: T("显示主界面"), Click: func(*mygo.MenuItem, *mygo.Window) { a.restoreFromTray() }},
			mygo.Separator(),
			{Label: T("退出"), Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
		}),
	})
	if err != nil {
		return
	}
	tray.OnClick(func() { a.restoreFromTray() })
	a.tray = tray
}

// minimizeToTray hides the main window into the notification area.
func (a *App) minimizeToTray() {
	if a.win == nil {
		return
	}
	if a.pipMode != nil && a.pipMode.Peek() {
		a.win.Minimize()
		return
	}
	a.hideToTray()
}

func (a *App) hideToTray() {
	if a.win == nil {
		return
	}
	if a.tray == nil {
		a.win.Minimize()
		return
	}
	a.win.Hide()
}

func (a *App) restoreFromTray() {
	if a.win == nil {
		return
	}
	a.win.Show()
	a.win.Restore()
	a.win.Focus()
	mygo.App.Focus()
}

// BringToFront restores and focuses the main window, as when the user
// launches the app again while it is already running.
func (a *App) BringToFront() {
	a.restoreFromTray()
}

// Close releases the bridge service.
func (a *App) Close() {
	a.persistDanmakuStyle()
	if a.tray != nil {
		a.tray.Destroy()
		a.tray = nil
	}
	if a.pipMode != nil && a.pipMode.Peek() {
		a.exitPip()
	}
	a.relayMu.Lock()
	if a.relay != nil {
		a.relay.close()
		a.relay = nil
	}
	a.relayMu.Unlock()
	a.hlsMu.Lock()
	if a.hlsSrv != nil {
		a.hlsSrv.close()
		a.hlsSrv = nil
	}
	a.hlsMu.Unlock()
	if a.uiCancel != nil {
		a.uiCancel()
	}
	if a.bridge != nil {
		a.bridge.Close()
	}
}

func (a *App) toast(msg string) {
	if a.ctx != nil {
		a.ctx.Toast(msg)
	}
}

// ensureBooted restores the last configuration once the window exists.
func (a *App) ensureBooted() {
	a.bootOnce.Do(func() {
		a.startMaintenance()
		settings := a.store.Settings()
		configs := a.store.Configs()
		var saved *store.SavedConfig
		for i := range configs {
			if configs[i].Location == settings.ConfigSource {
				c := configs[i]
				saved = &c
				break
			}
		}
		if saved == nil && len(configs) > 0 {
			c := configs[0]
			saved = &c
		}
		if saved != nil {
			if saved.Raw != "" {
				if ps, err := moviego.ParseSource([]byte(saved.Raw), saved.BaseURL); err == nil && ps.Config != nil {
					a.applyConfig(ps.Config, saved.Name, saved.Location, saved.Kind)
					return
				}
			}
			a.importLocation(saved.Location, saved.Kind, saved.Name)
			return
		}
		if loc := strings.TrimSpace(settings.ConfigSource); loc != "" {
			a.importLocation(loc, kindOfLocation(loc), settings.ConfigLabel)
			return
		}
		a.homeLoading.Set(false)
	})
}

// applyConfig installs a parsed configuration as the active one.
func (a *App) applyConfig(cfg *moviego.Config, name, location, kind string) {
	if cfg == nil {
		return
	}
	_ = kind
	a.svc.SetConfig(cfg, location)
	var supported []moviego.Site
	for _, site := range cfg.Sites {
		if site.Supported() {
			supported = append(supported, site)
		}
	}
	a.sites.Set(supported)
	if name == "" {
		name = cfg.Title
	}
	if name == "" {
		name = labelFromLocation(location)
	}
	a.configName.Set(name)
	if len(supported) > 0 {
		a.configMeta.Set(fmt.Sprintf(T("%d 个可用站点"), len(supported)))
	} else {
		a.configMeta.Set(T("没有可用的点播站点"))
	}
	a.activeConfigLoc.Set(location)
	_ = a.store.UpdateSettings(func(st *store.Settings) {
		st.ConfigSource = location
		st.ConfigLabel = name
	})
	a.homeCache = nil
	a.homeCacheSite = ""
	a.resetFilters()
	a.liveGen.Add(1)
	a.liveState.Set(nil)
	if a.route.Peek() == routeLive && a.ctx != nil {
		a.loadLive()
	}
	if len(supported) == 0 {
		a.homeGen.Add(1)
		a.homeLoading.Set(false)
		a.loadingMore.Set(false)
		a.homeError.Set(T("该配置中没有可用的点播站点"))
		a.cats.Set(nil)
		a.setCards(nil)
		a.siteKey.Set("")
		a.siteName.Set("")
		a.activeCat.Set("")
		a.activeCatName.Set("")
		a.page.Set(1)
		a.pageCount.Set(1)
		a.total.Set(0)
		return
	}
	a.homeError.Set("")
	a.selectSite(supported[0])
}

// selectSite switches the browsed site and loads its home content.
func (a *App) selectSite(site moviego.Site) {
	a.siteKey.Set(site.Key)
	a.siteName.Set(site.Name)
	a.activeCat.Set("")
	a.activeCatName.Set("")
	a.resetFilters()
	a.catFilters = nil
	a.homeCache = nil
	a.homeCacheSite = ""
	a.setCards(nil)
	a.page.Set(1)
	a.pageCount.Set(1)
	a.total.Set(0)
	a.moreError.Set("")
	a.loadingMore.Set(false)
	a.cats.Set(nil)
	a.homeError.Set("")
	a.homeLoading.Set(true)
	gen := a.homeGen.Add(1)
	c := a.ctx
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 80*time.Second)
		defer cancel()
		pr, err := a.svc.Home(ctx, site)
		c.Post(func() {
			if a.homeGen.Load() != gen {
				return
			}
			a.homeLoading.Set(false)
			if err != nil {
				a.homeError.Set(friendlyError(err))
				return
			}
			a.homeCache = pr
			a.homeCacheSite = site.Key
			a.catFilters = pr.Filters
			a.cats.Set(pr.Categories)
			a.setCards(pr.List)
			a.page.Set(maxInt(pr.Page, 1))
			a.pageCount.Set(maxInt(pr.PageCount, 1))
			a.total.Set(pr.Total)
			a.refreshBridgeStatus()
		})
	}()
}

func (a *App) setCards(items []moviego.VodItem) {
	out := make([]card, 0, len(items))
	for _, v := range items {
		a.cardSeq++
		out = append(out, card{Key: fmt.Sprintf("c%d", a.cardSeq), Vod: v})
	}
	a.cards.Set(out)
}

func (a *App) appendCards(items []moviego.VodItem) {
	if len(items) == 0 {
		return
	}
	out := append([]card(nil), a.cards.Peek()...)
	for _, v := range items {
		a.cardSeq++
		out = append(out, card{Key: fmt.Sprintf("c%d", a.cardSeq), Vod: v})
	}
	a.cards.Set(out)
}

// selectCategory shows the featured list for an empty id, or a category.
func (a *App) selectCategory(cat moviego.Category) {
	a.resetFilters()
	if cat.ID == "" {
		a.activeCat.Set("")
		a.activeCatName.Set("")
		if a.homeCache != nil && a.homeCacheSite == a.siteKey.Peek() {
			a.homeGen.Add(1)
			a.homeError.Set("")
			a.homeLoading.Set(false)
			a.loadingMore.Set(false)
			a.moreError.Set("")
			a.setCards(a.homeCache.List)
			a.page.Set(maxInt(a.homeCache.Page, 1))
			a.pageCount.Set(maxInt(a.homeCache.PageCount, 1))
			a.total.Set(a.homeCache.Total)
			return
		}
		if site, ok := a.svc.SiteByKey(a.siteKey.Peek()); ok {
			a.selectSite(site)
		}
		return
	}
	if a.activeCat.Peek() == cat.ID && a.homeError.Peek() == "" && len(a.cards.Peek()) > 0 {
		return
	}
	a.activeCat.Set(cat.ID)
	a.activeCatName.Set(cat.Name)
	a.filters.Set(a.catalogFiltersFor(cat.ID))
	a.loadCategoryPage(cat.ID, 1, true)
}

func (a *App) loadCategoryPage(tid string, pageNo int, replace bool) {
	site, ok := a.svc.SiteByKey(a.siteKey.Peek())
	if !ok {
		return
	}
	extend := a.selectedFilters()
	if replace {
		a.setCards(nil)
		a.homeError.Set("")
		a.homeLoading.Set(true)
		a.moreError.Set("")
	}
	gen := a.homeGen.Add(1)
	c := a.ctx
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
		defer cancel()
		pr, err := a.svc.CategoryWithFilters(ctx, site, tid, pageNo, extend)
		c.Post(func() {
			if a.homeGen.Load() != gen {
				return
			}
			a.homeLoading.Set(false)
			a.loadingMore.Set(false)
			if err != nil {
				if replace {
					a.homeError.Set(friendlyError(err))
				} else {
					a.moreError.Set(friendlyError(err))
				}
				a.refreshBridgeStatus()
				return
			}
			if replace {
				a.setCards(pr.List)
				groups := pr.Filters[tid]
				if len(groups) == 0 {
					groups = a.catalogFiltersFor(tid)
				}
				a.applyFilters(tid, groups)
			} else {
				a.appendCards(pr.List)
			}
			a.page.Set(maxInt(pr.Page, pageNo))
			a.pageCount.Set(maxInt(pr.PageCount, 1))
			a.total.Set(pr.Total)
			a.moreError.Set("")
			a.refreshBridgeStatus()
		})
	}()
}

func (a *App) resetFilters() {
	a.filters.Set(nil)
	a.filterSel.Set(map[string]string{})
}

// catalogFiltersFor returns the filter groups a category declared on the
// site's home response; category pages themselves do not repeat them.
func (a *App) catalogFiltersFor(tid string) []moviego.Filter {
	if tid == "" {
		return nil
	}
	if groups := a.catFilters[tid]; len(groups) > 0 {
		return groups
	}
	if a.homeCache != nil && a.homeCacheSite == a.siteKey.Peek() {
		return a.homeCache.Filters[tid]
	}
	return nil
}

func (a *App) applyFilters(tid string, groups []moviego.Filter) {
	a.filters.Set(groups)
	if tid == "" {
		return
	}
	cur := a.filterSel.Peek()
	if len(cur) == 0 {
		return
	}
	valid := map[string]map[string]bool{}
	for _, g := range groups {
		vals := map[string]bool{}
		for _, v := range g.Values {
			if v.Value != "" {
				vals[v.Value] = true
			}
		}
		valid[g.Key] = vals
	}
	next := map[string]string{}
	for k, v := range cur {
		if valid[k][v] {
			next[k] = v
		}
	}
	a.filterSel.Set(next)
}

func (a *App) selectedFilters() map[string]string {
	sel := a.filterSel.Peek()
	if len(sel) == 0 {
		return nil
	}
	groups := a.filters.Peek()
	if len(groups) == 0 {
		return nil
	}
	allowed := map[string]bool{}
	for _, g := range groups {
		allowed[g.Key] = true
	}
	out := map[string]string{}
	for k, v := range sel {
		if v != "" && allowed[k] {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// selectCatalogFilter applies one option of a category filter row: picking the
// default option, an empty value, or the option already picked clears the key.
func (a *App) selectCatalogFilter(row catalogFilterRow, index int) {
	if index < 0 || index >= len(row.Options) {
		return
	}
	cur := a.filterSel.Peek()
	next := make(map[string]string, len(cur)+1)
	for k, v := range cur {
		next[k] = v
	}
	opt := row.Options[index]
	already := index != row.Default && row.selectedIndex(cur) == index
	if index == row.Default || strings.TrimSpace(opt.Value) == "" || already {
		delete(next, row.Filter.Key)
	} else {
		next[row.Filter.Key] = opt.Value
	}
	a.filterSel.Set(next)
	if tid := a.activeCat.Peek(); tid != "" {
		a.loadCategoryPage(tid, 1, true)
	}
}

func (a *App) clearCatalogFilters() {
	if len(a.filterSel.Peek()) == 0 {
		return
	}
	a.filterSel.Set(map[string]string{})
	if tid := a.activeCat.Peek(); tid != "" {
		a.loadCategoryPage(tid, 1, true)
	}
}

func (a *App) homeMore() {
	if a.loadingMore.Peek() || a.homeLoading.Peek() {
		return
	}
	tid := a.activeCat.Peek()
	if tid == "" || a.page.Peek() >= a.pageCount.Peek() {
		return
	}
	a.loadingMore.Set(true)
	a.moreError.Set("")
	a.loadCategoryPage(tid, a.page.Peek()+1, false)
}

func (a *App) refreshHome() {
	if a.svc.Config() == nil {
		return
	}
	site, ok := a.svc.SiteByKey(a.siteKey.Peek())
	if !ok {
		return
	}
	if tid := a.activeCat.Peek(); tid != "" {
		a.homeCache = nil
		a.homeCacheSite = ""
		a.loadCategoryPage(tid, 1, true)
		return
	}
	a.selectSite(site)
}

// pickSite closes the site picker and loads the chosen site on the current page.
func (a *App) pickSite(site moviego.Site) {
	a.showSitePicker.Set(false)
	a.siteFilter.Set("")
	if a.siteKey.Peek() == site.Key && len(a.cards.Peek()) > 0 {
		return
	}
	a.selectSite(site)
}

// --- configuration import -------------------------------------------------

type importOutcome struct {
	raw    string
	base   string
	parsed *moviego.ParsedSource
	err    error
}

func (a *App) fetchAndParse(location string) importOutcome {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	raw, base, err := a.loader.Fetch(ctx, location)
	if err != nil {
		return importOutcome{err: err}
	}
	ps, err := moviego.ParseSource(raw, base)
	return importOutcome{raw: string(raw), base: base, parsed: ps, err: err}
}

// importLocation fetches a configuration from a URL or local file.
func (a *App) importLocation(location, kind, name string) {
	location = strings.TrimSpace(location)
	if location == "" {
		a.configError.Set(T("配置地址不能为空"))
		return
	}
	if kind == "" {
		kind = kindOfLocation(location)
	}
	a.configBusy.Set(true)
	a.configError.Set("")
	a.homeLoading.Set(true)
	c := a.ctx
	go func() {
		out := a.fetchAndParse(location)
		c.Post(func() {
			a.configBusy.Set(false)
			if out.err != nil {
				msg := friendlyError(out.err)
				a.configError.Set(msg)
				a.homeLoading.Set(false)
				a.homeError.Set(msg)
				a.toast(T("导入配置失败：") + msg)
				return
			}
			if out.parsed == nil {
				a.configError.Set(T("配置内容为空"))
				a.homeLoading.Set(false)
				return
			}
			if out.parsed.Config == nil && len(out.parsed.Depot) > 0 {
				a.homeLoading.Set(false)
				a.pendingImportURL = location
				a.pendingImportKind = kind
				a.depotTitle.Set(name)
				a.depotEntries.Set(out.parsed.Depot)
				a.depotBusy.Set(false)
				a.depotError.Set("")
				a.showDepot.Set(true)
				return
			}
			if out.parsed.Config == nil {
				msg := T("该配置中没有可用的点播站点")
				a.configError.Set(msg)
				a.homeLoading.Set(false)
				a.homeError.Set(msg)
				a.toast(msg)
				return
			}
			a.finishImport(out.raw, out.base, location, kind, name, out.parsed)
		})
	}()
}

func (a *App) finishImport(raw, base, location, kind, name string, ps *moviego.ParsedSource) {
	if ps == nil || ps.Config == nil {
		return
	}
	cfg := ps.Config
	if name == "" {
		name = cfg.Title
	}
	if name == "" {
		name = labelFromLocation(location)
	}
	if _, err := a.store.SaveConfig(store.SavedConfig{
		Name:     name,
		Location: location,
		Kind:     kind,
		Raw:      raw,
		BaseURL:  base,
	}); err != nil {
		a.configError.Set(T("保存配置失败：") + err.Error())
		a.toast(T("保存配置失败：") + err.Error())
		return
	}
	a.refreshConfigs()
	a.configInput.Set("")
	a.configError.Set("")
	a.applyConfig(cfg, name, location, kind)
	a.route.Set(routeHome)
	a.showSettings.Set(false)
	a.refreshBridgeStatus()
	a.toast(T("已启用配置：") + name)
}

// chooseDepot imports one repository from a multi-repository document.
func (a *App) chooseDepot(e moviego.DepotEntry) {
	if a.depotBusy.Peek() {
		return
	}
	a.depotBusy.Set(true)
	a.depotError.Set("")
	c := a.ctx
	go func() {
		out := a.fetchAndParse(e.URL)
		c.Post(func() {
			a.depotBusy.Set(false)
			if out.err != nil {
				if out.parsed != nil && len(out.parsed.Depot) > 0 {
					a.depotEntries.Set(out.parsed.Depot)
					a.depotError.Set("")
					return
				}
				a.depotError.Set(friendlyError(out.err))
				return
			}
			if out.parsed == nil {
				a.depotError.Set(T("仓库内容为空"))
				return
			}
			if out.parsed.Config == nil && len(out.parsed.Depot) > 0 {
				a.depotEntries.Set(out.parsed.Depot)
				a.depotError.Set("")
				return
			}
			if out.parsed.Config == nil {
				a.depotError.Set(T("该仓库没有可用的点播站点"))
				return
			}
			a.showDepot.Set(false)
			a.finishImport(out.raw, out.base, e.URL, "url", e.Name, out.parsed)
		})
	}()
}

func (a *App) closeDepot() {
	a.showDepot.Set(false)
	a.homeLoading.Set(false)
	a.depotBusy.Set(false)
	a.depotError.Set("")
}

// activateSaved makes a saved configuration active again.
func (a *App) activateSaved(c store.SavedConfig) {
	if c.Raw != "" {
		if ps, err := moviego.ParseSource([]byte(c.Raw), c.BaseURL); err == nil && ps.Config != nil {
			a.applyConfig(ps.Config, c.Name, c.Location, c.Kind)
			a.route.Set(routeHome)
			a.toast(T("已切换到配置：") + c.Name)
			return
		}
	}
	a.importLocation(c.Location, c.Kind, c.Name)
}

func (a *App) removeSaved(c store.SavedConfig) {
	wasActive := c.Location != "" && c.Location == a.activeConfigLoc.Peek()
	if err := a.store.RemoveConfig(c.ID); err != nil {
		a.toast(T("删除配置失败：") + err.Error())
		return
	}
	if wasActive {
		if remaining := a.store.Configs(); len(remaining) > 0 {
			// Fall through to the next saved configuration so the pages
			// immediately show its content instead of the removed one.
			a.refreshConfigs()
			a.activateSaved(remaining[0])
			a.toast(T("已删除配置：") + c.Name)
			return
		}
		a.clearActiveConfig()
	}
	a.refreshConfigs()
	a.toast(T("已删除配置：") + c.Name)
}

// clearActiveConfig drops the active site configuration and resets every page
// that was showing its content.
func (a *App) clearActiveConfig() {
	a.homeGen.Add(1)
	a.liveGen.Add(1)
	a.svc.SetConfig(nil, "")
	a.sites.Set(nil)
	a.configName.Set("")
	a.configMeta.Set("")
	a.activeConfigLoc.Set("")
	_ = a.store.UpdateSettings(func(st *store.Settings) {
		st.ConfigSource = ""
		st.ConfigLabel = ""
	})
	a.homeCache = nil
	a.homeCacheSite = ""
	a.catFilters = nil
	a.resetFilters()
	a.setCards(nil)
	a.cats.Set(nil)
	a.activeCat.Set("")
	a.activeCatName.Set("")
	a.siteKey.Set("")
	a.siteName.Set("")
	a.page.Set(1)
	a.pageCount.Set(1)
	a.total.Set(0)
	a.moreError.Set("")
	a.homeError.Set("")
	a.homeLoading.Set(false)
	a.loadingMore.Set(false)
	a.liveState.Set(nil)
	a.route.Set(routeHome)
}

func (a *App) refreshConfigs() {
	configs := a.store.Configs()
	a.configs.Set(configs)
	if a.configName.Peek() == "" && len(configs) > 0 {
		a.configName.Set(configs[0].Name)
	}
}

func (a *App) importFromInput() {
	loc := strings.TrimSpace(a.configInput.Get())
	if loc == "" {
		a.toast(T("请输入配置地址"))
		return
	}
	a.importLocation(loc, kindOfLocation(loc), "")
}

// --- detail -----------------------------------------------------------------

func (a *App) findVod(siteKey, vodID string) (moviego.VodItem, bool) {
	for _, c := range a.cards.Peek() {
		if c.Vod.SiteKey == siteKey && c.Vod.ID == vodID {
			return c.Vod, true
		}
	}
	for _, c := range a.searchCards.Peek() {
		if c.Vod.SiteKey == siteKey && c.Vod.ID == vodID {
			return c.Vod, true
		}
	}
	for _, f := range a.favs.Peek() {
		if f.SiteKey == siteKey && f.VodID == vodID {
			return moviego.VodItem{ID: f.VodID, Name: f.Name, Pic: f.Pic, Remarks: f.Remarks, Year: f.Year, Area: f.Area, TypeName: f.TypeName, SiteKey: f.SiteKey, SiteName: f.SiteName}, true
		}
	}
	if st := a.folder.Peek(); st != nil {
		for _, it := range st.Items {
			if (it.SiteKey == siteKey || it.SiteKey == "") && it.ID == vodID {
				if it.SiteKey == "" {
					it.SiteKey = st.SiteKey
				}
				if it.SiteName == "" {
					it.SiteName = st.SiteName
				}
				return it, true
			}
		}
	}
	for _, h := range a.history.Peek() {
		if h.SiteKey == siteKey && h.VodID == vodID {
			return moviego.VodItem{ID: h.VodID, Name: h.VodName, Pic: h.Pic, SiteKey: h.SiteKey, SiteName: h.SiteName}, true
		}
	}
	return moviego.VodItem{}, false
}

// openVod opens a card from any list. Items without an ID (for example Douban
// recommendations from a spider home page) search for their title instead.
func (a *App) openVod(v moviego.VodItem, autoPlay bool) {
	siteKey := strings.TrimSpace(v.SiteKey)
	if siteKey == "" {
		siteKey = a.siteKey.Peek()
		v.SiteKey = siteKey
	}
	if v.Action != "" {
		if site, ok := a.svc.SiteByKey(siteKey); ok {
			a.runSiteAction(site, v.Action)
			return
		}
	}
	if v.IsFolder() {
		if site, ok := a.svc.SiteByKey(siteKey); ok {
			a.openFolder(site, v)
			return
		}
	}
	if strings.TrimSpace(v.ID) == "" {
		if name := strings.TrimSpace(v.Name); name != "" {
			a.searchByTitle(name)
			return
		}
		a.toast(T("该内容暂无可打开的信息"))
		return
	}
	a.openDetail(siteKey, v.ID, autoPlay)
}

// openDetail opens the detail page for a video, optionally playing at once.
func (a *App) openDetail(siteKey, vodID string, autoPlay bool) {
	if vodID == "" {
		return
	}
	if siteKey == "" {
		siteKey = a.siteKey.Peek()
	}
	if found, ok := a.findVod(siteKey, vodID); ok {
		if found.Action != "" {
			if site, ok := a.svc.SiteByKey(siteKey); ok {
				a.runSiteAction(site, found.Action)
				return
			}
		}
		if found.IsFolder() {
			if site, ok := a.svc.SiteByKey(siteKey); ok {
				a.openFolder(site, found)
				return
			}
		}
	}
	if title, ok := searchPlaceholderTitle(vodID); ok {
		if found, foundOK := a.findVod(siteKey, vodID); foundOK && strings.TrimSpace(found.Name) != "" {
			title = found.Name
		}
		a.searchByTitle(title)
		return
	}
	site, ok := a.svc.SiteByKey(siteKey)
	if !ok {
		a.toast(T("找不到该站点，可能配置已切换"))
		return
	}
	cur := a.route.Peek()
	if cur != routeDetail {
		a.prevRoute.Set(cur)
	}
	vod := moviego.VodItem{ID: vodID, SiteKey: siteKey, SiteName: site.Name}
	if found, ok := a.findVod(siteKey, vodID); ok {
		vod = found
		if vod.Name == "" {
			vod.Name = site.Name
		}
	}
	stub := &detailState{Site: site, Vod: vod, Loading: true}
	a.detail.Set(stub)
	a.detailSource.Set(0)
	a.detailPlayEp.Set(-1)
	a.lineFailed.Set(map[string]bool{})
	a.detailExpanded.Set(false)
	a.detailBackdrop.Set("")
	a.detailSectionSizes = [detailSectionCount]ui.Reader[ui.Size]{}
	if a.detailScroll != nil {
		a.detailScroll.ScrollTo(0, 0)
	}
	a.otherSites.Set(nil)
	a.otherError.Set("")
	a.otherLoading.Set(false)
	a.comments.Set(nil)
	a.commentsError.Set("")
	a.commentsBusy.Set(false)
	if h, ok := a.store.HistoryFor(siteKey, vodID); ok {
		hh := h
		a.detailHistory.Set(&hh)
	} else {
		a.detailHistory.Set(nil)
	}
	a.searchBackDetail = false
	a.route.Set(routeDetail)
	gen := a.detailGen.Add(1)
	c := a.ctx
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
		defer cancel()
		d, err := a.svc.Detail(ctx, site, vodID)
		c.Post(func() {
			if a.detailGen.Load() != gen {
				return
			}
			nd := *stub
			nd.Loading = false
			if err != nil {
				nd.Error = friendlyError(err)
				a.detail.Set(&nd)
				a.refreshBridgeStatus()
				return
			}
			if d.Item.ID == "" {
				d.Item.ID = vodID
			}
			if d.Item.Name == "" {
				d.Item.Name = stub.Vod.Name
			}
			fillDetailFallbacks(&d.Item, stub.Vod)
			if d.Item.SiteKey == "" {
				d.Item.SiteKey = site.Key
			}
			if d.Item.SiteName == "" {
				d.Item.SiteName = site.Name
			}
			nd.Detail = d
			nd.Vod = d.Item
			preferred := -1
			if h, ok := a.store.HistoryFor(siteKey, vodID); ok {
				hh := h
				a.detailHistory.Set(&hh)
				if h.SourceIndex >= 0 && h.SourceIndex < len(d.Sources) {
					preferred = h.SourceIndex
				}
			} else {
				a.detailHistory.Set(nil)
			}
			srcIdx := defaultSourceIndex(d.Sources, preferred, a.lineFailed.Peek())
			a.detailSource.Set(srcIdx)
			gate := a.tmdb != nil && a.tmdb.Enabled()
			nd.Waiting = gate
			a.detail.Set(&nd)
			a.refreshBridgeStatus()
			a.loadOtherSites(nd.Vod.Name)
			if a.meta != nil {
				a.loadDetailMeta(gen, nd.Vod)
			}
			a.loadDetailTMDB(gen, nd.Vod)
			if gate {
				go func() {
					timer := time.NewTimer(5 * time.Second)
					defer timer.Stop()
					select {
					case <-timer.C:
						c.Post(func() { a.finishDetailGate(gen) })
					case <-a.uiCtx.Done():
					}
				}()
			}
			if autoPlay {
				a.playEpisode(&nd, srcIdx, a.initialEpisode(&nd, srcIdx), true)
			}
		})
	}()
}

// initialEpisode picks the saved episode of a source when there is one.
func (a *App) initialEpisode(d *detailState, srcIdx int) int {
	if d == nil || d.Detail == nil || srcIdx < 0 || srcIdx >= len(d.Detail.Sources) {
		return 0
	}
	if h, ok := a.store.HistoryFor(d.Site.Key, d.Vod.ID); ok && h.SourceIndex == srcIdx {
		if h.EpisodeIndex >= 0 && h.EpisodeIndex < len(d.Detail.Sources[srcIdx].Episodes) {
			return h.EpisodeIndex
		}
	}
	return 0
}

func (a *App) detailBack() {
	a.detailGen.Add(1)
	a.detail.Set(nil)
	prev := a.prevRoute.Peek()
	if prev == "" || prev == routeDetail {
		prev = routeHome
	}
	a.route.Set(prev)
	a.refreshLibrary()
}

func (a *App) retryDetail() {
	d := a.detail.Peek()
	if d == nil {
		return
	}
	a.openDetail(d.Site.Key, d.Vod.ID, false)
}

func (a *App) detailSelectSource(idx int) {
	d := a.detail.Peek()
	if d == nil || d.Detail == nil || idx < 0 || idx >= len(d.Detail.Sources) {
		return
	}
	a.detailSource.Set(idx)
}

// playSelected starts playback of the chosen source and episode.
func (a *App) playSelected(resume bool) {
	d := a.detail.Peek()
	if d == nil || d.Detail == nil || len(d.Detail.Sources) == 0 {
		a.toast(T("该影片暂无可播放线路"))
		return
	}
	srcIdx := a.detailSource.Peek()
	if srcIdx < 0 || srcIdx >= len(d.Detail.Sources) {
		srcIdx = 0
	}
	epIdx := 0
	h := a.detailHistory.Peek()
	if resume && h != nil && h.SourceIndex == srcIdx && h.EpisodeIndex >= 0 && h.EpisodeIndex < len(d.Detail.Sources[srcIdx].Episodes) {
		epIdx = h.EpisodeIndex
	}
	a.playEpisode(d, srcIdx, epIdx, resume)
}

func (a *App) toggleFavorite() {
	d := a.detail.Peek()
	if d == nil || d.Detail == nil {
		return
	}
	item := d.Detail.Item
	if item.ID == "" {
		return
	}
	added, err := a.store.ToggleFavorite(store.FavoriteItem{
		SiteKey:  d.Site.Key,
		SiteName: d.Site.Name,
		VodID:    item.ID,
		Name:     item.Name,
		Pic:      item.Pic,
		Remarks:  item.Remarks,
		Year:     item.Year,
		Area:     item.Area,
		TypeName: item.TypeName,
	})
	if err != nil {
		a.toast(T("收藏失败：") + err.Error())
		return
	}
	a.refreshLibrary()
	if added {
		a.toast(T("已加入收藏"))
	} else {
		a.toast(T("已取消收藏"))
	}
}

func (a *App) isFavorite(siteKey, vodID string) bool {
	for _, f := range a.favs.Get() {
		if f.SiteKey == siteKey && f.VodID == vodID {
			return true
		}
	}
	return false
}

// --- library ----------------------------------------------------------------

func (a *App) refreshLibrary() {
	a.history.Set(a.store.History())
	a.favs.Set(a.store.Favorites())
	a.ensureHistoryArtworks()
}

func (a *App) refreshDetailHistory() {
	d := a.detail.Peek()
	if d == nil {
		a.detailHistory.Set(nil)
		return
	}
	if h, ok := a.store.HistoryFor(d.Site.Key, d.Vod.ID); ok {
		hh := h
		a.detailHistory.Set(&hh)
	} else {
		a.detailHistory.Set(nil)
	}
}

func (a *App) removeHistoryItem(h store.HistoryItem) {
	if err := a.store.RemoveHistory(h.SiteKey, h.VodID); err != nil {
		a.toast(T("删除记录失败：") + err.Error())
		return
	}
	a.refreshLibrary()
	a.refreshDetailHistory()
	a.toast(T("已删除观看记录"))
}

func (a *App) clearHistory() {
	if err := a.store.ClearHistory(); err != nil {
		a.toast(T("清空失败：") + err.Error())
		return
	}
	a.refreshLibrary()
	a.refreshDetailHistory()
	a.toast(T("已清空观看历史"))
}

func (a *App) removeFavoriteItem(f store.FavoriteItem) {
	if err := a.store.RemoveFavorite(f.SiteKey, f.VodID); err != nil {
		a.toast(T("取消收藏失败：") + err.Error())
		return
	}
	a.refreshLibrary()
	a.toast(T("已取消收藏"))
}

// fillDetailFallbacks copies fields from a list card when the detail response
// leaves them empty.
func fillDetailFallbacks(dst *moviego.VodItem, stub moviego.VodItem) {
	if dst == nil {
		return
	}
	if dst.Pic == "" {
		dst.Pic = stub.Pic
	}
	if dst.Year == "" {
		dst.Year = stub.Year
	}
	if dst.Area == "" {
		dst.Area = stub.Area
	}
	if dst.TypeName == "" {
		dst.TypeName = stub.TypeName
	}
	if dst.Remarks == "" {
		dst.Remarks = stub.Remarks
	}
	if dst.Lang == "" {
		dst.Lang = stub.Lang
	}
	if dst.Score == "" {
		dst.Score = stub.Score
	}
	if dst.Actor == "" {
		dst.Actor = stub.Actor
	}
	if dst.Director == "" {
		dst.Director = stub.Director
	}
	if dst.Content == "" {
		dst.Content = stub.Content
	}
}

// --- search -----------------------------------------------------------------

func (a *App) setSearchScope(scope string) {
	a.searchScope.Set(scope)
	_ = a.store.UpdateSettings(func(st *store.Settings) { st.SearchScope = scope })
}

// searchPlaceholderTitle reports whether vodID is a Douban/navigation-list
// placeholder (for example "msearch:陈情令") rather than a real site detail.
func searchPlaceholderTitle(vodID string) (string, bool) {
	rest, ok := strings.CutPrefix(vodID, "msearch:")
	if !ok {
		return "", false
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "", false
	}
	// Spider lists use "msearch:###title###pic"; older lists use "msearch:title".
	rest = strings.TrimPrefix(rest, "###")
	if title, _, found := strings.Cut(rest, "###"); found {
		if title = strings.TrimSpace(title); title != "" {
			return title, true
		}
	}
	if title := strings.TrimSpace(rest); title != "" {
		return title, true
	}
	return "", false
}

// searchByTitle searches all configured sites for a title
// for navigation-only Douban cards instead of opening their fake detail.
func (a *App) searchByTitle(title string) {
	q := strings.TrimSpace(doubanmeta.SearchKeyword(title))
	if q == "" {
		q = strings.TrimSpace(title)
	}
	if q == "" {
		return
	}
	a.query.Set(q)
	if cur := a.route.Peek(); cur != routeSearch {
		if cur == routeDetail {
			a.searchBackDetail = true
		} else {
			a.prevRoute.Set(cur)
			a.searchBackDetail = false
		}
		a.route.Set(routeSearch)
	}
	a.runSearchMode(q, true)
}

// needsDoubanMeta reports whether a detail is missing fields that Douban
// metadata can supplement.
func needsDoubanMeta(item moviego.VodItem, det *moviego.VodDetail) bool {
	if strings.TrimSpace(item.Name) == "" {
		return false
	}
	content := item.Content
	if det != nil && det.Content != "" {
		content = det.Content
	}
	return item.Pic == "" || content == "" || item.Actor == "" || item.Director == "" ||
		item.Score == "" || item.Year == "" || item.Area == "" || item.TypeName == ""
}

func (a *App) loadDetailMeta(gen int64, item moviego.VodItem) {
	c := a.ctx
	if c == nil || a.meta == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		meta, err := a.meta.Lookup(ctx, doubanmeta.Query{
			Title:    item.Name,
			Year:     item.Year,
			TypeName: item.TypeName,
		})
		if err != nil || meta == nil {
			return
		}
		c.Post(func() {
			if a.detailGen.Load() != gen {
				return
			}
			cur := a.detail.Peek()
			if cur == nil || cur.Detail == nil || cur.Vod.ID != item.ID {
				return
			}
			nd := *cur
			det := *cur.Detail
			it := det.Item
			applyDoubanMeta(&it, &det, meta)
			det.Item = it
			nd.Vod = it
			nd.Detail = &det
			nd.Meta = meta
			a.detail.Set(&nd)
			a.loadComments(meta)
			a.loadDetailBackdrop(meta)
			a.loadDoubanRecommendations(gen, meta)
		})
	}()
}

func applyDoubanMeta(item *moviego.VodItem, det *moviego.VodDetail, meta *doubanmeta.Detail) {
	if item == nil || meta == nil {
		return
	}
	if item.Pic == "" && meta.Cover != "" {
		item.Pic = meta.Cover
	}
	if det != nil {
		if meta.Overview != "" && isPlaceholderSynopsis(det.Content) && isPlaceholderSynopsis(item.Content) {
			det.Content = meta.Overview
			item.Content = meta.Overview
		} else if det.Content == "" && item.Content != "" {
			det.Content = item.Content
		}
	}
	if item.Year == "" && meta.Year != "" {
		item.Year = meta.Year
	}
	if item.Area == "" && len(meta.Countries) > 0 {
		item.Area = strings.Join(meta.Countries, " / ")
	}
	if item.TypeName == "" {
		if len(meta.Genres) > 0 {
			item.TypeName = strings.Join(meta.Genres, " · ")
		} else if label := meta.KindLabel(); label != "" {
			item.TypeName = applyDoubanKindLabel(label)
		}
	}
	if item.Lang == "" && len(meta.Languages) > 0 {
		item.Lang = strings.Join(meta.Languages, " / ")
	}
	if item.Score == "" && meta.HasRating && meta.Rating > 0 {
		item.Score = fmt.Sprintf(T("豆瓣 %.1f"), meta.Rating)
	}
	if item.Director == "" && len(meta.Directors) > 0 {
		var names []string
		for _, p := range meta.Directors {
			if name := strings.TrimSpace(p.Name); name != "" {
				names = append(names, name)
			}
		}
		item.Director = strings.Join(names, " / ")
	}
	if item.Actor == "" && len(meta.Cast) > 0 {
		var names []string
		for _, p := range meta.Cast {
			if name := strings.TrimSpace(p.Name); name != "" {
				names = append(names, name)
				if len(names) >= 12 {
					break
				}
			}
		}
		item.Actor = strings.Join(names, " / ")
	}
}

func (a *App) runSearch() {
	a.runSearchMode(a.query.Get(), false)
}

func (a *App) openSearchResult(c card) {
	a.openVod(c.Vod, false)
}

func (a *App) runSearchMode(rawQuery string, forceAll bool) {
	q := strings.TrimSpace(rawQuery)
	if q == "" {
		a.toast(T("请输入搜索关键词"))
		return
	}
	if a.svc.Config() == nil {
		a.toast(T("请先导入配置"))
		return
	}
	scope := a.searchScope.Peek()
	if forceAll {
		scope = "all"
	}
	curKey := a.siteKey.Peek()
	var targets []moviego.Site
	for _, site := range a.sites.Peek() {
		if !site.SupportsSearch() {
			continue
		}
		if scope == "current" && site.Key != curKey {
			continue
		}
		targets = append(targets, site)
	}
	if len(targets) == 0 {
		a.toast(T("当前没有可搜索的站点"))
		return
	}
	a.addSearchHistory(q)
	gen := a.searchGen.Add(1)
	a.searchCards.Set(nil)
	a.searchFilter.Set("")
	a.searchState.Set("loading")
	a.searchDone.Set(0)
	a.searchTotal.Set(len(targets))
	a.searchSummary.Set(T("聚合搜索 · 正在搜索…"))
	c := a.ctx
	sem := make(chan struct{}, 30)
	done := 0
	found := 0
	total := len(targets)
	agg := newSearchAggregator()
	for _, site := range targets {
		go func(site moviego.Site) {
			sem <- struct{}{}
			defer func() { <-sem }()
			if a.searchGen.Load() != gen {
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
			pr, err := a.svc.Search(ctx, site, q, 1)
			cancel()
			c.Post(func() {
				if a.searchGen.Load() != gen {
					return
				}
				done++
				if err == nil && pr != nil && len(pr.List) > 0 {
					agg.AddSite(site, pr.List, q)
					cards := agg.Cards(q)
					found = len(cards)
					a.searchCards.Set(cards)
				}
				a.searchDone.Set(done)
				if done >= total {
					if found > 0 {
						a.searchState.Set("done")
					} else {
						a.searchState.Set("empty")
					}
					a.searchSummary.Set(searchSummaryText(found, total, a.searchState.Peek()))
					a.refreshBridgeStatus()
				} else {
					a.searchSummary.Set(searchSummaryText(found, total, "loading"))
				}
			})
		}(site)
	}
}

// stopSearch cancels a running search and keeps what it has found.
func (a *App) stopSearch() {
	if a.searchState.Peek() != "loading" {
		return
	}
	a.searchGen.Add(1)
	a.searchState.Set("stopped")
	a.searchSummary.Set(searchSummaryText(len(a.searchCards.Peek()), a.searchTotal.Peek(), "stopped"))
}

// searchSummaryText is the line under the results title.
func searchSummaryText(found, total int, state string) string {
	if state == "empty" {
		return fmt.Sprintf(T("已搜索 %d 个站点，没有找到相关影片"), total)
	}
	return fmt.Sprintf(T("聚合搜索 · 已返回 %d 条"), found)
}

// --- playback ---------------------------------------------------------------

func (a *App) playEpisode(d *detailState, srcIdx, epIdx int, resume bool) {
	if d == nil || d.Detail == nil || len(d.Detail.Sources) == 0 {
		return
	}
	if srcIdx < 0 || srcIdx >= len(d.Detail.Sources) {
		srcIdx = 0
	}
	src := d.Detail.Sources[srcIdx]
	if len(src.Episodes) == 0 {
		a.toast(T("该线路没有可播放的剧集"))
		return
	}
	if epIdx < 0 || epIdx >= len(src.Episodes) {
		epIdx = 0
	}
	a.saveProgress()
	a.playGen.Add(1)
	a.player.Set(nil)
	a.pStatus.Set(playerStatus{})
	a.playerDur.Set(0)
	vod := d.Detail.Item
	if vod.Name == "" {
		vod = d.Vod
	}
	if vod.ID == "" {
		vod.ID = d.Vod.ID
	}
	if vod.SiteKey == "" {
		vod.SiteKey = d.Site.Key
	}
	if vod.SiteName == "" {
		vod.SiteName = d.Site.Name
	}
	a.playTried = map[string]bool{lineKey(srcIdx, src): true}
	a.playErrGen = 0
	a.playSwitchPending = false
	a.playForce = false
	a.playForceTried = false
	a.playSwitchToken++
	sess := &playSession{Site: d.Site, Vod: vod, Sources: d.Detail.Sources, SourceIdx: srcIdx, EpIdx: epIdx}
	if resume {
		if h, ok := a.store.HistoryFor(d.Site.Key, vod.ID); ok && h.SourceIndex == srcIdx && h.EpisodeIndex == epIdx && h.Duration > 0 && h.Position > 8 && h.Position < h.Duration-8 {
			sess.Resume = h.Position
		}
	}
	a.playerInfo.Set(sess)
	a.detailSource.Set(srcIdx)
	a.detailPlayEp.Set(epIdx)
	if !a.playerOpen.Peek() {
		a.capturePlayerOrigin()
		a.playerOpen.Set(true)
		a.chromeVisible.Set(true)
	}
	a.startPlayLoad(sess)
}

// playerStatus is the comparable snapshot the player view renders from.
type playerStatus struct {
	State         mpv.State
	Position      float64
	Duration      float64
	Paused        bool
	Buffering     bool
	EOF           bool
	Seekable      bool
	ErrMsg        string
	Speed         int64
	CacheDuration float64
	VideoWidth    int
	VideoHeight   int
}

func snapshotStatus(s mpv.Snapshot) playerStatus {
	vw, vh := s.VideoWidth, s.VideoHeight
	if vw <= 0 || vh <= 0 {
		for _, tr := range s.Tracks {
			if tr.Type == mpv.TrackVideo && tr.Width > 0 && tr.Height > 0 {
				vw, vh = tr.Width, tr.Height
				break
			}
		}
	}
	st := playerStatus{
		State:         s.State,
		Position:      s.Position.Seconds(),
		Duration:      s.Duration.Seconds(),
		Paused:        s.Paused,
		Buffering:     s.Buffering,
		EOF:           s.EOF,
		Seekable:      s.Seekable,
		CacheDuration: s.CacheDuration.Seconds(),
		VideoWidth:    vw,
		VideoHeight:   vh,
	}
	if s.Err != nil {
		st.ErrMsg = s.Err.Error()
	}
	return st
}

func equalTrackList(a, b []mpv.Track) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// resetPlayerTracks clears the audio and subtitle track state for a new session.
func (a *App) resetPlayerTracks() {
	a.hideDanmakuPanel()
	a.resetDanmaku()
	a.audioTracks.Set(nil)
	a.subTracks.Set(nil)
	a.audioTrackID.Set(0)
	a.subTrackID.Set(0)
	a.audioOpen.Set(false)
	a.subOpen.Set(false)
}

// syncPlayerTracks mirrors the libmpv track list into UI signals.
func (a *App) syncPlayerTracks(snap mpv.Snapshot) {
	var audio, subs []mpv.Track
	for _, tr := range snap.Tracks {
		switch tr.Type {
		case mpv.TrackAudio:
			audio = append(audio, tr)
		case mpv.TrackSub:
			subs = append(subs, tr)
		}
	}
	a.audioTracks.Set(audio)
	a.subTracks.Set(subs)
	a.audioTrackID.Set(snap.AudioTrackID)
	a.subTrackID.Set(snap.SubTrackID)
	if len(audio) <= 1 && a.audioOpen.Peek() {
		a.audioOpen.Set(false)
	}
	if len(subs) <= 1 && a.subOpen.Peek() {
		a.subOpen.Set(false)
	}
}

func (a *App) toggleAudioPanel() {
	open := !a.audioOpen.Peek()
	a.audioOpen.Set(open)
	if open {
		a.subOpen.Set(false)
		a.introOpen.Set(false)
		a.aspectOpen.Set(false)
		a.hideDanmakuPanel()
	}
	a.showPlayerChrome()
}

func (a *App) toggleSubPanel() {
	open := !a.subOpen.Peek()
	a.subOpen.Set(open)
	if open {
		a.audioOpen.Set(false)
		a.introOpen.Set(false)
		a.aspectOpen.Set(false)
		a.hideDanmakuPanel()
	}
	a.showPlayerChrome()
}

func (a *App) toggleAspectPanel() {
	open := !a.aspectOpen.Peek()
	a.aspectOpen.Set(open)
	if open {
		a.introOpen.Set(false)
		a.audioOpen.Set(false)
		a.subOpen.Set(false)
		a.hideDanmakuPanel()
	}
	a.showPlayerChrome()
}

// playerPlaying reports whether the play/pause button should show the pause icon.
func playerPlaying(st playerStatus) bool {
	if st.Paused {
		return false
	}
	switch st.State {
	case mpv.StatePlaying, mpv.StateBuffering, mpv.StateLoading:
		return true
	}
	return false
}

func (a *App) startPlayLoad(sess *playSession) {
	if sess == nil || (!sess.IsLive && len(sess.Sources) == 0) {
		return
	}
	gen := a.playGen.Add(1)
	a.playerErr.Set("")
	a.playSwitchPending = false
	a.playSwitchToken++
	a.clearSeekBusy()
	a.pStatus.Set(playerStatus{})
	a.playerDur.Set(0)
	a.pRanges.Set(nil)
	a.resetPlayerTracks()
	a.prepareIntro(sess)
	flag, epURL := "", ""
	if sess.IsLive {
		epURL = strings.TrimSpace(sess.LiveURL)
		flag = "live"
		if epURL == "" {
			a.playerErr.Set(T("直播地址无效"))
			return
		}
	} else {
		if sess.SourceIdx < 0 || sess.SourceIdx >= len(sess.Sources) {
			a.playerErr.Set(T("播放线路无效"))
			return
		}
		src := sess.Sources[sess.SourceIdx]
		if sess.EpIdx < 0 || sess.EpIdx >= len(src.Episodes) {
			a.playerErr.Set(T("剧集无效"))
			return
		}
		flag = src.Flag
		epURL = src.Episodes[sess.EpIdx].URL
	}
	a.loadDanmaku(sess)
	a.playerLoading.Set(true)
	hasBackup := false
	if !sess.IsLive && sess.SourceIdx >= 0 && sess.SourceIdx < len(sess.Sources) && sess.EpIdx >= 0 && sess.EpIdx < len(sess.Sources[sess.SourceIdx].Episodes) {
		hasBackup = len(planLineCandidates(sess.Sources, sess.Vod.Name, sess.SourceIdx, sess.EpIdx, a.playTried, 1)) > 0
	}
	attemptNo := 1
	if len(a.playTried) > 1 {
		attemptNo = 2
	}
	c := a.ctx
	// Create the player while the spider resolves the play address, so mpv's
	// initialization overlaps the network wait instead of delaying playback.
	p, oerr := mpv.New(mpv.Options{
		// Keep mpv as permissive as ExoPlayer: odd containers, unusual
		// segment extensions and cross-protocol playlists still play.
		ExtraOptions: lenientMPVOptions(),
		OnStateChange: func() {
			c.Post(func() { a.onPlayerNotify(gen) })
		},
		OnEndFile: func(ferr error) {
			c.Post(func() {
				if a.playGen.Load() != gen {
					return
				}
				if ferr != nil {
					if a.handlePlaybackError(gen, sess, a.pStatus.Peek().Position, ferr.Error()) {
						return
					}
					a.playerErr.Set(T("播放出错：") + ferr.Error())
					return
				}
				a.onEpisodeEnded()
			})
		},
	})
	if oerr != nil {
		a.playerLoading.Set(false)
		a.playerErr.Set(T("播放器初始化失败：") + oerr.Error())
		return
	}
	go func() {
		var resolved *moviego.ResolvedPlay
		if sess.IsLive {
			resolved = &moviego.ResolvedPlay{URL: epURL, Header: mergeHeaderMaps(sess.LiveHeader)}
		} else {
			timeout := 90 * time.Second
			if hasBackup {
				timeout = 30 * time.Second
			}
			if attemptNo > 1 {
				timeout = 15 * time.Second
			}
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			spec, err := a.svc.Play(ctx, sess.Site, flag, epURL)
			if err == nil {
				resolved, err = a.svc.ResolvePlay(ctx, sess.Site, spec, flag)
			}
			if err != nil {
				c.Post(func() {
					_ = p.Close()
					if a.playGen.Load() != gen {
						return
					}
					// Spiders that talk to flaky upstream APIs often time out
					// once and succeed on the next try; retry the lookup a
					// couple of times before dropping the line.
					if sess.ResolveRetries < 2 && shouldRetryResolve(err) {
						next := *sess
						next.ResolveRetries++
						a.playerLoading.Set(true)
						c.After(700*time.Millisecond, func() {
							if a.playGen.Load() != gen {
								return
							}
							a.playerInfo.Set(&next)
							a.startPlayLoad(&next)
						})
						return
					}
					a.playerLoading.Set(false)
					if a.failoverLine(sess, sess.Resume, T("解析失败")) {
						a.refreshBridgeStatus()
						return
					}
					msg := friendlyError(err)
					if len(a.playTried) > 1 {
						msg = fmt.Sprintf(T("所有线路都无法播放：%s"), msg)
					}
					a.playerErr.Set(msg)
					a.refreshBridgeStatus()
				})
				return
			}
		}
		playURL := resolved.URL
		headers := playbackRequestHeaders(resolved.Header, playURL, sess.IsLive)
		if !sess.IsLive {
			playURL = a.maybeRepairHLS(playURL, headers)
		}
		resume := sess.Resume
		c.Post(func() {
			if a.playGen.Load() != gen {
				_ = p.Close()
				return
			}
			_ = p.SetVolume(clamp01(a.volume.Peek()) * 100)
			_ = p.SetMuted(a.muted.Peek())
			_ = p.SetSpeed(a.rate.Peek())
			openOpts := libmpvOpenOptions(headers, resume)
			force := a.playForce
			if force {
				// Force mode: no local relay or read-ahead, no stream-info
				// probing, and the container is taken from the URL when known.
				configureForcePlayback(p, playURL)
			} else {
				// Bounded parallel range reads and HLS VOD prefetch speed up
				// sources that throttle one connection. Live streams and URLs
				// already served by a local proxy keep the direct path.
				if !sess.IsLive && canAccelerateMedia(playURL) {
					openOpts.NetworkAcceleration = true
				}
				playURL = a.relayMediaURL(playURL)
			}
			if oerr := p.Open(playURL, openOpts); oerr != nil {
				_ = p.Close()
				a.playerLoading.Set(false)
				if a.failoverLine(sess, sess.Resume, T("无法播放")) {
					return
				}
				a.playerErr.Set(T("无法打开视频：") + oerr.Error())
				return
			}
			if !sess.IsLive && sess.SourceIdx >= 0 && sess.SourceIdx < len(sess.Sources) {
				a.markLineFailed(sess.SourceIdx, sess.Sources[sess.SourceIdx], false)
				if sess.LineSwitched {
					a.toast(fmt.Sprintf(T("已切换到线路「%s」"), sourceLabel(sess.Sources[sess.SourceIdx])))
				} else if sess.Refreshed {
					a.toast(T("已刷新播放地址"))
				}
			}
			applyVolumeNormalization(p, a.volumeNorm.Peek())
			applyPlayerAspect(p, a.aspect.Peek())
			a.playerLoading.Set(false)
			a.player.Set(p)
			a.onPlayerNotify(gen)
			a.startStartupWatchdog(gen, sess)
			a.showPlayerChrome()
			a.refreshBridgeStatus()
		})
	}()
}

// lenientMPVOptions relaxes mpv's libavformat probing so unusual sources play
// instead of being rejected: any HLS segment extension is accepted (including
// extensionless or mismatched segments), weak format detection is enough, and
// playlists may reference insecure or local URLs.
func lenientMPVOptions() map[string]string {
	return map[string]string{
		"demuxer-lavf-o":          "http_multiple=0,allowed_extensions=ALL,extension_picky=0",
		"demuxer-lavf-probescore": "1",
		"load-unsafe-playlists":   "yes",
	}
}

// forcedDemuxerFormat maps a media URL to the libavformat demuxer to force
// when probing fails, or "" when the URL gives no hint.
func forcedDemuxerFormat(raw string) string {
	lower := strings.ToLower(raw)
	if i := strings.IndexAny(lower, "?#"); i >= 0 {
		lower = lower[:i]
	}
	ext := strings.ToLower(path.Ext(lower))
	if ext == "" {
		// Local proxy URLs hide the real address in a query token.
		switch {
		case strings.Contains(lower, "m3u8"):
			return "hls"
		case strings.Contains(lower, ".mpd"):
			return "dash"
		}
	}
	switch ext {
	case ".m3u8":
		return "hls"
	case ".mpd":
		return "dash"
	case ".ts", ".m2ts":
		return "mpegts"
	case ".mp4", ".m4v", ".mov":
		return "mov"
	case ".flv":
		return "flv"
	case ".mkv", ".webm":
		return "matroska"
	case ".avi":
		return "avi"
	case ".mp3":
		return "mp3"
	case ".aac":
		return "aac"
	}
	return ""
}

// configureForcePlayback switches a freshly created player to the most
// permissive mode: skip stream-info probing, accept the weakest format
// detection, and force the container when the URL names one.
func configureForcePlayback(p *mpv.Player, rawURL string) {
	if p == nil {
		return
	}
	_ = p.SetPropertyString("demuxer-lavf-probe-info", "no")
	_ = p.SetPropertyString("demuxer-lavf-analyzeduration", "0")
	_ = p.SetPropertyString("demuxer-lavf-probescore", "1")
	if format := forcedDemuxerFormat(rawURL); format != "" {
		_ = p.SetPropertyString("demuxer-lavf-format", format)
	}
}

// canAccelerateMedia reports whether the player's network acceleration
// (bounded parallel range reads and HLS VOD prefetch) applies to a source:
// direct HTTP(S) VOD only, never live streams or local proxies.
func canAccelerateMedia(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "", "127.0.0.1", "localhost", "::1":
		return false
	}
	return true
}

// libmpvOpenOptions converts play request headers and resume seconds into
// mpv.OpenOptions for the libmpv player.
func libmpvOpenOptions(headers map[string]string, resume float64) mpv.OpenOptions {
	opts := mpv.OpenOptions{}
	if resume > 0 {
		opts.StartTime = time.Duration(resume * float64(time.Second))
	}
	if len(headers) == 0 {
		return opts
	}
	extra := map[string]string{}
	for k, v := range headers {
		if strings.TrimSpace(v) == "" {
			continue
		}
		switch {
		case strings.EqualFold(k, "user-agent"):
			opts.UserAgent = v
		case strings.EqualFold(k, "referer"), strings.EqualFold(k, "referrer"):
			opts.Referrer = v
		default:
			extra[k] = v
		}
	}
	if len(extra) > 0 {
		opts.Headers = extra
	}
	return opts
}

// beginSeek marks an exact seek as in flight so the player shows its buffering
// indicator until playback really resumes at the target. seekMinVisible keeps
// the indicator on screen long enough to be seen, and seekProgressSec is how
// far playback must advance past the landing point before the seek counts as
// done: mpv reports the seek target as time-pos the moment the demuxer jumps,
// while the picture may still be frozen waiting for data, and paused-for-cache
// can stay unset, so a target preview must not settle the seek.
const (
	seekMinVisible  = 500 * time.Millisecond
	seekProgressSec = 0.25
)

func (a *App) beginSeek(target float64) {
	if target < 0 {
		target = 0
	}
	gen := a.seekGen.Add(1)
	a.seekTarget = target
	a.seekAt = time.Now()
	a.seekLanded = false
	if !a.seekBusy.Peek() {
		a.seekBusy.Set(true)
	}
	c := a.ctx
	if c == nil {
		return
	}
	// A seek that lands while paused may not produce another player
	// notification; settle it with a short recheck, and drop the indicator
	// after a timeout if the seek never lands.
	c.After(600*time.Millisecond, func() {
		if a.seekGen.Load() == gen {
			a.settleSeek(a.pStatus.Peek())
		}
	})
	c.After(8*time.Second, func() {
		if a.seekGen.Load() == gen {
			a.clearSeekBusy()
		}
	})
}

// settleSeek clears the seek indicator once playback reaches the seek target
// and keeps advancing there.
func (a *App) settleSeek(st playerStatus) {
	if !a.seekBusy.Peek() {
		return
	}
	if st.ErrMsg != "" || st.State == mpv.StateIdle || st.State == mpv.StateEnded {
		a.clearSeekBusy()
		return
	}
	if st.Buffering || st.State == mpv.StateLoading {
		// mpv is still waiting for data; a time-pos preview must not settle us.
		a.seekLanded = false
		return
	}
	if absFloat(st.Position-a.seekTarget) > 1.5 {
		a.seekLanded = false
		return
	}
	if st.Paused {
		// A paused player decodes the target frame without advancing further.
		a.settleSeekDone()
		return
	}
	if !a.seekLanded {
		a.seekLanded = true
		a.seekLandPos = st.Position
		return
	}
	if st.Position-a.seekLandPos < seekProgressSec {
		return
	}
	a.settleSeekDone()
}

func (a *App) settleSeekDone() {
	if remain := seekMinVisible - time.Since(a.seekAt); remain > 0 {
		if c := a.ctx; c != nil {
			gen := a.seekGen.Load()
			c.After(remain, func() {
				if a.seekGen.Load() == gen {
					a.clearSeekBusy()
				}
			})
		}
		return
	}
	a.clearSeekBusy()
}

func (a *App) clearSeekBusy() {
	a.seekGen.Add(1)
	a.seekTarget = -1
	if a.seekBusy.Peek() {
		a.seekBusy.Set(false)
	}
}

// onPlayerNotify copies the libmpv snapshot into the UI signals.
func (a *App) onPlayerNotify(gen int64) {
	if a.playGen.Load() != gen {
		return
	}
	p := a.player.Peek()
	if p == nil {
		return
	}
	snap := p.Snapshot()
	st := snapshotStatus(snap)
	if st.Paused || st.EOF || st.State == mpv.StateIdle {
		st.Speed = 0
	} else {
		st.Speed = a.pStatus.Peek().Speed
	}
	ranges := append([]mpv.CacheRange(nil), snap.CachedRanges...)
	if len(ranges) == 0 && snap.CacheDuration > 0 && snap.Duration > 0 && snap.Position >= 0 {
		end := snap.Position + snap.CacheDuration
		if end > snap.Duration {
			end = snap.Duration
		}
		if end > snap.Position {
			ranges = []mpv.CacheRange{{Start: snap.Position, End: end}}
		}
	}
	if st.CacheDuration <= 0 && len(ranges) > 0 {
		best := 0.0
		for _, r := range ranges {
			if d := (r.End - r.Start).Seconds(); d > best {
				best = d
			}
		}
		st.CacheDuration = best
	}
	a.pRanges.Set(ranges)
	a.pStatus.Set(st)
	a.settleSeek(st)
	a.syncPlayerTracks(snap)
	a.playerDur.Set(st.Duration)
	if a.playSwitchPending && a.playSwitchGen == gen && st.Position >= a.playSwitchBase+1 {
		a.playSwitchPending = false
		a.playSwitchToken++
		a.playErrGen = 0
	}
	if st.ErrMsg != "" && a.playerErr.Peek() == "" {
		if a.handlePlaybackError(gen, a.playerInfo.Peek(), st.Position, st.ErrMsg) {
			return
		}
		a.playerErr.Set(T("播放出错：") + st.ErrMsg)
	}
	a.maybeSkipIntro(p, st)
}

// playerStage binds one libmpv player to the volume, rate and mute signals.
func (a *App) playerStage(p *mpv.Player) {
	ui.OnCleanup(func() { _ = p.Close() })
	ui.Watch(a.volume.Get, func(v, _ float64) { _ = p.SetVolume(v * 100) })
	ui.Watch(a.muted.Get, func(m, _ bool) { _ = p.SetMuted(m) })
	ui.Watch(a.rate.Get, func(r, _ float64) { _ = p.SetSpeed(r) })
	ui.Watch(a.volumeNorm.Get, func(on, _ bool) { applyVolumeNormalization(p, on) })
	mpv.View(p).Style(s.Size(s.Fill))
}

func (a *App) togglePlay() {
	p := a.player.Peek()
	if p == nil {
		return
	}
	a.showPlayerChrome()
	st := a.pStatus.Peek()
	switch st.State {
	case mpv.StatePlaying, mpv.StateBuffering, mpv.StateLoading:
		_ = p.Pause()
		a.saveProgress()
	case mpv.StateEnded:
		_ = p.Seek(0)
		_ = p.Play()
	default:
		_ = p.Play()
	}
}

func (a *App) onEpisodeEnded() {
	sess := a.playerInfo.Peek()
	if sess == nil || sess.IsLive || sess.SourceIdx < 0 || sess.SourceIdx >= len(sess.Sources) {
		return
	}
	if !a.autoNext.Peek() {
		a.toast(T("已播放完毕"))
		return
	}
	src := sess.Sources[sess.SourceIdx]
	if next, ok := adjacentEpisode(src.Episodes, sess.Vod.Name, sess.EpIdx, 1); ok {
		if d := a.detail.Peek(); d != nil && d.Detail != nil {
			a.playEpisode(d, sess.SourceIdx, next, false)
			return
		}
	}
	a.toast(T("已播放完毕"))
}

func (a *App) switchEpisode(delta int) {
	sess := a.playerInfo.Peek()
	if sess == nil || sess.IsLive || sess.SourceIdx < 0 || sess.SourceIdx >= len(sess.Sources) {
		return
	}
	src := sess.Sources[sess.SourceIdx]
	next, ok := adjacentEpisode(src.Episodes, sess.Vod.Name, sess.EpIdx, delta)
	if !ok {
		if delta < 0 {
			a.toast(T("已经是第一集"))
		} else {
			a.toast(T("已经是最后一集"))
		}
		return
	}
	if d := a.detail.Peek(); d != nil && d.Detail != nil {
		a.playEpisode(d, sess.SourceIdx, next, false)
	}
}

func (a *App) retryPlay() {
	sess := a.playerInfo.Peek()
	if sess == nil {
		return
	}
	a.player.Set(nil)
	a.startPlayLoad(sess)
}

// saveProgress writes the current playback position to history.
func (a *App) saveProgress() {
	if a.player.Peek() == nil {
		return
	}
	sess := a.playerInfo.Peek()
	if sess == nil || sess.IsLive {
		return
	}
	st := a.pStatus.Peek()
	dur := st.Duration
	if dur <= 0 {
		return
	}
	pos := st.Position
	if pos < 0 {
		pos = 0
	}
	if pos > dur {
		pos = dur
	}
	if sess.SourceIdx < 0 || sess.SourceIdx >= len(sess.Sources) {
		return
	}
	src := sess.Sources[sess.SourceIdx]
	if sess.EpIdx < 0 || sess.EpIdx >= len(src.Episodes) {
		return
	}
	ep := src.Episodes[sess.EpIdx]
	vod := sess.Vod
	_ = a.store.SaveHistory(store.HistoryItem{
		SiteKey:      sess.Site.Key,
		SiteName:     sess.Site.Name,
		VodID:        vod.ID,
		VodName:      vod.Name,
		Pic:          vod.Pic,
		Flag:         src.Flag,
		FlagName:     sourceLabel(src),
		EpisodeName:  ep.Name,
		EpisodeIndex: sess.EpIdx,
		SourceIndex:  sess.SourceIdx,
		Position:     pos,
		Duration:     dur,
	})
	a.refreshLibrary()
	a.refreshDetailHistory()
}

func (a *App) persistPlaybackPrefs() {
	vol := clamp01(a.volume.Peek())
	muted := a.muted.Peek()
	_ = a.store.UpdateSettings(func(st *store.Settings) {
		st.Volume = vol
		st.Muted = muted
		if a.danmakuSize != nil {
			st.DanmakuSize = clampDanmakuSize(a.danmakuSize.Peek())
		}
		if a.danmakuArea != nil {
			st.DanmakuArea = clampDanmakuArea(a.danmakuArea.Peek())
		}
	})
}

func (a *App) closePlayer() {
	a.saveProgress()
	a.playGen.Add(1)
	a.clearSeekBusy()
	a.persistPlaybackPrefs()
	if a.pipMode.Peek() {
		a.exitPip()
	}
	if a.fullscreen.Peek() {
		a.setFullscreen(false)
	}
	a.playerOpen.Set(false)
}

func (a *App) toggleFullscreen() {
	a.setFullscreen(!a.fullscreen.Peek())
}

func (a *App) setFullscreen(v bool) {
	if v && a.pipMode.Peek() {
		a.exitPip()
	}
	a.fullscreen.Set(v)
	if a.win != nil {
		a.win.SetFullScreen(v)
	}
	if a.playerOpen.Peek() {
		a.showPlayerChrome()
	}
}

// togglePip switches between the normal window and a small always-on-top
// floating player.
func (a *App) togglePip() {
	if a.pipMode.Peek() {
		a.exitPip()
		return
	}
	a.enterPip()
}

func (a *App) enterPip() {
	if a.win == nil || a.pipMode.Peek() {
		return
	}
	if a.fullscreen.Peek() {
		a.setFullscreen(false)
	}
	b := a.win.Bounds()
	a.pipSaved = pipWindowState{
		valid:       true,
		bounds:      b,
		maximized:   a.win.IsMaximized(),
		alwaysOnTop: a.win.IsAlwaysOnTop(),
	}
	if a.pipSaved.maximized {
		a.win.Unmaximize()
	}
	w, h := 480, 270
	if b.Width < 1020 {
		w, h = 320, 180
	}
	x := b.X + b.Width - w - 24
	y := b.Y + b.Height - h - 24
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	a.win.SetMinimumSize(320, 180)
	a.win.SetAspectRatio(16.0 / 9.0)
	a.win.SetBounds(mygo.Rectangle{X: x, Y: y, Width: w, Height: h})
	a.win.SetAlwaysOnTop(true)
	a.introOpen.Set(false)
	a.pipMode.Set(true)
}

func (a *App) exitPip() {
	if !a.pipMode.Peek() {
		return
	}
	a.pipMode.Set(false)
	if a.win == nil {
		return
	}
	a.win.SetAlwaysOnTop(a.pipSaved.alwaysOnTop)
	a.win.SetAspectRatio(0)
	a.win.SetMinimumSize(1020, 660)
	if a.pipSaved.valid {
		a.win.SetBounds(a.pipSaved.bounds)
		if a.pipSaved.maximized {
			a.win.Maximize()
		}
		a.pipSaved.valid = false
	}
}

// openingKeyFor identifies the opening skip setting of a title. It is shared
// by every episode and source line of the title: the opening is the same
// across episodes, so an intro marked on one episode also skips on the next.
func openingKeyFor(sess *playSession) string {
	if sess == nil || sess.IsLive || len(sess.Sources) == 0 {
		return ""
	}
	if sess.SourceIdx < 0 || sess.SourceIdx >= len(sess.Sources) {
		return ""
	}
	src := sess.Sources[sess.SourceIdx]
	if sess.EpIdx < 0 || sess.EpIdx >= len(src.Episodes) {
		return ""
	}
	return sess.Site.Key + "\x00" + sess.Vod.ID
}

// introEndFor returns the opening skip end saved for sess, falling back to
// entries written by older builds, which keyed the setting per episode.
func (a *App) introEndFor(sess *playSession) float64 {
	key := openingKeyFor(sess)
	if key == "" {
		return 0
	}
	skips := a.store.Settings().OpeningSkips
	if len(skips) == 0 {
		return 0
	}
	if end, ok := skips[key]; ok {
		return end
	}
	prefix := key + "\x00"
	for k, v := range skips {
		if strings.HasPrefix(k, prefix) {
			return v
		}
	}
	return 0
}

// prepareIntro loads the opening skip end for a newly started episode.
func (a *App) prepareIntro(sess *playSession) {
	a.introOpen.Set(false)
	a.introSkipped = false
	end := a.introEndFor(sess)
	if end < 0 || end > 6*3600 {
		end = 0
	}
	a.introEnd.Set(end)
	a.introEligible = end > 0 && sess != nil && sess.Resume < end
}

func (a *App) maybeSkipIntro(p *mpv.Player, st playerStatus) {
	if p == nil || a.introSkipped || !a.introEligible {
		return
	}
	end := a.introEnd.Peek()
	if end <= 0 || st.Duration <= 0 || end >= st.Duration-1 {
		return
	}
	if st.Position < 0.25 || st.Position >= end {
		return
	}
	switch st.State {
	case mpv.StatePlaying, mpv.StateBuffering:
	default:
		return
	}
	a.introSkipped = true
	if err := p.Seek(time.Duration(end * float64(time.Second))); err == nil {
		a.beginSeek(end)
	}
	a.toast(fmt.Sprintf(T("已跳过片头至 %s"), formatClock(end)))
}

func (a *App) setIntroToCurrent() {
	sess := a.playerInfo.Peek()
	key := openingKeyFor(sess)
	if key == "" {
		return
	}
	pos := a.pStatus.Peek().Position
	if pos <= 0 {
		a.toast(T("请先播放到片头结束位置"))
		return
	}
	_ = a.store.UpdateSettings(func(st *store.Settings) {
		if st.OpeningSkips == nil {
			st.OpeningSkips = map[string]float64{}
		}
		st.OpeningSkips[key] = pos
	})
	a.introEnd.Set(pos)
	a.introSkipped = false
	a.introEligible = false
	a.introOpen.Set(false)
	a.toast(fmt.Sprintf(T("已将 %s 设为片头结束"), formatClock(pos)))
}

func (a *App) clearIntro() {
	sess := a.playerInfo.Peek()
	key := openingKeyFor(sess)
	if key == "" {
		return
	}
	prefix := key + "\x00"
	_ = a.store.UpdateSettings(func(st *store.Settings) {
		if st.OpeningSkips == nil {
			return
		}
		delete(st.OpeningSkips, key)
		for k := range st.OpeningSkips {
			if strings.HasPrefix(k, prefix) {
				delete(st.OpeningSkips, k)
			}
		}
	})
	a.introEnd.Set(0)
	a.introSkipped = false
	a.introEligible = false
	a.introOpen.Set(false)
	a.toast(T("已清除片头"))
}

func (a *App) cycleRate() {
	rates := []float64{0.5, 0.75, 1.0, 1.25, 1.5, 2.0, 2.5, 3.0}
	cur := a.rate.Peek()
	next := 1.0
	for i, r := range rates {
		if r == cur {
			next = rates[(i+1)%len(rates)]
			break
		}
	}
	a.rate.Set(next)
}

// --- bridge -----------------------------------------------------------------

func (a *App) refreshBridgeStatus() {
	a.bridgeStatus.Set(a.bridge.Status())
}

func (a *App) pollBridge() {
	c := a.ctx
	if c != nil {
		c.Post(a.refreshBridgeStatus)
	}
	if c == nil {
		return
	}
	c.After(2*time.Second, func() {
		if c == nil {
			return
		}
		a.pollBridge()
	})
}

// --- helpers ----------------------------------------------------------------

func friendlyError(err error) string {
	if err == nil {
		return ""
	}
	var be *moviego.BridgeError
	if errors.As(err, &be) {
		if be.Message != "" {
			return be.Message
		}
		return T("站点服务执行失败")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return T("请求超时，请检查网络后重试")
	}
	msg := err.Error()
	if strings.Contains(msg, "context deadline exceeded") || strings.Contains(msg, "Client.Timeout") {
		return T("请求超时，请检查网络后重试")
	}
	return msg
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func scopeOrDefault(scope string) string {
	if scope == "current" {
		return "current"
	}
	return "all"
}

func kindOfLocation(loc string) string {
	lower := strings.ToLower(strings.TrimSpace(loc))
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return "url"
	}
	return "file"
}

func labelFromLocation(loc string) string {
	loc = strings.TrimSpace(loc)
	if strings.HasPrefix(loc, "file://") {
		if u, err := url.Parse(loc); err == nil {
			loc = u.Path
		}
	}
	if strings.Contains(loc, "://") {
		if u, err := url.Parse(loc); err == nil && u.Host != "" {
			p := strings.Trim(u.Path, "/")
			base := path.Base(p)
			if base != "" && base != "." && base != "/" {
				return base
			}
			return u.Host
		}
	}
	base := filepath.Base(loc)
	if ext := filepath.Ext(base); ext != "" && len(base) > len(ext) {
		base = strings.TrimSuffix(base, ext)
	}
	if base == "" || base == "." {
		return T("自定义配置")
	}
	return base
}

func sourceLabel(src moviego.PlaySource) string {
	if strings.TrimSpace(src.FlagName) != "" {
		return src.FlagName
	}
	return src.Flag
}

// formatClock renders seconds as m:ss or h:mm:ss.
func formatClock(seconds float64) string {
	if seconds < 0 || seconds != seconds {
		seconds = 0
	}
	total := int(seconds)
	h := total / 3600
	m := (total % 3600) / 60
	sec := total % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%d:%02d", m, sec)
}

// formatRelativeTime renders a unix timestamp in a compact friendly form.
func formatRelativeTime(unix int64) string {
	if unix <= 0 {
		return ""
	}
	t := time.Unix(unix, 0)
	now := time.Now()
	diff := now.Sub(t)
	switch {
	case diff < time.Minute:
		return T("刚刚")
	case diff < time.Hour:
		return fmt.Sprintf(T("%d 分钟前"), int(diff.Minutes()))
	case diff < 24*time.Hour && t.Year() == now.Year() && t.YearDay() == now.YearDay():
		return T("今天 ") + t.Format("15:04")
	case diff < 48*time.Hour:
		return T("昨天 ") + t.Format("15:04")
	case t.Year() == now.Year():
		return t.Format("01-02 15:04")
	default:
		return t.Format("2006-01-02")
	}
}
