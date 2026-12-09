package netease

import (
	"errors"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/waygu-music-plugin/netease/internal/client"
)

// The listener's own playlists: making them, renaming them, deleting them,
// and adding songs to them or taking songs out.

// These edit playlists with NetEase; tests replace them.
var (
	createPlaylist     = netease.CreatePlaylist
	renamePlaylist     = netease.RenamePlaylist
	addToPlaylist      = netease.AddToPlaylist
	removeFromPlaylist = netease.RemoveFromPlaylist
	deletePlaylist     = netease.DeletePlaylist
	savePlaylist       = netease.SubscribePlaylist
)

// nameDialog asks for a playlist's name: a new one's, or one's new name.
type nameDialog struct {
	open   bool
	name   string
	rename int64          // the playlist renamed, or 0 to make one
	add    *netease.Track // the song to add to the playlist made, if any
	busy   bool           // NetEase is making the playlist
}

// deleteDialog asks whether to delete one of the listener's playlists.
type deleteDialog struct {
	open bool
	id   int64
	name string
}

// editable returns the listener's playlist id if they may edit its songs
// and name, or nil: the liked songs' are their hearts'.
func (a *app) editable(id int64) *netease.Playlist {
	for i := range a.mine {
		if a.mine[i].ID == id && a.mine[i].SpecialType != 5 {
			return &a.mine[i]
		}
	}
	return nil
}

// isSaved reports whether the listener saved playlist pl, as its page or
// the sidebar says.
func (a *app) isSaved(pl *netease.Playlist) bool {
	return pl.Subscribed || slices.ContainsFunc(a.saved, func(s netease.Playlist) bool { return s.ID == pl.ID })
}

// savable reports whether the listener may save playlist pl: anyone's but
// their own. Signed out, saving asks them to sign in.
func (a *app) savable(pl *netease.Playlist) bool {
	return a.profile == nil || pl.Creator.UserID != a.profile.UserID
}

// toggleSaved saves playlist pl for the listener, or unsaves it, at once
// in the app and then with NetEase, going back if NetEase refuses. Signed
// out, it asks the listener to sign in.
func (a *app) toggleSaved(pl netease.Playlist) {
	ctx := a.scope
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	id := pl.ID
	if a.savingPl[id] {
		return
	}
	if a.savingPl == nil {
		a.savingPl = map[int64]bool{}
	}
	a.savingPl[id] = true
	save := !a.isSaved(&pl)
	at := a.setSaved(pl, save, 0)
	uid := a.profile.UserID
	post := a.scopedPost()
	go func() {
		err := savePlaylist(ctx, id, save)
		post(func() {
			delete(a.savingPl, id)
			switch {
			case a.profile == nil || a.profile.UserID != uid:
				// Signed out or in as someone else meanwhile.
			case err != nil:
				a.setSaved(pl, !save, max(at, 0))
				a.toast = "操作失败，请稍后再试"
			case save:
				a.toast = "已收藏"
			default:
				a.toast = "已取消收藏"
			}
		})
	}()
}

// setSaved marks playlist pl saved or not, on its page and in the sidebar,
// where a saved one goes at index at, and returns where it was there, or
// -1.
func (a *app) setSaved(pl netease.Playlist, save bool, at int) int {
	if loaded := a.playlists[pl.ID]; loaded != nil {
		loaded.Subscribed = save
	}
	// A new slice, not shifting the one the sidebar may be listing.
	saved := slices.Clone(a.saved)
	was := slices.IndexFunc(saved, func(s netease.Playlist) bool { return s.ID == pl.ID })
	if was >= 0 {
		saved = slices.Delete(saved, was, was+1)
	}
	if save {
		pl.Subscribed = true
		pl.Tracks, pl.TrackIDs = nil, nil
		saved = slices.Insert(saved, min(at, len(saved)), pl)
	}
	a.saved = saved
	publish(&a.accountRevision)
	return was
}

// loadMine loads the playlists the listener uid made and saved.
func (a *app) loadMine(uid int64) {
	ctx := a.scope
	post := a.scopedPost()
	go func() {
		made, saved, err := netease.UserPlaylists(ctx, uid)
		post(func() {
			if err == nil && a.profile != nil && a.profile.UserID == uid {
				a.mine, a.saved = made, saved
				publish(&a.accountRevision)
			}
		})
	}()
}

// playlistChanged forgets what was loaded of playlist id, which NetEase
// changed: loaded anew if shown, and the sidebar's covers with it.
func (a *app) playlistChanged(id int64) {
	delete(a.playlists, id)
	if a.route.page == pagePlaylist && a.route.id == id {
		a.loadPlaylist(id, false)
	}
	if a.profile != nil {
		a.loadMine(a.profile.UserID)
	}
}

// newPlaylist asks for the name of a playlist to make, then adds tr to it
// if set. Signed out, it asks the listener to sign in.
func (a *app) newPlaylist(tr *netease.Track) {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	a.naming = nameDialog{open: true, add: tr}
	a.nameSignal().Set(true)
}

// startRename asks for a new name for the listener's playlist pl.
func (a *app) startRename(pl *netease.Playlist) {
	a.naming = nameDialog{open: true, name: pl.Name, rename: pl.ID}
	a.nameSignal().Set(true)
}

// submitName makes the playlist named, or renames one: at once in the app,
// as NetEase may refuse, when renaming.
func (a *app) submitName() {
	ctx := a.scope
	d := &a.naming
	name := strings.TrimSpace(d.name)
	if name == "" || d.busy {
		return
	}
	if d.rename != 0 {
		id := d.rename
		d.open = false
		a.nameSignal().Set(false)
		pl := a.editable(id)
		if pl == nil || pl.Name == name {
			return
		}
		old := pl.Name
		a.setPlaylistName(id, name)
		post := a.scopedPost()
		go func() {
			err := renamePlaylist(ctx, id, name)
			post(func() {
				if err != nil {
					a.setPlaylistName(id, old)
					a.toast = "重命名失败，请稍后再试"
				}
			})
		}()
		return
	}
	d.busy = true
	a.nameBusySignal().Set(true)
	add := d.add
	post := a.scopedPost()
	go func() {
		pl, err := createPlaylist(ctx, name)
		post(func() {
			a.naming.busy = false
			a.nameBusySignal().Set(false)
			if err != nil {
				a.toast = "创建歌单失败，请稍后再试"
				return
			}
			a.naming.open = false
			a.nameSignal().Set(false)
			// Under the liked songs, as NetEase lists the newest.
			at := 0
			if len(a.mine) > 0 && a.mine[0].SpecialType == 5 {
				at = 1
			}
			a.mine = slices.Insert(a.mine, at, *pl)
			publish(&a.accountRevision)
			pl.Tracks = nil
			a.playlists[pl.ID] = pl
			a.open(route{page: pagePlaylist, id: pl.ID})
			if add != nil {
				a.addTo(pl.ID, add)
			}
		})
	}()
}

// confirmDelete asks whether to delete the listener's playlist pl.
func (a *app) confirmDelete(pl *netease.Playlist) {
	a.deleting = deleteDialog{open: true, id: pl.ID, name: pl.Name}
	a.deleteSignal().Set(true)
}

// deleteChosen deletes the playlist the dialog asked about: at once from
// the sidebar, leaving its page, and then with NetEase, which may refuse:
// it comes back then.
func (a *app) deleteChosen() {
	ctx := a.scope
	id := a.deleting.id
	a.deleting.open = false
	a.deleteSignal().Set(false)
	i := slices.IndexFunc(a.mine, func(pl netease.Playlist) bool { return pl.ID == id })
	if i < 0 || a.mine[i].SpecialType == 5 {
		return
	}
	pl := a.mine[i]
	a.mine = slices.Delete(slices.Clone(a.mine), i, i+1)
	publish(&a.accountRevision)
	// Leave no way back to its page, and leave it for the page before.
	gone := func(r route) bool { return r.page == pagePlaylist && r.id == id }
	a.history = slices.DeleteFunc(a.history, gone)
	a.forward = slices.DeleteFunc(a.forward, gone)
	if gone(a.route) {
		r := route{page: pageHome}
		if n := len(a.history); n > 0 {
			r, a.history = a.history[n-1], a.history[:n-1]
		}
		a.show(r)
	}
	post := a.scopedPost()
	go func() {
		err := deletePlaylist(ctx, id)
		post(func() {
			if err != nil {
				a.mine = slices.Insert(a.mine, min(i, len(a.mine)), pl)
				publish(&a.accountRevision)
				a.toast = "删除失败，请稍后再试"
				return
			}
			delete(a.playlists, id)
			a.toast = "已删除歌单"
		})
	}()
}

func (a *app) setPlaylistName(id int64, name string) {
	if pl := a.editable(id); pl != nil {
		pl.Name = name
	}
	if pl := a.playlists[id]; pl != nil {
		pl.Name = name
	}
	publish(&a.accountRevision)
	if a.route == (route{page: pagePlaylist, id: id}) {
		publish(&a.pageRevision)
	}
}

// addTo adds tr to the listener's playlist pid; a toast says how it went.
func (a *app) addTo(pid int64, tr *netease.Track) {
	ctx := a.scope
	id := tr.ID
	post := a.scopedPost()
	go func() {
		err := addToPlaylist(ctx, pid, id)
		post(func() {
			switch {
			case errors.Is(err, netease.ErrInPlaylist):
				a.toast = "歌曲已在歌单中"
			case err != nil:
				a.toast = "添加失败，请稍后再试"
			default:
				a.toast = "已添加到歌单"
				a.playlistChanged(pid)
			}
		})
	}()
}

// removeFrom takes tr out of the listener's playlist pid, at once in the
// app and then with NetEase, which may refuse: the song comes back then.
func (a *app) removeFrom(pid int64, tr *netease.Track) {
	ctx := a.scope
	id := tr.ID
	pl := a.playlists[pid]
	var before []netease.Track
	if pl != nil {
		// A new list: the player may be playing the old one.
		before = pl.Tracks
		pl.Tracks = slices.DeleteFunc(slices.Clone(before), func(t netease.Track) bool { return t.ID == id })
		if a.route == (route{page: pagePlaylist, id: pid}) {
			publish(&a.pageRevision)
		}
	}
	post := a.scopedPost()
	go func() {
		err := removeFromPlaylist(ctx, pid, id)
		post(func() {
			if err != nil {
				if pl != nil && a.playlists[pid] == pl {
					pl.Tracks = before
					if a.route == (route{page: pagePlaylist, id: pid}) {
						publish(&a.pageRevision)
					}
				}
				a.toast = "移除失败，请稍后再试"
				return
			}
			// The songs listed are right: only the sidebar's covers may
			// have changed.
			if a.profile != nil {
				a.loadMine(a.profile.UserID)
			}
		})
	}()
}

// playlistItems are the items of a song's menu that put it in the
// listener's playlists, or take it out of pid, the one it is listed in, if
// set.
func (a *app) playlistItems(m *ui.Menu, tr *netease.Track, pid int64) {
	if a.profile == nil {
		return
	}
	m.Separator()
	m.Submenu("添加到歌单", func(m *ui.Menu) {
		m.Item("新建歌单…").OnClick(func() {
			a.newPlaylist(tr)
		})
		var to []*netease.Playlist
		for i := range a.mine {
			if pl := &a.mine[i]; pl.SpecialType != 5 && pl.ID != pid {
				to = append(to, pl)
			}
		}
		if len(to) > 0 {
			m.Separator()
		}
		for _, pl := range to {
			m.Item(pl.Name).OnClick(func() {
				a.addTo(pl.ID, tr)
			})
		}
	})

	if a.editable(pid) != nil {
		m.Item("从歌单中移除").OnClick(func() {
			a.removeFrom(pid, tr)
		})
	}
}

// playlistNameDialog asks for the name of a playlist to make, or a new
// name for one.
func (a *app) playlistNameDialog() {
	p := a.pal
	d := &a.naming
	open := a.nameSignal()
	ui.Watch(open.Get, func(open, _ bool) { d.open = open })
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		dialogFrame(backdrop, panel, "playlist-name", p, 360, style.Padding(24), style.Radius(18), style.Gap(16))
		title, action := "新建歌单", "创建"
		if d.rename != 0 {
			title, action = "重命名歌单", "保存"
		}
		ui.Text(title).Style(style.FontSize(17), style.FontWeight(700))
		name := ui.NewSignal(d.name)
		ui.TextInput(name).Placeholder("歌单名称").OnSubmit(func() { d.name = name.Get(); a.submitName() }).
			Element.Key("name").Label("歌单名称").Style(style.FontSize(14)).AutoFocus()
		ui.Row().Style(style.Gap(10), style.Justify(style.End)).Children(func() {
			pillButton(nil, "取消", p.hover.Over(p.bg), p.text).OnClick(func() { open.Set(false) })
			ui.DynamicOn(a.nameBusySignal().Get, func(busy bool) {
				label := action
				if busy {
					label = "正在创建…"
				}
				disabled := func() bool { return strings.TrimSpace(name.Get()) == "" || busy }
				ok := pillButton(nil, label, p.accent, p.onAccent).AccessDisabled(disabled)
				ok.Style(style.Opacity(func() float32 {
					if disabled() {
						return .5
					}
					return 1
				}))
				ok.OnClick(func() {
					if !disabled() {
						d.name = name.Get()
						a.submitName()
					}
				})
			})
		})
	})
}

// deletePlaylistDialog asks whether to delete a playlist, which can't be
// undone.
func (a *app) deletePlaylistDialog() {
	p := a.pal
	d := &a.deleting
	open := a.deleteSignal()
	ui.Watch(open.Get, func(open, _ bool) { d.open = open })
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		dialogFrame(backdrop, panel, "playlist-delete", p, 360, style.Padding(24), style.Radius(18), style.Gap(8))
		ui.Text("删除歌单").Style(style.FontSize(17), style.FontWeight(700))
		ui.Text("确定删除歌单“"+d.name+"”吗？删除后无法恢复。").Style(style.FontSize(13), style.TextColor(p.muted), style.LineHeight(1.45))
		ui.Row().Style(style.Gap(10), style.Justify(style.End), style.Margin(8, 0, 0, 0)).Children(func() {
			pillButton(nil, "取消", p.hover.Over(p.bg), p.text).OnClick(func() { open.Set(false) })
			pillButton(nil, "删除", p.accent, p.onAccent).OnClick(func() { open.Set(false); a.deleteChosen() })
		})
	})
}

func (a *app) nameSignal() *ui.Signal[bool] {
	if a.nameViewOpen == nil {
		a.nameViewOpen = ui.NewSignal(a.naming.open)
	}
	return a.nameViewOpen
}

func (a *app) deleteSignal() *ui.Signal[bool] {
	if a.deleteViewOpen == nil {
		a.deleteViewOpen = ui.NewSignal(a.deleting.open)
	}
	return a.deleteViewOpen
}

func (a *app) nameBusySignal() *ui.Signal[bool] {
	if a.nameBusy == nil {
		a.nameBusy = ui.NewSignal(a.naming.busy)
	}
	return a.nameBusy
}
