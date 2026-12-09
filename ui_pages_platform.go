package netease

import (
	"time"

	"github.com/waygu-music-plugin/netease/internal/client"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Platform UI extension seam.
//
// Keep generic options and callbacks needed to reuse the upstream list
// renderer for provider-owned data here. Provider menus, state and protocol
// behavior belong in the provider adapter, not in the upstream page code.

type trackRowsOptions struct {
	Menu      func(*ui.Menu, *netease.Track, int64)
	Liked     func(int64) bool
	Favorite  func(netease.Track, bool)
	Like      func(*netease.Track, bool) ui.Element
	ShowAlbum bool
}

// cardWidth keeps platform card pages aligned with the upstream card layout:
// the column count is stable at the current width and each card uses the
// remaining space instead of a fixed width.
func (a *app) cardWidth() (int, float32) {
	c := ui.Current()
	const gap = 20

	w := c.Size().Get().Width
	cols := a.columns(168)
	inner := w - sidebarWidth - 2*pagePad
	return cols, (inner - gap*float32(cols-1)) / float32(cols)
}

func (a *app) sharedLikeButton(tr *netease.Track, liked bool, color s.Color, favorite func(netease.Track, bool)) ui.Element {
	icon, label := iconHeart, "喜欢"
	if liked {
		icon, label, color = iconHeartFill, "取消喜欢", a.pal.like
	}
	b := iconButton(icon, 15, color, label)

	b.OnClick(func() {
		if favorite != nil {
			favorite(*tr, !liked)
		}
	})
	return b
}

// Provider list renderer.
//
// This virtual-list implementation is kept outside ui_pages.go so the upstream
// list renderer remains unchanged. It shares the upstream row primitives while
// accepting lazy data and provider-owned actions through trackRowsOptions.
func (a *app) trackRowsProvider(total int, get func(int) *netease.Track, play func(int), covers bool, header func(), footer ...func()) {
	a.trackRowsProviderOptions(total, get, play, covers, trackRowsOptions{ShowAlbum: true, Like: func(tr *netease.Track, liked bool) ui.Element {
		return a.likeButton(tr, 15, a.pal.muted)
	}}, header, footer...)
}

func (a *app) trackRowsProviderOptions(total int, get func(int) *netease.Track, play func(int), covers bool, options trackRowsOptions, header func(), footer ...func()) {
	c := ui.Current()
	// A song's menu can take it out of the playlist it is listed in.
	var pid int64
	if a.route.page == pagePlaylist {
		pid = a.route.id
	}

	w := c.Size().Get().Width
	// An album's page has no column of the album its songs are on.
	wide := w-sidebarWidth > 820 && a.route.page != pageAlbum
	top, bottom := a.insets()
	// Rows out of view are not built, their marks with them: a list
	// scrolled away from its start or end has content under the bars.
	a.ensureScroll()
	a.followScrollEdges(a.trackList)
	rows := total + 1 + len(footer)

	ui.List(rowIndices(rows), func(i int) int { return i }, func(i int, _ ui.ListRow) {
		if i == 0 {
			ui.Column().Children(func() {
				a.startMark()
				header()
			})
			return
		}
		if i == rows-1 {
			defer a.endMark()
		}
		if i > total {
			footer[i-total-1]()
			return
		}
		i--
		tr := get(i)
		if tr == nil {
			a.pendingTrackRow(i, wide, covers, options.ShowAlbum)
			return
		}
		a.providerTrackRow(i, tr, pid, wide, covers, options, play)
	}).Key(a.route).TrackScroll(a.trackList).
		Style(s.Grow(1), s.Padding(top+pageGap, pagePad-12, bottom+32, pagePad-12)).ScrollbarInsets(s.Pad(top, 0, bottom, 0))
}

// providerTrackRow is one song of a provider list, as the upstream list
// shows it: its number or the bars while it plays, cover, name and artists,
// album, heart and length.
func (a *app) providerTrackRow(i int, tr *netease.Track, pid int64, wide, covers bool, options trackRowsOptions, play func(int)) {
	p := a.pal
	playing := func() bool {
		cur := a.pl.Current()
		return cur != nil && cur.ID == tr.ID
	}
	row := ui.ButtonBase().Key(tr.ID).Style(s.Height(54), s.Padding(0, 12, 0, 12), s.Gap(14), s.Radius(10), s.Align(s.Center)).FocusRing(false).Label(tr.Name)
	if options.Menu != nil {
		row.ContextMenu(func(m *ui.Menu) { options.Menu(m, tr, pid) })
	} else {
		row.ContextMenu(a.songItems(tr, pid))
	}

	hovered := hoverState(row)
	background := ui.AnimateColorTo(func() s.Color {
		if playing() {
			return p.accent.Alpha(.09)
		}
		if hovered.Get() {
			return p.hover
		}
		return s.Transparent
	}, ui.Animation{Duration: 100 * time.Millisecond})
	row.Style(s.Background(background.Get))
	if !tr.Playable() {

		row.Style(ui.LiveOpacity(0.42))
	}
	row.Children(func() {
		ui.Box().Style(s.Width(26), s.Align(s.Center), s.Justify(s.Center)).Children(func() {

			ui.Show(playing, a.nowPlayingBars, func() {
				ui.Show(func() bool { return hovered.Get() && tr.Playable() }, func() {
					ui.Icon(iconPlay).Style(s.Width(13), s.Height(13), s.TextColor(p.text))
				}, func() {
					ui.Textf("%d", i+1).Style(s.FontSize(13), s.FontFeatures("tnum"), s.TextColor(p.faint))
				})
			})
		})
		if covers {
			a.cover(tr.Album.PicURL, 96, 38, 6)
		}
		ui.Column().Style(s.Grow(3), s.Basis(0), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Spans(func() []ui.Span {
				name := p.text
				if playing() {
					name = p.accent
				}
				spans := []ui.Span{{Text: tr.Name, Style: s.Of(s.FontWeight(500), s.TextColor(name))}}
				if len(tr.Alias) > 0 {
					spans = append(spans, ui.Span{Text: "（" + tr.Alias[0] + "）", Style: s.TextColor(p.faint)})
				}
				return spans
			}).Style(s.FontSize(14), s.SingleLine(true))
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {

				if !tr.Playable() {

					ui.Text("VIP").Style(s.FontSize(9), s.FontWeight(800), s.TextColor(p.accent), s.Padding(0, 4), s.Radius(3), s.BorderWidth(1), s.BorderColor(p.accent.Alpha(0.6)))
				}
				a.artistLinks(tr, p.muted, p.text).Style(s.FontSize(12.5), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))

				if tr.Reason != "" {

					ui.Text(tr.Reason).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(p.accent), s.Padding(1, 6), s.Radius(999), s.Background(p.accent.Alpha(0.1)), s.SingleLine(true))
				}
			})
		})
		if wide && options.ShowAlbum {

			album := ui.RichText(func() {}).Style(s.Grow(2), s.Basis(0), s.MinWidth(0), s.FontSize(12.5), s.TextColor(p.muted), s.SingleLine(true))
			album.Children(func() {

				if tr.Album.ID == 0 {
					ui.Text(tr.Album.Name)
				} else {

					a.link(tr.Album.Name, p.muted, p.text, route{page: pageAlbum, id: tr.Album.ID})
				}
			})
		}
		// A liked song's heart shows; the others' as the pointer is on them.
		ui.Box().Style(s.Width(32), s.Height(32), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			isLiked := func() bool { return tr.Fav || options.Liked != nil && options.Liked(tr.ID) }
			ui.Show(func() bool { return isLiked() || hovered.Get() }, func() {
				if options.Like != nil {
					options.Like(tr, isLiked()).Key("like")
				} else if options.Liked != nil {
					ui.DynamicOn(isLiked, func(liked bool) { a.sharedLikeButton(tr, liked, p.muted, options.Favorite) })
				}
			})
		})

		ui.Text(clock(tr.Length())).Style(s.FontSize(12.5), s.FontFeatures("tnum"), s.TextColor(p.faint), s.Width(44), s.TextAlign(s.End))
	})

	row.OnClick(func() {
		if tr.Playable() {
			play(i)
		}
	})
}

func (a *app) pendingTrackRow(i int, wide, covers, showAlbum bool) {

	a.platformTrackRowSkeleton(a.pageShimmer(), i, wide, covers, showAlbum)
}
