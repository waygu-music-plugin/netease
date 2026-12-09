package netease

import (
	"github.com/waygu-music-plugin/sdk/desktop"
	"runtime"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/waygu-music-plugin/netease/internal/client"
)

const sidebarWidth = 232

func (a *app) mainWindow() {
	c := ui.Current()
	accentTheme := func(base *ui.Theme) *ui.Theme {
		t := *base
		p := paletteFor(base)
		t.Accent, t.AccentText, t.Selection = p.accent, p.onAccent, p.accent.Alpha(.3)
		return &t
	}
	c.SetThemes(accentTheme(ui.LightTheme()), accentTheme(ui.DarkTheme()))
	c.Root().Style(s.Background(func() s.Color {
		if c.Vibrancy().Get() {
			return s.Transparent
		}
		return paletteFor(c.Theme()).bg
	}))
	a.ensureScroll()
	a.shortcuts()
	space := func() {
		if !a.searchBox.Focused() {
			a.pl.TogglePlay()
		}
	}
	ui.Shortcut(0, ui.KeySpace, space)
	shown, library := a.playingScene(a.pl)
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).OnShortcut(0, ui.KeySpace, space).Children(func() {
		ui.Show(library, func() {
			ui.DynamicOn(c.Theme, func(theme *ui.Theme) {
				p := paletteFor(theme)
				a.pal = p
				ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
					ui.Column().Style(s.Width(sidebarWidth), s.Background(func() s.Color {
						if c.Vibrancy().Get() {
							return s.Transparent
						}
						return p.sidebar
					})).Children(a.sidebar)
					ui.Box().Key("main").Style(s.Grow(1), s.Background(p.bg), s.BorderColor(p.hairline), s.BorderWidth(0, 0, 0, 1)).Children(func() {
						nav, page := revisionSignal(&a.navigationRevision), revisionSignal(&a.pageRevision)
						ui.DynamicOn(nav.Get, func(uint64) {
							a.ensureScroll()
							ui.Dynamic(func() { page.Get(); a.content() })
						})
						a.pageTop()
						a.playerBar()
					})
				})
			})
		})
		a.nowPlayingLayer(shown)
	})
	a.loginDialog()
	a.playlistNameDialog()
	a.deletePlaylistDialog()
	desktop.ShowHostToasts(a.host)
	ui.Watch(a.toastSignal().Get, func(message, _ string) {
		if message != "" {
			c.Toast(message)
			a.toastSignal().Set("")
		}
	})
	ui.Watch(a.pl.Err, func(message, _ string) {
		if message != "" {
			c.Toast(message)
		}
	})
}

func (a *app) ensureScroll() {
	if a.navScroll == nil {
		a.navScroll = ui.NewScrollState()
	}
	if a.trackList == nil || a.pageScroll == nil || a.scrolled != a.route {
		a.trackList, a.pageScroll, a.scrolled = ui.NewScrollState(), ui.NewScrollState(), a.route
	}
}

func (a *app) shortcuts() {
	c := ui.Current()
	ui.Shortcut(0, ui.KeyBack, a.back)
	ui.Shortcut(0, ui.KeyForward, a.goForward)
	ui.Shortcut(ui.Cmd, ui.KeyBracketLeft, a.back)
	ui.Shortcut(ui.Cmd, ui.KeyBracketRight, a.goForward)
	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		a.setNowPlaying(false)
		c.After(0, func() { a.searchBox.Focus() })
	})
	ui.Show(a.nowPlayingSignal(), func() {
		ui.Shortcut(0, ui.KeyEscape, func() {
			if !a.fullscreen.escape() {
				a.setNowPlaying(false)
			}
		})
		ui.DynamicOn(a.pl.Current, func(tr *netease.Track) {
			if tr == nil {
				return
			}
			for i, t := range a.npTabs() {
				ui.Shortcut(ui.Cmd, ui.Key1+ui.Key(i), func() { a.choosePane(t.pane) })
			}
		})
	})
}

// go opens a page, remembering the one before for the back button, and
// closes Now Playing over it, though it is the page open.
func (a *app) open(r route) {
	a.setNowPlaying(false)
	if r == a.route {
		return
	}
	a.history, a.forward = append(a.history, a.route), nil
	a.show(r)
}

// show shows the page of r.
func (a *app) show(r route) {
	a.route = r
	if r.page == pageSearch {
		a.query, a.searched = r.query, r
	}
	a.load(r)
	publish(&a.navigationRevision)
}

// load loads what the page of r shows, unless it has.
func (a *app) load(r route) {
	switch r.page {
	case pageHome:
		a.freshenHome()
	case pagePlaylist:
		a.loadPlaylist(r.id, false)
	case pageSearch:
		a.loadSearch(r, false)
	case pageArtist:
		a.loadArtist(r.id)
	case pageAlbum:
		a.loadAlbum(r.id)
	case pageUser:
		a.loadUser(r.id)
	case pagePodcast:
		a.loadPodcast(r.id)
	case pagePodcasts:
		a.loadPodcastTab()
	}
}

// back goes to the page before, as the back button of a mouse does, or
// closes Now Playing, which covers the pages.
func (a *app) back() {
	if a.nowPlaying {
		a.setNowPlaying(false)
		return
	}
	if len(a.history) == 0 {
		return
	}
	a.forward = append(a.forward, a.route)
	r := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.show(r)
}

// goForward goes to the page back left, as the forward button of a mouse
// does.
func (a *app) goForward() {
	if len(a.forward) == 0 {
		return
	}
	a.history = append(a.history, a.route)
	r := a.forward[len(a.forward)-1]
	a.forward = a.forward[:len(a.forward)-1]
	a.setNowPlaying(false)
	a.show(r)
}

func (a *app) sidebar() {
	// Under the window buttons where they sit over the sidebar, as the
	// traffic lights do; elsewhere, as close to the top as to the sides.
	c := ui.Current()
	top := float32(14)
	if c.TitleBar().Get().Left > 0 {
		top = topBar() + 4
	}
	// Where nothing in it takes the press, the sidebar moves the window, as
	// the title bar it reaches up into would.
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(top, 14, 14, 14), s.Gap(4)).DragWindow().Children(func() {
		a.searchField()

		ui.ScrollView().Key("nav").TrackScroll(a.navScroll).Style(s.Grow(1), s.Margin(0, -6), s.Padding(0, 6), s.Gap(4)).Children(func() {
			a.navItem(iconHome, "为你推荐", route{page: pageHome})
			a.navItem(iconDaily, "每日推荐", route{page: pageDaily})
			a.navItem(iconRadio, "私人 FM", route{page: pageFM})
			a.navItem(iconCharts, "排行榜", route{page: pageCharts})
			a.navItem(iconPodcast, "播客", route{page: pagePodcasts})
			ui.Dynamic(func() {
				revisionSignal(&a.navigationRevision).Get()
				if a.searched.query != "" {
					a.navItem(iconSearch, "搜索结果", a.searched)
				}
			})
			ui.Dynamic(func() {
				revisionSignal(&a.accountRevision).Get()
				a.myPlaylists("我的歌单", a.mine, true, &a.mineCollapsed)
				a.myPlaylists("收藏的歌单", a.saved, false, &a.savedCollapsed)
			})
		})
		ui.Dynamic(func() { revisionSignal(&a.accountRevision).Get(); a.accountRow() })
	})
}

func (a *app) navItem(icon *ui.SVG, label string, r route) {
	p := a.pal
	selected := func() bool {
		revisionSignal(&a.navigationRevision).Get()
		return a.route.page == r.page && !a.nowPlayingSignal().Get()
	}
	b := ui.ButtonBase().Key(label).Style(s.Height(34), s.Padding(0, 10), s.Gap(10), s.Radius(8), s.Align(s.Center), s.Justify(s.Start)).FocusRing(false).Label(label)
	hover := ui.NewSignal(false)
	b.OnHover(hover.Set)
	bg := ui.AnimateColorTo(func() s.Color {
		if selected() {
			return p.press
		}
		if hover.Get() {
			return p.hover
		}
		return s.Transparent
	}, ui.Animation{Duration: 120 * time.Millisecond})
	b.Style(s.Background(bg.Get)).OnClick(func() { a.open(r) }).Children(func() {
		ui.Icon(icon).Style(s.Width(17), s.Height(17), s.TextColor(func() s.Color {
			if selected() {
				return p.accent
			}
			return p.text
		}))
		ui.Text(label).Style(s.FontSize(13.5), s.FontWeight(500), s.TextColor(p.text))
	})
}

// playerBarHeight is the height of the player along the foot of the pages.
const playerBarHeight = 84

// pageGap is the room between the bar over a page and its content.
const pageGap = 12

// insets returns the room the bars over a page take at its top and its
// bottom: pages pad their content by it, and scroll under the bars.
func (a *app) insets() (top, bottom float32) {
	top = topBar()
	if runtime.GOOS == "darwin" {
		// The edge reaches a little below the traffic lights' strip.
		top += topEdgePad
	}
	return top, playerBarHeight
}

// topEdgePad is the room the edge over a page leaves below the strip, on
// macOS.
const topEdgePad = 6

// buttonsHeight is the height of the window buttons off macOS, which fill
// the edge over a page.
const buttonsHeight = topBarHeight + topEdgePad

// topBar returns the height of the strip along the top of the window, as
// tall as the window buttons and the room above and below them, which
// what sits in it centers on.
func topBar() float32 {
	c := ui.Current()
	if runtime.GOOS != "darwin" {
		// The whole edge, which the buttons fill: what sits in the strip
		// centers on their glyphs.
		return buttonsHeight
	}
	return max(c.TitleBar().Get().Height, topBarHeight)
}

// topBarHeight is the least height of the strip along the top.
const topBarHeight = 40

// startMark marks where a page's content starts, first in what scrolls:
// once it has moved up, content is under the bar at the top.
func (a *app) startMark() {}

func (a *app) endMark() {}

// edgeShown returns how much of a scroll edge shows over el: fully while
// content is under its bar, and none at rest, as AppKit shows its edges.
func edgeShown(under func() bool) *ui.Animated {
	return ui.AnimateTo(func() float32 {
		if under() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 180 * time.Millisecond})
}

func (a *app) pageTop() {
	top, _ := a.insets()

	edge := ui.Box().Key("top-edge").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(top)).DragWindow().
		Material(glass.ScrollEdge{Hard: true, Background: a.pal.bg})

	edge.Style(s.Opacity(edgeShown(func() bool { a.edgeSignal().Get(); return a.underTop }).Get))

	ui.Dynamic(func() {
		revisionSignal(&a.navigationRevision).Get()
		if len(a.history) == 0 && len(a.forward) == 0 {
			return
		}

		ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Left(20), s.Height(topBar()), s.Align(s.Center)).Children(func() {

			back := iconButton(iconBack, 18, a.pal.muted, "返回").Disabled(len(a.history) == 0)
			if len(a.history) == 0 {

				back.Style(ui.LiveOpacity(0.35))
			}
			back.OnClick(func() {
				a.back()
			})

			if len(a.forward) > 0 {
				iconButton(iconForward, 18, a.pal.muted, "前进").OnClick(func() {
					a.goForward()
				})
			}
		})
	})
}

func (a *app) content() {
	a.ensureScroll()
	switch a.route.page {
	case pageHome:
		a.homePage()
	case pageDaily:
		a.dailyPage()
	case pageCharts:
		a.chartsPage()
	case pagePlaylist:
		a.playlistPage()
	case pageSearch:
		a.searchPage()
	case pageFM:
		a.fmPage()
	case pageArtist:
		a.artistPage()
	case pageAlbum:
		a.albumPage()
	case pageUser:
		a.userPage()
	case pagePodcast:
		a.podcastPage()
	case pagePodcasts:
		a.podcastsPage()
	}
}

// centered shows a message, with a retry button if retry is set: what a
// page shows in place of what failed to load.
func (a *app) centered(err string, retry func()) {
	top, bottom := a.insets()

	ui.Column().Style(s.Grow(1), s.Padding(top, 0, bottom, 0), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {

		ui.Text(err).Style(s.TextColor(a.pal.muted), s.FontSize(13))

		if retry != nil {
			ui.Button("重试").OnClick(func() {
				retry()
			})
		}
	})
}

// Loading what the pages show.

func (a *app) loadHome() {
	ctx := a.scope
	a.homeLoading, a.homeErr = true, ""
	signedIn := a.profile != nil
	at := time.Now()
	post := a.scopedPost()
	go func() {
		featured, err1 := netease.FeaturedPlaylists(ctx, 30)
		charts, err2 := netease.Charts(ctx)
		daily, _ := netease.DailySongs(ctx)
		var rec []netease.Playlist
		if signedIn {
			rec, _ = netease.RecommendedPlaylists(ctx)
		}
		post(func() {
			defer publish(&a.pageRevision)
			a.homeLoading = false
			if err1 != nil && err2 != nil {
				// Loading the new day's again, what shows stays, to try
				// once more.
				if len(a.featured) == 0 && len(a.charts) == 0 {
					a.homeErr = "无法连接网易云音乐，请检查网络"
				}
				return
			}
			a.featured, a.charts, a.daily, a.recPlaylists = featured, charts, daily, rec
			a.homeAt = at
		})
	}()
}

// freshenHome loads the home page again once NetEase has picked the day's
// songs anew since it last did: the app may stay open overnight.
func (a *app) freshenHome() {
	if !a.homeLoading && !a.homeAt.IsZero() && dailyRenewed(a.homeAt, time.Now()) {
		a.loadHome()
	}
}

// beijing is NetEase's time, without daylight saving.
var beijing = time.FixedZone("CST", 8*60*60)

// dailyRenewed reports whether NetEase has picked new daily songs between
// loaded and now. It does at 6:00, Beijing time.
func dailyRenewed(loaded, now time.Time) bool {
	b := now.In(beijing)
	six := time.Date(b.Year(), b.Month(), b.Day(), 6, 0, 0, 0, beijing)
	if b.Before(six) {
		six = six.AddDate(0, 0, -1)
	}
	return loaded.Before(six)
}

func (a *app) loadPlaylist(id int64, thenPlay bool) {
	ctx := a.scope
	if pl := a.playlists[id]; pl != nil {
		if thenPlay {
			a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
		}
		return
	}
	if a.loadingPl[id] {
		return
	}
	a.loadingPl[id] = true
	delete(a.plErr, id)
	post := a.scopedPost()
	go func() {
		pl, err := netease.PlaylistDetail(ctx, id)
		post(func() {
			if a.route == (route{page: pagePlaylist, id: id}) {
				defer publish(&a.pageRevision)
			}
			delete(a.loadingPl, id)
			if err != nil {
				a.plErr[id] = "歌单加载失败"
				return
			}
			a.playlists[id] = pl
			if thenPlay {
				a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
			}
		})
	}()
}

func firstPlayable(tracks []netease.Track) int {
	for i := range tracks {
		if tracks[i].Playable() {
			return i
		}
	}
	return 0
}
