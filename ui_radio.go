package netease

import (
	"context"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/waygu-music-plugin/netease/internal/client"
	"github.com/waygu-music-plugin/sdk/pluginapi"
)

// Radios play on without end: the personal FM, in one of its modes, as
// "fm:<mode>", and the heart mode of the liked songs, as "heart".

const heartRadio = "heart"

var fetchHeartMode = netease.HeartMode

var fmModes = []struct{ mode, label string }{
	{netease.FMDefault, "推荐"},
	{netease.FMFamiliar, "熟悉"},
	{netease.FMExplore, "探索"},
}

func fmRadio(mode string) string { return "fm:" + mode }

// radioLabel names a radio as the listener knows it.
func radioLabel(name string) string {
	if name == heartRadio {
		return "心动模式"
	}
	for _, m := range fmModes {
		if name == fmRadio(m.mode) {
			return "私人 FM · " + m.label
		}
	}
	return "私人 FM"
}

func playable(tracks []netease.Track) []netease.Track {
	var out []netease.Track
	for _, t := range tracks {
		if t.Playable() {
			out = append(out, t)
		}
	}
	return out
}

// likedPlaylist returns the ID of the listener's liked songs, or 0.
func (a *app) likedPlaylist() int64 {
	return likedPlaylistID(a.mine)
}

func likedPlaylistID(playlists []netease.Playlist) int64 {
	for _, pl := range playlists {
		if pl.SpecialType == 5 {
			return pl.ID
		}
	}
	return 0
}

// radioFeed fetches more tracks for an FM or heart-mode queue.
func (a *app) radioFeed(name string) pluginapi.QueueFeed {
	return func(ctx context.Context, cursor pluginapi.QueueFeedCursor, got func([]netease.Track, error)) {
		var fetch func() ([]netease.Track, error)
		switch {
		case strings.HasPrefix(name, "fm:"):
			mode := strings.TrimPrefix(name, "fm:")
			fetch = func() ([]netease.Track, error) { return netease.PersonalFM(ctx, mode) }
		case name == heartRadio:
			// More like the last song queued, from the song it began with.
			pid := a.likedPlaylist()
			var uid int64
			if a.profile != nil {
				uid = a.profile.UserID
			}
			if cursor.FirstID == 0 || cursor.LastID == 0 || (pid == 0 && uid == 0) {
				got(nil, nil)
				return
			}
			fetch = func() ([]netease.Track, error) {
				// A restored queue can reach its tail before the sidebar has loaded.
				if pid == 0 {
					made, _, err := netease.UserPlaylists(ctx, uid)
					if err != nil {
						return nil, err
					}
					pid = likedPlaylistID(made)
					if pid == 0 {
						return nil, pluginapi.ErrQueueFeedUnavailable
					}
				}
				return fetchHeartMode(ctx, cursor.LastID, cursor.FirstID, pid)
			}
		default:
			got(nil, nil)
			return
		}
		post := a.scopedPost()
		go func() {
			// The FM gives a song or three at a time, some of them VIP
			// songs the listener may not play: ask again for those.
			var tracks []netease.Track
			var err error
			for tries := 0; tries < 3 && len(tracks) == 0; tries++ {
				var more []netease.Track
				more, err = fetch()
				if err != nil {
					break
				}
				tracks = playable(more)
			}
			post(func() {
				if ctx.Err() == nil {
					got(tracks, err)
				}
			})
		}()
	}
}

// playFM plays the personal FM in the mode chosen, or goes on playing it.
func (a *app) playFM() {
	name := fmRadio(fmModes[a.fmMode].mode)
	if a.pl.Radio() == name {
		if !a.pl.Playing() {
			a.pl.TogglePlay()
		}
		return
	}
	a.radioStarting = name
	publish(&a.radioRevision)
	feed := a.radioFeed(name)
	feed(a.scope, pluginapi.QueueFeedCursor{}, func(tracks []netease.Track, err error) {
		if a.radioStarting != name {
			return
		}
		a.radioStarting = ""
		publish(&a.radioRevision)
		if err != nil || len(tracks) == 0 {
			a.toast = "私人 FM 暂时无法播放，请稍后再试"
			return
		}
		a.pl.PlayRadio(name, tracks, feed)
	})
}

// exitRadio stops the radio playing, but not the song it plays.
func (a *app) exitRadio() {
	name := a.pl.Radio()
	if name == "" {
		return
	}
	a.pl.EndRadio()
	label := radioLabel(name)
	if name != heartRadio {
		label = "私人 FM"
	}
	a.toast = "已退出" + label
}

// trashFM skips the song playing on the FM, which plays it no more.
func (a *app) trashFM() {
	ctx := a.scope
	tr := a.pl.Current()
	if tr == nil {
		return
	}
	id := tr.ID
	a.pl.Next()
	go netease.FMTrash(ctx, id)
}

// startHeartMode plays songs like one the listener likes: the one playing,
// if they like it, or else one of their liked songs at random.
func (a *app) startHeartMode() {
	ctx := a.scope
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	pid := a.likedPlaylist()
	if pid == 0 {
		a.toast = "喜欢一些歌曲后，即可开启心动模式"
		return
	}
	if a.pl.Radio() == heartRadio {
		a.setNowPlaying(true)
		return
	}
	var seed *netease.Track
	fromPlaying := false
	if cur := a.pl.Current(); cur != nil && a.liked[cur.ID] {
		s := *cur
		seed, fromPlaying = &s, true
	}
	liked := a.playlists[pid]
	a.radioStarting = heartRadio
	publish(&a.radioRevision)
	post := a.scopedPost()
	go func() {
		if seed == nil {
			if liked == nil {
				liked, _ = netease.PlaylistDetail(ctx, pid)
			}
			if liked != nil {
				if ok := playable(liked.Tracks); len(ok) > 0 {
					seed = &ok[rand.IntN(len(ok))]
				}
			}
		}
		var more []netease.Track
		var err error
		if seed != nil {
			more, err = fetchHeartMode(ctx, seed.ID, seed.ID, pid)
		}
		post(func() {
			if a.radioStarting != heartRadio {
				return
			}
			a.radioStarting = ""
			publish(&a.radioRevision)
			if seed == nil || err != nil {
				a.toast = "心动模式暂时无法开启，请稍后再试"
				return
			}
			more = playable(more)
			if fromPlaying && a.pl.Current() != nil && a.pl.Current().ID == seed.ID {
				a.pl.RadioFrom(heartRadio, more, a.radioFeed(heartRadio))
				return
			}
			a.pl.PlayRadio(heartRadio, append([]netease.Track{*seed}, more...), a.radioFeed(heartRadio))
		})
	}()
}

// fmPage is the personal FM: what it plays, large, over its cover's
// colors, with the FM's own controls, and heart mode below.
func (a *app) fmPage() {
	p := a.pal
	top, bottom := a.insets()

	a.followScrollEdges(a.pageScroll)
	ui.ScrollView().Key("fm").TrackScroll(a.pageScroll).Style(style.Grow(1), style.Padding(top+pageGap, pagePad, bottom+48, pagePad)).ScrollbarInsets(style.Pad(top, 0, bottom, 0)).Children(func() {
		a.startMark()
		defer a.endMark()
		// The mode the FM plays in, if it plays.
		for i, m := range fmModes {
			if a.pl.Radio() == fmRadio(m.mode) {
				a.fmMode = i
			}
		}
		ui.Row().Style(style.Align(style.End)).Children(func() {
			ui.Box().Style(style.Grow(1)).Children(func() { a.heading("私人 FM", "无尽推荐") })
			mode := a.fmMode
			ui.Box().Style(style.Margin(0, 0, 22, 0)).Children(func() {
				labels := make([]string, len(fmModes))
				for i, m := range fmModes {
					labels[i] = m.label
				}

				segmented(mode, labels, func(mode int) {
					a.fmMode = mode
					publish(&a.radioRevision)
					// Playing the FM, it changes to the mode at once.
					if strings.HasPrefix(a.pl.Radio(), "fm:") {
						a.playFM()
					}
				})
			})
		})
		a.fmCard()
		a.section("心动模式")
		a.heartCard(p)
	})
}

// fmCard shows the song the FM plays, or how to start it.
func (a *app) fmCard() {
	track := func() *netease.Track {
		if strings.HasPrefix(a.pl.Radio(), "fm:") {
			return a.pl.Current()
		}
		return nil
	}
	ui.DynamicOn(track, a.renderFMCard)
}

func (a *app) renderFMCard(tr *netease.Track) {
	pl := a.pl
	art := func() artwork { return nil }
	if tr != nil {
		art = pluginapi.DecodedArtworkView(a.host, tr.Album.PicURL, 600, true)
	}
	card := ui.Box().Key("fm-card").Style(style.Height(320), style.Radius(24), style.Background(style.Hex("#232328")), style.TextColor(white), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 44, Spread: -16, Color: a.pal.cardShade}))
	card.Children(func() {

		{
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(24), ui.GradientFill(ui.LinearGradient{Angle: 135, Oklab: true, From: style.Oklch(0.42, 0.14, 20), To: style.Oklch(0.3, 0.1, 300)}))
		}
		artImage(func() *ui.Bitmap { return backdrop(art()) }, 24)
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(24), ui.GradientFill(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: style.RGBA(0, 0, 0, 0.35), At: 0},
			{Color: style.RGBA(0, 0, 0, 0.1), At: 1},
		}}))
		ui.Row().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Padding(36, 40), style.Gap(40), style.Align(style.Center)).Children(func() {
			a.fmCovers(tr)
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
				label := func() string {
					revisionSignal(&a.radioRevision).Get()
					if radio := pl.Radio(); strings.HasPrefix(radio, "fm:") {
						return radioLabel(radio)
					}
					return "私人 FM · " + fmModes[a.fmMode].label
				}
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					ui.Icon(iconRadio).Style(style.Width(14), style.Height(14), style.TextColor(white.Alpha(0.75)))
					ui.Text(label).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(white.Alpha(0.75)))
				})
				if tr == nil {
					ui.Text("听见更多好音乐").Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6))
					ui.Text("根据你的口味，一首接一首，不停推荐").Style(style.FontSize(13.5), style.TextColor(white.Alpha(0.75)))
					ui.Row().Style(style.Margin(18, 0, 0, 0)).Children(func() {
						ui.DynamicOn(func() bool {
							revisionSignal(&a.radioRevision).Get()
							return strings.HasPrefix(a.radioStarting, "fm:")
						}, func(starting bool) {
							label := "开始收听"
							if starting {
								label = "正在调频…"
							}
							pillButton(iconPlay, label, white, style.Hex("#1d1d1f")).Disabled(starting).OnClick(a.playFM)
						})
					})
					return
				}
				ui.Text(tr.Name).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))

				ui.Show(func() bool { return !pl.Loading() && pl.Err() == "" }, func() {
					a.artistLinks(tr, white.Alpha(0.7), white, true).Style(style.FontSize(14), style.SingleLine(true))
				}, func() {
					ui.Text(func() string {
						if pl.Loading() {
							return "正在缓冲…"
						}
						return pl.Err()
					}).Style(style.FontSize(14), style.SingleLine(true), style.TextColor(func() style.Color {
						if pl.Loading() {
							return white.Alpha(0.7)
						}
						return white
					}))
				})
				ui.Row().Style(style.Gap(14), style.Align(style.Center), style.Margin(20, 0, 0, -8)).Children(func() {
					if a.profile != nil {

						iconButton(iconTrash, 20, white.Alpha(0.8), "不喜欢").OnClick(func() {
							a.trashFM()
						})
					}

					a.likeButton(tr, 20, white.Alpha(0.8))
					playButton(pl.Playing, 22, style.Hex("#1d1d1f")).Key("play").
						Style(style.Width(56), style.Height(56), style.Background(white), style.Hover(style.Scale(1.05)), style.Pressed(style.Scale(.92))).
						OnClick(pl.TogglePlay)

					iconButton(iconNext, 20, white.Alpha(0.8), "下一首").OnClick(func() {
						pl.Next()
					})
				})
			})
		})
	})
}

// fmCovers stacks the cover playing over the next one's, which peeks out
// behind it, tilted, as the FM's own player shows them.
func (a *app) fmCovers(tr *netease.Track) {
	const size = 232
	ui.Box().Style(style.Width(size+36), style.Height(size), style.NoShrink(true)).Children(func() {
		var next *netease.Track
		if tr != nil {
			if order, at := a.pl.PlayOrder(); at >= 0 && at+1 < len(order) {
				next = &a.pl.Queue()[order[at+1]]
			}
		}
		if next != nil {
			back := ui.Box().Key(next.ID).Style(style.Position(style.Absolute), style.Top(16), style.Left(36), style.Width(size-32), style.Height(size-32), style.Radius(14), style.Opacity(0.55), style.Background(white.Alpha(0.12)), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 24, Spread: -8, Color: style.RGBA(0, 0, 0, 0.4)}))

			back.Style(style.Rotate(6), style.X(14), style.Enter(style.Rotate(0), style.X(0)), ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 500 * time.Millisecond, Bounce: .2}}, Pose: true}))
			back.Children(func() { a.coverFill(next.Album.PicURL, 400, 14) })
		}
		front := ui.Box().Key("front").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size), style.Radius(16), style.Background(white.Alpha(0.12)), style.Shadow(style.BoxShadow{X: 0, Y: 20, Blur: 44, Spread: -10, Color: style.RGBA(0, 0, 0, 0.55)}))

		if tr == nil {

			front.Style(style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(iconRadio).Style(style.Width(64), style.Height(64), style.TextColor(white.Alpha(0.85)))
			})
			return
		}
		scale := ui.AnimateTo(func() float32 {
			if a.pl.Playing() {
				return 1
			}
			return .94
		}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: .25}})
		front.Style(style.Scale(scale.Get))
		front.Children(func() {

			ui.Box().Key(tr.ID).Style(style.Width(style.Fill), style.Height(style.Fill)).Style(style.Enter(style.Scale(.92)), ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true})).
				Children(func() { a.coverFill(tr.Album.PicURL, 600, 16) })
		})
	})
}

// heartCard starts heart mode: songs like those the listener likes.
func (a *app) heartCard(p palette) {
	ui.Dynamic(func() {
		revisionSignal(&a.radioRevision).Get()
		revisionSignal(&a.accountRevision).Get()
		a.renderHeartCard(p, a.pl.Radio() == heartRadio)
	})
}

func (a *app) renderHeartCard(p palette, on bool) {

	ui.Row().Style(style.Padding(22, 26), style.Gap(20), style.Radius(18), style.Align(style.Center), style.Background(p.hover)).Children(func() {
		ui.Box().Style(style.Width(56), style.Height(56), style.Radius(16), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true), ui.GradientFill(ui.LinearGradient{Angle: 135, Oklab: true, From: style.Oklch(0.72, 0.17, 10), To: style.Oklch(0.58, 0.22, 350)}), style.TextColor(white)).Children(func() { ui.Icon(iconHeartFill).Style(style.Width(26), style.Height(26)) })
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			ui.Text("从你喜欢的音乐出发").Style(style.FontSize(15), style.FontWeight(700))

			ui.Text("根据你红心过的歌曲，智能推荐风格相似的音乐，与你的喜欢穿插播放").Style(style.FontSize(12.5), style.TextColor(p.muted))
		})
		if on {

			pillButton(iconX, "退出心动模式", p.press.Over(p.bg), p.text).OnClick(func() {
				a.exitRadio()
			})
		}
		label := "开启心动模式"
		switch {
		case a.profile == nil:
			label = "登录后开启"
		case on:
			label = "正在播放"
		case a.radioStarting == heartRadio:
			label = "正在开启…"
		}

		pillButton(iconHeartFill, label, p.accent, p.onAccent).OnClick(func() {
			a.startHeartMode()
		})
	})
}
