package netease

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/waygu-music-plugin/netease/internal/client"
)

// searchResults and searchSuggest search NetEase; tests replace them.
var (
	searchResults = netease.SearchPage
	searchSuggest = netease.SearchSuggest
)

// searchLimit is how many results load at a time.
const searchLimit = 60

// searchKinds are the kinds of search, as their tabs show them.
var searchKinds = []struct {
	kind        netease.SearchType
	label, unit string
}{
	{netease.SearchSongs, "单曲", "首单曲"},
	{netease.SearchArtists, "歌手", "位歌手"},
	{netease.SearchAlbums, "专辑", "张专辑"},
	{netease.SearchPlaylists, "歌单", "个歌单"},
	{netease.SearchUsers, "用户", "位用户"},
	{netease.SearchPodcasts, "播客", "个播客"},
}

// searchData is what a search found, as far as its pages have loaded.
type searchData struct {
	res  netease.SearchResult
	page paged
}

// search searches for q, of the kind last searched for.
func (a *app) search(q string) {
	q = strings.TrimSpace(q)
	if q == "" {
		return
	}
	kind := a.searched.kind
	if kind == 0 {
		kind = netease.SearchSongs
	}
	a.searchFor(route{page: pageSearch, query: q, kind: kind})
}

// searchFor opens the page of a search, remembering its query. Searched
// for again, it loads anew.
func (a *app) searchFor(r route) {
	a.host.RememberGlobalSearch(r.query)
	a.dismissSuggestions()
	if r == a.route {
		a.setNowPlaying(false)
		a.loadSearch(r, true)
		publish(&a.pageRevision)
		return
	}
	a.open(r)
}

// loadSearch loads the first page of a search, unless it has, or again.
func (a *app) loadSearch(r route, again bool) {
	if a.searches[r] != nil && !again {
		return
	}
	d := &searchData{}
	a.searches[r] = d
	a.moreResults(r, d)
}

// moreResults loads the next page of a search. A search done again has
// new data, so the last one's pages land where nothing shows them.
func (a *app) moreResults(r route, d *searchData) {
	ctx := a.scope
	if d.page.loading {
		return
	}
	d.page.loading, d.page.err = true, ""
	offset := d.res.Len()
	post := a.scopedPost()
	go func() {
		res, err := searchResults(ctx, r.query, r.kind, searchLimit, offset)
		post(func() {
			if a.route == r && a.searches[r] == d {
				defer publish(&a.pageRevision)
			}
			d.page.loading = false
			if err != nil {
				d.page.err = "搜索失败，请稍后再试"
				return
			}
			d.res.Append(res)
			// A server can claim more while sending none.
			d.page.loaded, d.page.more = true, res.Len() > 0 && d.res.Len() < d.res.Total
		})
	}()
}

// searchHistoryLimit is how many searches the history keeps.
const searchHistoryLimit = 20

// rememberSearch puts q first in the history of searches, once.
func (a *app) searchPage() {
	r := a.route
	d := a.searches[r]
	if d == nil {
		d = &searchData{}
	}
	header := func() { a.searchHeader(d) }
	more := func() { a.moreResults(r, d) }
	if r.kind == netease.SearchSongs {
		if !d.page.loaded && d.page.loading {
			a.trackSkeleton(a.pageShimmer(), true, header)
			return
		}
		a.trackRows(d.res.Songs, true, header, func() {
			a.pageFoot(&d.page, more)
			a.searchEmpty(d)
		})
		return
	}
	a.scrollPage(func() {
		header()
		res := &d.res

		switch r.kind {
		case netease.SearchArtists:

			ui.Box().Style(s.Columns(s.Repeat(a.columns(132), s.Fr(1))), s.GapX(20), s.GapY(28)).Children(func() {
				for i := range res.Artists {

					a.artistCard(&res.Artists[i])
				}
			})
		case netease.SearchAlbums:
			a.albumGrid(res.Albums)
		case netease.SearchPlaylists:

			ui.Box().Style(s.Columns(s.Repeat(a.columns(156), s.Fr(1))), s.GapX(20), s.GapY(28)).Children(func() {
				for i := range res.Playlists {

					a.foundPlaylistCard(&res.Playlists[i])
				}
			})
		case netease.SearchUsers:
			for i := range res.Users {

				a.userRow(&res.Users[i])
			}
		case netease.SearchPodcasts:
			for i := range res.Podcasts {

				a.podcastRow(&res.Podcasts[i])
			}
		}
		if !d.page.loaded && d.page.loading {
			a.playlistCardsSkeleton(a.pageShimmer(), a.columns(156), 156, false)
			return
		}
		a.pageFoot(&d.page, more)
		a.searchEmpty(d)
	})
}

func (a *app) searchEmpty(d *searchData) {
	if d.page.loaded && d.res.Len() == 0 {
		a.empty("没有找到相关结果")
	}
}

// searchHeader is what was searched for, how many it found, and the tabs
// of what it may look for instead.
func (a *app) searchHeader(d *searchData) {
	r := a.route
	sub := "搜索"
	at := 0
	for i, k := range searchKinds {
		if k.kind == r.kind {
			at = i
			if d.page.loaded {
				sub = fmt.Sprintf("搜索 · 找到 %d %s", d.res.Total, k.unit)
			}
		}
	}
	a.heading("“"+r.query+"”", sub)
	ui.Row().Style(s.Margin(0, 0, 18, 0)).Children(func() {
		labels := make([]string, len(searchKinds))
		for i, k := range searchKinds {
			labels[i] = k.label
		}

		segmented(at, labels, func(at int) {
			r.kind = searchKinds[at].kind
			a.show(r)
		})
	})
}

// artistCard is an artist's round photo over their name, opening their page.
func (a *app) artistCard(ar *netease.ArtistProfile) {
	p := a.pal
	card := ui.ButtonBase().Style(s.Direction(s.Vertical), s.Gap(10), s.Align(s.Stretch)).FocusRing(false).Label(ar.Name)

	hovered := hoverState(card)
	card.Children(func() {
		photo := ar.Avatar
		if photo == "" {
			photo = ar.PicURL
		}
		art := ui.Box().Style(s.AspectRatio(1), s.Radius(999))
		cardLift(art, hovered.Get, p.cardShade)
		art.Children(func() { a.coverFill(photo, 400, 999) })
		ui.Text(ar.Name).Style(s.FontSize(13), s.FontWeight(500), s.SingleLine(true), s.AlignSelf(s.Center))
	})
	card.OnClick(func() {
		a.open(route{page: pageArtist, id: ar.ID})
	})
}

// foundPlaylistCard is a playlist a search found: its card, with how many
// songs it has and who made it under its name, as strangers' playlists
// are told apart by their makers.
func (a *app) foundPlaylistCard(pl *netease.Playlist) {
	sub := fmt.Sprintf("%d 首", pl.TrackCount)
	if pl.Creator.Nickname != "" {
		sub += " · " + pl.Creator.Nickname
	}
	a.coverCard(pl.Name, pl.Cover(), pl.PlayCount, sub, func() { a.loadPlaylist(pl.ID, true) }, func() {
		a.open(route{page: pagePlaylist, id: pl.ID})
	})
}
