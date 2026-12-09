package netease

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/waygu-music-plugin/netease/internal/client"
)

// suggestDelay is how long typing pauses before suggestions are asked for.
const suggestDelay = 220 * time.Millisecond

// suggestState is what a search may be after, as its query is typed.
type suggestState struct {
	query   string // what they are for
	items   []suggestion
	loading bool
	failed  bool
	cancel  context.CancelFunc
	timer   *time.Timer // waiting for typing to pause
}

// suggestion is a page a query may be after: a song's search, or an
// artist's, album's or playlist's page.
type suggestion struct {
	key          string // its option in the popup
	name, detail string
	kind         string
	route        route
}

// suggest asks for suggestions for q, once typing pauses.
func (a *app) suggest(q string) {
	ctx := a.scope
	s := &a.suggestions
	if q == s.query {
		return
	}
	a.dismissSuggestions()
	s.query, s.loading = q, true
	ctx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	post := a.scopedPost()
	request := searchSuggest
	s.timer = time.AfterFunc(suggestDelay, func() {
		if ctx.Err() != nil {
			return
		}
		res, err := request(ctx, q)
		post(func() {
			// Typed on, or searched since.
			if ctx.Err() != nil || q != s.query {
				return
			}
			s.timer, s.loading, s.failed = nil, false, err != nil
			s.items = suggestionList(res)
			publish(&a.suggestionRevision)
		})
	})
}

func (a *app) dismissSuggestions() {
	s := &a.suggestions
	if s.timer != nil {
		s.timer.Stop()
	}
	if s.cancel != nil {
		s.cancel()
	}
	*s = suggestState{}
	publish(&a.suggestionRevision)
}

// suggestionList is the first ten suggestions, the kinds in the order
// NetEase ranks them.
func suggestionList(res netease.Suggestions) []suggestion {
	byKind := map[string][]suggestion{}
	for _, t := range res.Songs {
		byKind["songs"] = append(byKind["songs"], suggestion{fmt.Sprint("song:", t.ID), t.Name, t.ArtistNames(), "单曲",
			route{page: pageSearch, query: t.Name, kind: netease.SearchSongs}})
	}
	for _, ar := range res.Artists {
		byKind["artists"] = append(byKind["artists"], suggestion{fmt.Sprint("artist:", ar.ID), ar.Name, "", "歌手",
			route{page: pageArtist, id: ar.ID}})
	}
	for _, al := range res.Albums {
		byKind["albums"] = append(byKind["albums"], suggestion{fmt.Sprint("album:", al.ID), al.Name, al.ArtistNames(), "专辑",
			route{page: pageAlbum, id: al.ID}})
	}
	for _, pl := range res.Playlists {
		byKind["playlists"] = append(byKind["playlists"], suggestion{fmt.Sprint("playlist:", pl.ID), pl.Name, pl.Creator.Nickname, "歌单",
			route{page: pagePlaylist, id: pl.ID}})
	}
	var out []suggestion
	for _, kind := range append(res.Order, "songs", "artists", "albums", "playlists") {
		out = append(out, byKind[kind]...)
		delete(byKind, kind) // listed once, if also in the order
	}
	return out[:min(len(out), 10)]
}

// searchField is the search field atop the sidebar, which suggests what
// its query may be after as it is typed, and, empty, lists the searches
// before.
func (a *app) searchField() {
	p := a.pal
	field := ui.Row().Style(style.Height(32), style.Padding(0, 10), style.Gap(7), style.Radius(9), style.Align(style.Center), style.Margin(0, 0, 14, 0), style.BorderWidth(1))
	field.Style(style.Dynamic(func() style.Attr {
		if a.searchBox.Focused() {
			return style.Of(style.Background(p.bg), style.BorderColor(p.accent.Alpha(.6)), style.Shadow(style.BoxShadow{Spread: 3, Color: p.accent.Alpha(.25)}))
		}
		return style.Of(style.Background(p.hover), style.BorderColor(p.hairline))
	}))
	field.Children(func() {
		ui.Icon(iconSearch).Style(style.Width(14), style.Height(14), style.TextColor(p.muted))
		query := ui.NewSignal(a.query)
		cb := ui.ComboboxBase(query)
		cb.Input.Placeholder("搜索歌曲、歌手、播客").OnSubmit(func() { a.search(query.Get()) })
		cb.Input.Element.Ref(&a.searchBox).Key("search").Label("搜索").Style(style.FontSize(13), style.Grow(1), style.MinWidth(0)).
			OnFocus(func(focused bool) {
				if focused && strings.TrimSpace(query.Get()) != "" {
					a.suggest(strings.TrimSpace(query.Get()))
				}
			})
		ui.Watch(query.Get, func(text, _ string) {
			q := strings.TrimSpace(text)
			if !a.searchBox.Focused() {
				return
			}
			if q == "" {
				a.dismissSuggestions()
				return
			}
			a.suggest(q)
		})
		ui.OnCleanup(a.dismissSuggestions)
		cb.Popup(func(panel ui.Element) {
			panel.Style(style.Width(360), style.Padding(6), style.Radius(12), style.Background(p.bg),
				style.BorderWidth(1), style.BorderColor(p.hairline), style.Shadow(style.BoxShadow{Y: 8, Blur: 24, Spread: -4, Color: style.RGBA(0, 0, 0, .2)}))
			option := func(q, key, label string) ui.Element {
				return cb.Item(key).Key(key).Style(style.MinHeight(36), style.Padding(6, 10), style.Gap(10), style.Radius(7), style.Align(style.Center),
					style.Checked(style.Background(p.hover))).Label(label).OnClick(func() {
					a.choose(key, q)
					query.Set(a.query)
				})
			}
			ui.DynamicOn(func() string { return strings.TrimSpace(query.Get()) }, func(q string) {
				if q == "" {
					panel.Label("搜索历史")
					history := ui.NewSignalFunc(a.host.GlobalSearchHistory(), slices.Equal[[]string])
					ui.Show(func() bool { return len(history.Get()) > 0 }, func() {
						ui.Row().Style(style.Padding(2, 4, 2, 10), style.Align(style.Center)).Children(func() {
							ui.Text("搜索历史").Style(style.FontSize(12), style.TextColor(p.muted), style.Grow(1))
							iconButton(iconTrash, 14, p.muted, "清空搜索历史").KeepFocus().OnClick(func() {
								a.host.ClearSearchHistory()
								history.Set(nil)
							})
						})
						ui.For(history.Get, func(h string) string { return h }, func(h string) {
							option(q, "history:"+h, h).Children(func() {
								ui.Icon(iconSearch).Style(style.Width(13), style.Height(13), style.TextColor(p.muted))
								ui.Text(h).Style(style.FontSize(13), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
							})
						})
					})
					return
				}
				panel.Label("搜索建议")
				option(q, "query", "搜索“"+q+"”").Children(func() {
					ui.Icon(iconSearch).Style(style.Width(13), style.Height(13), style.TextColor(p.muted))
					ui.Text("搜索“"+q+"”").Style(style.FontSize(13), style.FontWeight(500), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				})
				ui.Dynamic(func() {
					revisionSignal(&a.suggestionRevision).Get()
					if a.suggestions.query != q {
						return
					}
					for _, sg := range a.suggestions.items {
						option(q, sg.key, sg.kind+"："+sg.name).Children(func() {
							ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
								ui.Text(sg.name).Style(style.FontSize(13), style.SingleLine(true))
								if sg.detail != "" {
									ui.Text(sg.detail).Style(style.FontSize(11.5), style.TextColor(p.muted), style.SingleLine(true))
								}
							})
							ui.Text(sg.kind).Style(style.FontSize(11.5), style.TextColor(p.faint))
						})
					}
				})
			})
		}, ui.Placement{Side: ui.SideBottom, Align: style.Start, Offset: 8})
	})
}

// choose goes where the option chosen in the search field's popup goes.
func (a *app) choose(key, q string) {
	if h, ok := strings.CutPrefix(key, "history:"); ok {
		a.query = h
		a.search(h)
		return
	}
	if key == "query" {
		a.search(q)
		return
	}
	for _, sg := range a.suggestions.items {
		if sg.key != key {
			continue
		}
		if sg.route.page == pageSearch {
			a.query = sg.route.query
			a.searchFor(sg.route)
			return
		}
		a.host.RememberGlobalSearch(q)
		a.dismissSuggestions()
		a.open(sg.route)
		return
	}
}
