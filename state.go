package netease

import (
	"context"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/waygu-music-plugin/netease/internal/client"
	"github.com/waygu-music-plugin/sdk/pluginapi"
	"github.com/waygu-music-plugin/sdk/pluginapi/eq"
)

type pageKind int

const (
	pageHome pageKind = iota
	pageDaily
	pageCharts
	pagePlaylist
	pageSearch
	pageFM
	pageArtist
	pageAlbum
	pageUser
	pagePodcast
	pagePodcasts
)

type route struct {
	page pageKind
	// id is the playlist, artist, album, user or podcast the page shows.
	id int64
	// query and kind are what a search page searched for.
	query string
	kind  netease.SearchType
}

// app is the state both windows show. Everything in it is read and changed
// on the main thread: by the views, and by goroutines through post.
type app struct {
	nowPlayingViewOpen *ui.Signal[bool]
	npPaneView         *ui.Signal[int]
	stagePreferences   *ui.Signal[pluginapi.Presentation]
	volumeView         *ui.Signal[float64]
	volumePopup        *ui.Signal[bool]
	edgeRevision       *ui.Signal[uint64]
	navigationRevision *ui.Signal[uint64]
	pageRevision       *ui.Signal[uint64]
	accountRevision    *ui.Signal[uint64]
	loginRevision      *ui.Signal[uint64]
	loginViewOpen      *ui.Signal[bool]
	accountMenuOpen    *ui.Signal[bool]
	nameViewOpen       *ui.Signal[bool]
	deleteViewOpen     *ui.Signal[bool]
	nameBusy           *ui.Signal[bool]
	suggestionRevision *ui.Signal[uint64]
	radioRevision      *ui.Signal[uint64]
	captionRevision    *ui.Signal[uint64]
	platformRevision   *ui.Signal[uint64]
	likeRevision       *ui.Signal[uint64]
	toastView          *ui.Signal[string]

	fullscreen      playbackFullscreen
	notch           *notch
	host            pluginapi.Services
	pl              *playback
	pal             palette
	preferences     *platformPreferences
	savePreferences func()
	scope           context.Context
	cancelScope     context.CancelFunc

	desktopLyricsTrackID                          int64
	desktopLyricsShownAt, desktopLyricsPreviousAt int
	desktopLyricsScrollGeneration                 int
	desktopLyrics                                 pluginapi.DesktopLyricsState
	trayLockItem                                  *mygo.MenuItem

	route   route
	history []route
	forward []route // the pages gone back from, the last first to go to

	profile            *netease.Profile
	mine, saved        []netease.Playlist // the listener's playlists: made, and saved
	savingPl           map[int64]bool     // the playlists whose saving or its end is on its way
	recPlaylists       []netease.Playlist // the day's playlists picked for the listener
	login              loginState
	accountOpen        bool           // the dropdown of the account row shows
	naming             nameDialog     // the name of a playlist asked for
	deleting           deleteDialog   // whether to delete a playlist, asked
	liked              map[int64]bool // the songs the listener likes
	toast              string         // a message to show once
	picked             pickedUp       // the song a login picked up, waiting to play
	shownPlaybackError string

	// The episodes the listener likes, and doesn't, as far as NetEase has
	// answered, and those asked about: see ui_like.go.
	likedPrograms, askedPrograms map[int64]bool

	daily       []netease.Track
	dailySpin   spinState // the record on the daily card
	dailyBars   barState  // the bars on its play button
	featured    []netease.Playlist
	charts      []netease.Playlist
	homeErr     string
	homeLoading bool
	homeAt      time.Time // when what the home page shows was asked for

	playlists  map[int64]*netease.Playlist
	loadingPl  map[int64]bool
	plErr      map[int64]string
	artists    map[int64]*artistData
	artistTab  int // what an artist's page lists: artistHot, artistLatest, artistAlbums or artistEvents
	albums     map[int64]*albumData
	users      map[int64]*userData
	podcasts   map[int64]*podcastData
	podcastTab *podcastTab // the podcasts tab's lists
	trackList  *ui.ScrollState
	// Where the page and the sidebar are scrolled, kept while Now Playing
	// covers them, unbuilt.
	pageScroll *ui.ScrollState
	navScroll  *ui.ScrollState
	scrolled   route // the page trackList and pageScroll are of

	mineCollapsed, savedCollapsed bool

	query       string
	searchBox   ui.Element
	searches    map[route]*searchData // the results of each search, by its page
	searched    route                 // the search last shown, which the sidebar goes back to
	suggestions suggestState          // what the search field's query may be after

	nowPlaying  bool
	npOpen      bool      // Now Playing as it last showed: open or not
	npChangedAt time.Time // when it last opened or closed
	npPane      int       // paneLyrics, paneQueue, paneStage, paneComments, paneProgram or paneCaptions
	npPaneTop   float32   // how far the cover beside the pane starts below its top
	lyricScroll *ui.ScrollState

	lyricAt    int
	lyricTrack int64
	queueList  *ui.ScrollState
	queueAt    int // the row of the queue pane last scrolled to, -1 while it is hidden
	comments   commentState
	tabCount   rollState // the count on the comments' tab, as it rolls

	fmMode        int    // the FM mode chosen, in fmModes
	radioStarting string // the radio asked for its first songs, or ""

	scrub      float64
	scrubbing  bool
	volume     float64
	volumeOpen bool // the volume popover of the player bar shows
	mutedFrom  float64

	rowBars barState
	// underTop and underBottom say whether the page has content under its
	// bars, which show their scroll edges then.
	underTop, underBottom bool
	barScrub              scrubState
	npScrub               scrubState
	backdropCache         backdropCache // the backdrop of Now Playing, as last painted
	npCoverState          coverState    // the cover of Now Playing, as it is tilted and flicked
	wallState             wallState     // the wall of the queue's covers, as it is dragged
	quiet                 quietState    // the quiet parts of the song playing, for its hot comments
	captions              captionState  // the episode playing's captions, and the model that writes them
	castOpen              *ui.Signal[bool]
	eqOpen                *ui.Signal[bool]
	eqUI                  eqUIState
	settings              settings
}

type settings struct {
	pluginapi.DesktopPreferences
	LyricsStage, StageSparks         bool
	StageStyle                       string
	EQ                               eq.Settings
	Quality                          string
	Normalize, HotComments, Captions bool
}

type playback struct {
	pluginapi.PlaybackControls
	pluginapi.PlaybackContinuity
	port   pluginapi.PlayerPort
	volume func(float64)
}

func (p *playback) PlayQueue(tracks []pluginapi.Track, start int) { p.port.PlayQueue(tracks, start) }
func (p *playback) PlayRadio(name string, tracks []pluginapi.Track, feed pluginapi.QueueFeed) {
	p.port.PlayRadio(name, tracks, feed)
}
func (p *playback) SetVolume(v float64) { p.volume(v) }

func (a *app) showMain()     { a.host.ShowMain() }
func (a *app) openSettings() { a.host.OpenSettings() }
func (a *app) redraw() {
	if a.toast != "" {
		a.toastSignal().Set(a.toast)
		a.toast = ""
	}
}

// scopedPost captures the activation owning a background result before
// the request starts. A previous activation can finish after a switch back.
func (a *app) scopedPost() func(func()) {
	ctx := a.scope
	return func(fn func()) {
		if ctx.Err() != nil {
			return
		}
		a.host.Post(func() {
			if ctx.Err() == nil {
				fn()
				a.redraw()
			}
		})
	}
}

func (a *app) restoreSession() {
	s, ok := a.pl.LoadSession()
	if !ok || !s.ValidQueue() {
		return
	}
	a.pl.Restore(s)
	// An external window still has its old snapshot until the host applies Restore.
	if s.Radio != "" {
		a.pl.AttachRadio(s.Radio, a.radioFeed(s.Radio))
	}
}

func (a *app) refreshSharedSettings() {
	a.settings.DesktopPreferences = a.host.DesktopSettings().Preferences
	view := a.host.Presentation()
	a.settings.LyricsStage, a.settings.StageStyle, a.settings.StageSparks = view.LyricsStage, view.StageStyle, view.StageSparks
	a.settings.EQ = a.host.EqualizerSettings()
	a.volume = a.host.Volume()
	if a.volumeView != nil {
		a.volumeView.Set(a.volume)
	}
	if a.stagePreferences != nil {
		a.stagePreferences.Set(a.presentation())
	}
}

func (a *app) saveLyricsPresentation() {
	s := a.settings
	a.presentationState().Set(a.presentation())
	a.host.SetLyricsPresentation(s.LyricsStage, s.StageStyle, s.StageSparks)
}

func (a *app) savePlatformPreferences() {
	s := &a.settings
	*a.preferences = platformPreferences{Quality: s.Quality, Normalize: s.Normalize, HotComments: s.HotComments, Captions: s.Captions}
	a.savePreferences()
	publish(&a.platformRevision)
}

func (a *app) syncMPVSettings() {
	a.host.ApplyEqualizer(a.settings.EQ)
	a.closeUnavailableEqualizer()
}
func (a *app) eqAvailable() bool { return a.host.EqualizerAvailable() }

type artwork = pluginapi.DecodedArtwork

func (a *app) closeUnavailableEqualizer() {
	if !a.eqAvailable() {
		a.resetEqualizerView()
	}
}

func (a *app) presentation() pluginapi.Presentation {
	s := a.settings
	return pluginapi.Presentation{Smoke: s.Smoke, Fog: s.Fog, LyricsStage: s.LyricsStage, StageStyle: s.StageStyle, StageSparks: s.StageSparks}
}

func (a *app) nowPlayingSignal() *ui.Signal[bool] {
	if a.nowPlayingViewOpen == nil {
		a.nowPlayingViewOpen = ui.NewSignal(a.nowPlaying)
	}
	return a.nowPlayingViewOpen
}
func (a *app) setNowPlaying(open bool) {
	a.nowPlaying = open
	a.nowPlayingSignal().Set(open)
}
func (a *app) edgeSignal() *ui.Signal[uint64] {
	if a.edgeRevision == nil {
		a.edgeRevision = ui.NewSignal(uint64(0))
	}
	return a.edgeRevision
}

func (a *app) setEdges(top, bottom bool) {
	if a.underTop == top && a.underBottom == bottom {
		return
	}
	a.underTop, a.underBottom = top, bottom
	revision := a.edgeSignal()
	revision.Set(revision.Peek() + 1)
}

func revisionSignal(signal **ui.Signal[uint64]) *ui.Signal[uint64] {
	if *signal == nil {
		*signal = ui.NewSignal(uint64(0))
	}
	return *signal
}

func publish(signal **ui.Signal[uint64]) {
	rev := revisionSignal(signal)
	rev.Set(rev.Peek() + 1)
}

func (a *app) toastSignal() *ui.Signal[string] {
	if a.toastView == nil {
		a.toastView = ui.NewSignal("")
	}
	return a.toastView
}

func (a *app) postResult(ctx context.Context, fn func()) {
	if ctx.Err() != nil {
		return
	}
	a.host.Post(func() {
		if ctx.Err() == nil {
			fn()
			a.redraw()
		}
	})
}
