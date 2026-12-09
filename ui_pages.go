package netease

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/waygu-music-plugin/netease/internal/client"
	"github.com/waygu-music-plugin/sdk/pluginapi"
)

const pagePad = 40

// columns returns how many cards of at least min DIPs fit across the page.
func (a *app) columns(min float32) int {
	c := ui.Current()

	w := c.Size().Get().Width
	inner := w - sidebarWidth - 2*pagePad
	return max(2, int((inner+20)/(min+20)))
}

func (a *app) heading(title, sub string) {
	ui.Column().Style(style.Gap(4), style.Margin(0, 0, 18, 0)).Children(func() {
		if sub != "" {

			ui.Text(sub).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(a.pal.muted), style.LetterSpacing(0.4))
		}
		ui.Text(title).Style(style.FontSize(30), style.FontWeight(700), style.LetterSpacing(-0.6))
	})
}

func (a *app) section(title string) ui.Element {
	return ui.Text(title).Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3), style.Margin(34, 0, 14, 0))
}

func (a *app) homePage() {
	c := ui.Current()
	loading := len(a.featured) == 0 && len(a.charts) == 0
	if loading && !a.homeLoading {
		a.centered(a.homeErr, a.loadHome)
		return
	}
	now := c.Now()
	top, bottom := a.insets()

	a.followScrollEdges(a.pageScroll)
	ui.ScrollView().Key("home").TrackScroll(a.pageScroll).Style(style.Grow(1), style.Padding(top+pageGap, pagePad, bottom+48, pagePad)).ScrollbarInsets(style.Pad(top, 0, bottom, 0)).Children(func() {
		a.startMark()
		defer a.endMark()
		hello := greeting(now)
		if a.profile != nil {
			hello += "，" + a.profile.Nickname
		}
		a.heading(hello, fmt.Sprintf("%d月%d日 %s", now.Month(), now.Day(), weekday(now)))
		if loading {
			a.homeSkeleton(a.pageShimmer())
			return
		}
		a.dailyCard(now)

		if len(a.recPlaylists) > 0 {
			a.section("今日为你推荐")

			ui.Box().Style(style.Columns(func() style.TrackList { return style.Repeat(a.columns(168), style.Fr(1)) }), style.GapX(20), style.GapY(28)).Children(func() {
				ui.DynamicOn(func() int { return min(len(a.recPlaylists), a.columns(168)*2) }, func(count int) {
					for i := range count {
						a.playlistCard(&a.recPlaylists[i])
					}
				})
			})
		}

		a.section("官方榜单")
		official := a.charts[:min(4, len(a.charts))]
		ui.Box().Style(style.Columns(func() style.TrackList {
			return style.Repeat(min(4, a.columns(260)), style.Fr(1))
		}), style.Gap(20)).Children(func() {
			for i := range official {

				a.chartCard(&official[i])
			}
		})

		a.section("推荐歌单")

		ui.Box().Style(style.Columns(func() style.TrackList { return style.Repeat(a.columns(168), style.Fr(1)) }), style.GapX(20), style.GapY(28)).Children(func() {
			for i := range a.featured {

				a.playlistCard(&a.featured[i])
			}
		})
	})
}

func weekday(t time.Time) string {
	return [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}[t.Weekday()]
}

func (a *app) chartsPage() {
	loading := len(a.charts) == 0
	if loading && !a.homeLoading {
		a.centered(a.homeErr, a.loadHome)
		return
	}
	top, bottom := a.insets()

	a.followScrollEdges(a.pageScroll)
	ui.ScrollView().Key("charts").TrackScroll(a.pageScroll).Style(style.Grow(1), style.Padding(top+pageGap, pagePad, bottom+48, pagePad)).ScrollbarInsets(style.Pad(top, 0, bottom, 0)).Children(func() {
		a.startMark()
		defer a.endMark()
		a.heading("排行榜", "每日更新")
		if loading {
			s := a.pageShimmer()
			a.chartCardsSkeleton(s)
			a.section("全部榜单")
			a.playlistCardsSkeleton(s, a.columns(150)*2, 150, true)
			return
		}
		official := a.charts[:min(4, len(a.charts))]
		ui.Box().Style(style.Columns(func() style.TrackList {
			return style.Repeat(min(4, a.columns(260)), style.Fr(1))
		}), style.Gap(20)).Children(func() {
			for i := range official {

				a.chartCard(&official[i])
			}
		})

		if len(a.charts) > 4 {
			a.section("全部榜单")
			rest := a.charts[4:]

			ui.Box().Style(style.Columns(func() style.TrackList { return style.Repeat(a.columns(150), style.Fr(1)) }), style.GapX(20), style.GapY(28)).Children(func() {
				for i := range rest {

					a.playlistCard(&rest[i])
				}
			})
		}
	})
}

// playlistCard is a square cover with the playlist's name below: it lifts
// under the pointer, where a play button shows on it.
func (a *app) playlistCard(pl *netease.Playlist) {
	a.coverCard(pl.Name, pl.Cover(), pl.PlayCount, pl.UpdateFreq, func() { a.loadPlaylist(pl.ID, true) }, func() {
		a.open(route{page: pagePlaylist, id: pl.ID})
	})
}

// coverCard is a playlist's card, or a podcast's: its cover, with how many
// times it was played on it, over its name and a line under that. The
// button on the cover calls play; it reports whether the rest was clicked.
func (a *app) coverCard(name, cover string, playCount float64, sub string, play, open func()) {
	p := a.pal
	// From the top: a grid stretches the cards of a row as tall as the
	// tallest, whose name or line under it takes two lines.
	card := ui.ButtonBase().Style(style.Direction(style.Vertical), style.Gap(10), style.Align(style.Stretch), style.Justify(style.Start)).FocusRing(false).Label(name)

	hovered := hoverState(card)
	card.Children(func() {
		art := ui.Box().Style(style.AspectRatio(1), style.Radius(10))
		cardLift(art, hovered.Get, p.cardShade)
		art.Children(func() {
			a.coverFill(cover, 400, 10)
			if playCount > 0 {
				ui.Row().Style(style.Position(style.Absolute), style.Top(8), style.Right(8), style.Padding(2, 7), style.Radius(999), style.Gap(3), style.Align(style.Center), style.Background(style.RGBA(0, 0, 0, 0.35)), style.TextColor(style.RGB(255, 255, 255))).Children(func() {
					ui.Icon(iconHeadset).Style(style.Width(10), style.Height(10))
					ui.Text(plays(playCount)).Style(style.FontSize(10.5), style.FontWeight(600))
				})
			}
			a.coverPlayButton(hovered.Get, play)
		})
		ui.Text(name).Style(style.FontSize(13), style.FontWeight(500), style.MaxLines(2), style.LineHeight(1.35))
		if sub != "" {

			ui.Text(sub).Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true), style.Margin(-6, 0, 0, 0))
		}
	})

	card.OnClick(open)
}

// coverFill fills its parent with a cover, its corners rounded by radius.
// The cover rounds itself rather than its parent clipping it: a clip moved
// by a transform, as a card lifting under the pointer, is drawn on the CPU.
func (a *app) coverFill(url string, px int, radius float32) {
	box := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(radius), style.Background(a.pal.hover))
	box.Children(func() { artImage(pluginapi.ArtworkView(a.host, url, px, box), radius) })
}

// coverPlayButton plays a playlist or a podcast from its card, without
// opening it.
func (a *app) coverPlayButton(shown func() bool, play func()) {

	b := ui.ButtonBase().Key("play").Style(style.Position(style.Absolute), style.Bottom(10), style.Right(10), style.Width(38), style.Height(38), style.Radius(999), style.Align(style.Center), style.Justify(style.Center), style.Background(a.pal.accent), style.TextColor(style.RGB(255, 255, 255)), style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: style.RGBA(0, 0, 0, 0.3)})).Label("播放").FocusRing(false)

	hover := hoverState(b)
	scale := ui.AnimateTo(func() float32 {
		if hover.Get() {
			return 1.08
		}
		if shown() {
			return 1
		}
		return .8
	}, ui.Snappy)
	y := ui.AnimateTo(func() float32 {
		if shown() || hover.Get() {
			return 0
		}
		return 6
	}, ui.Snappy)
	opacity := ui.AnimateTo(func() float32 {
		if shown() || hover.Get() {
			return 1
		}
		return 0
	}, ui.Snappy)
	b.Style(ui.LivePose(ui.AnimatedPose{Y: y, Scale: scale}), ui.LiveOpacity(opacity))
	b.Children(func() { ui.Icon(iconPlay).Style(style.Width(15), style.Height(15), style.Margin(0, 0, 0, 2)) })
	b.OnClick(func() {
		play()
	})
}

// chartCard shows a chart with its top three songs beside its cover.
func (a *app) chartCard(pl *netease.Playlist) {
	p := a.pal
	card := ui.ButtonBase().Style(style.Gap(14), style.Padding(12), style.Radius(14), style.Align(style.Center)).FocusRing(false).Label(pl.Name)

	card.Style(style.Background(p.hover), style.Hover(style.Background(p.press)),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 140 * time.Millisecond}, Colors: true}))
	card.Children(func() {

		ui.Box().Style(style.Width(84), style.Height(84), style.Radius(9), style.Shadow(style.BoxShadow{X: 0, Y: 3, Blur: 10, Spread: -2, Color: p.cardShade})).Children(func() {
			a.coverFill(pl.Cover(), 200, 9)
		})
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(5)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Baseline)).Children(func() {
				ui.Text(pl.Name).Style(style.FontSize(14), style.FontWeight(700), style.SingleLine(true))

				ui.Text(pl.UpdateFreq).Style(style.FontSize(11), style.TextColor(p.faint), style.SingleLine(true))
			})

			for i, line := range pl.Preview {
				ui.Row().Style(style.Gap(7)).Children(func() {

					ui.Textf("%d", i+1).Style(style.FontSize(12), style.FontWeight(700), style.Width(10), style.FontFeatures("tnum"), style.TextColor(p.muted))
					ui.RichText(func() {
						ui.Text(line.First).Style(style.FontWeight(500))
						ui.Text("  " + line.Second).Style(style.TextColor(p.muted))
					}).Style(style.FontSize(12), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				})
			}
		})
	})
	card.OnClick(func() {
		a.open(route{page: pagePlaylist, id: pl.ID})
	})
}

func (a *app) playlistPage() {
	id := a.route.id
	pl := a.playlists[id]
	if pl == nil {
		if !a.loadingPl[id] {
			a.centered(a.plErr[id], func() { a.loadPlaylist(id, false) })
			return
		}
		s := a.pageShimmer()
		a.trackSkeleton(s, true, func() { a.playlistHeaderSkeleton(s) })
		return
	}
	a.trackRows(pl.Tracks, true, func() { a.playlistHeader(pl) })
}

func (a *app) playlistHeader(pl *netease.Playlist) {
	p := a.pal
	ui.Row().Style(style.Gap(28), style.Align(style.End), style.Padding(0, 0, 26, 0)).Children(func() {

		ui.Box().Style(style.Width(212), style.Height(212), style.Radius(14), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: p.cardShade})).Children(func() {
			a.coverFill(pl.Cover(), 600, 14)
		})
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
			kind := "歌单"
			if pl.UpdateFreq != "" {
				kind = "榜单 · " + pl.UpdateFreq
			}

			ui.Text(kind).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.accent))
			ui.Text(pl.Name).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
			var meta []string
			if pl.Creator.Nickname != "" {
				meta = append(meta, pl.Creator.Nickname)
			}
			meta = append(meta, fmt.Sprintf("%d 首", len(pl.Tracks)))
			if pl.PlayCount > 0 {
				meta = append(meta, plays(pl.PlayCount)+" 次播放")
			}

			ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(13), style.TextColor(p.muted))

			if d := strings.TrimSpace(pl.Description); d != "" {

				ui.Text(strings.ReplaceAll(d, "\n", " ")).Style(style.FontSize(12.5), style.TextColor(p.muted), style.MaxLines(2), style.LineHeight(1.45), style.Margin(2, 0, 0, 0))
			}
			ui.Row().Style(style.Gap(10), style.Margin(10, 0, 0, 0)).Children(func() {

				pillButton(iconPlay, "播放", p.accent, p.onAccent).OnClick(func() {
					if a.pl.Shuffle() {
						a.pl.ToggleShuffle()
					}
					a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
				})

				pillButton(iconShuffle, "随机播放", p.hover.Over(p.bg), p.text).OnClick(func() {
					if !a.pl.Shuffle() {
						a.pl.ToggleShuffle()
					}
					a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
				})
				if a.savable(pl) {
					icon, label := iconPlus, "收藏"
					if a.isSaved(pl) {
						icon, label = iconCheck, "已收藏"
					}

					pillButton(icon, label, p.hover.Over(p.bg), p.text).OnClick(func() {
						a.toggleSaved(*pl)
					})
				}
				if mine := a.editable(pl.ID); mine != nil {

					more := iconButton(iconMore, 18, p.muted, "更多")
					more.Menu(func(m *ui.Menu) {
						m.Item("重命名…").OnClick(func() {
							a.startRename(mine)
						})
						m.Separator()
						m.Item("删除歌单…").OnClick(func() {
							a.confirmDelete(mine)
						})
					})
				}
				switch {
				case pl.SpecialType != 5:
				case a.pl.Radio() == heartRadio:

					pillButton(iconX, "退出心动模式", p.hover.Over(p.bg), p.text).OnClick(func() {
						a.exitRadio()
					})
				default:
					label := "心动模式"
					if a.radioStarting == heartRadio {
						label = "正在开启…"
					}

					pillButton(iconHeartFill, label, p.hover.Over(p.bg), p.text).OnClick(func() {
						a.startHeartMode()
					})
				}
			})
		})
	})
}

// trackRows lists tracks under a header, which scrolls with them; a click
// plays the list from the track clicked.
func (a *app) trackRows(tracks []netease.Track, covers bool, header func(), footer ...func()) {
	a.trackRowsProviderOptions(len(tracks), func(i int) *netease.Track { return &tracks[i] }, func(i int) {
		a.pl.PlayQueue(tracks, i)
	}, covers, trackRowsOptions{
		ShowAlbum: true,
		Liked:     func(id int64) bool { revisionSignal(&a.likeRevision).Get(); return a.liked[id] },
		Like:      func(tr *netease.Track, _ bool) ui.Element { return a.likeButton(tr, 15, a.pal.muted) },
	}, header, footer...)
}

// nowPlayingBars dance in the row of the track playing.
func (a *app) nowPlayingBars() {
	color := a.pal.accent
	ui.Box().Style(style.Width(16), style.Height(14)).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		a.rowBars.step(p.Now(), lv, live)
		drawBars(p, r, &a.rowBars, 4, color, 2.5)
		if live || a.rowBars.group(0, pluginapi.SpectrumBands) > 0.01 {
			p.RepaintNext()
		}
	})
}
