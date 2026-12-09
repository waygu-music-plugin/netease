package netease

import (
	"errors"
	"runtime"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"rsc.io/qr"

	"github.com/waygu-music-plugin/netease/internal/client"
)

// loginState is a QR code login under way.
type loginState struct {
	open     bool
	gen      int // counts logins, to stop the polls of closed ones
	key      string
	code     *qr.Code
	status   int // a QR state, or 0 while the code loads
	scanner  string
	avatar   string
	err      string
	finished bool
}

// boot signs in with the session in the keychain, if any, then loads the
// home page for whoever is listening.
func (a *app) boot() {
	ctx := a.scope
	a.homeLoading = true
	post := a.scopedPost()
	go func() {
		var prof *netease.Profile
		expired := false
		if netease.RestoreSession() {
			p, err := netease.Account(ctx)
			switch {
			case err == nil && p == nil:
				expired = true
			case err == nil:
				prof = p
			}
		}
		post(func() {
			if expired {
				netease.ClearSession()
			}
			a.signedIn(prof)
		})
	}()
}

// signedIn shows what is personal to prof, or to nobody.
func (a *app) signedIn(prof *netease.Profile) {
	a.profile = prof
	defer publish(&a.accountRevision)
	defer publish(&a.pageRevision)
	defer publish(&a.likeRevision)
	a.mine, a.saved, a.recPlaylists, a.liked = nil, nil, nil, nil
	// Playback picks up where it was left, once the session that lets
	// the listener play their songs is back.
	a.restoreSession()
	a.likedPrograms, a.askedPrograms = nil, nil
	// What the listener may play, and follows, changed: load the pages
	// again.
	a.playlists = map[int64]*netease.Playlist{}
	a.plErr = map[int64]string{}
	a.artists, a.albums, a.users, a.podcasts = map[int64]*artistData{}, map[int64]*albumData{}, map[int64]*userData{}, map[int64]*podcastData{}
	a.podcastTab = &podcastTab{}
	a.searches = map[route]*searchData{}
	a.load(a.route)
	a.loadHome()
	if prof == nil {
		return
	}
	a.loadLiked(prof.UserID)
	a.loadMine(prof.UserID)
}

func (a *app) openLogin() {
	ctx := a.scope
	a.login = loginState{open: true, gen: a.login.gen + 1}
	a.loginSignal().Set(true)
	publish(&a.loginRevision)
	gen := a.login.gen
	post := a.scopedPost()
	go func() {
		key, err := netease.QRKey(ctx)
		var code *qr.Code
		if err == nil {
			code, err = qr.Encode(netease.LoginURL(key), qr.M)
		}
		post(func() {
			if gen != a.login.gen || !a.login.open {
				return
			}
			if err != nil {
				a.login.err = "无法获取二维码，请检查网络"
				publish(&a.loginRevision)
				return
			}
			a.login.key, a.login.code, a.login.status = key, code, netease.QRWaiting
			publish(&a.loginRevision)
			a.pollLogin(gen, key)
		})
	}()
}

// pollLogin asks every two seconds whether the code was scanned, until the
// login ends or the dialog closes.
func (a *app) pollLogin(gen int, key string) {
	ctx := a.scope
	post := a.scopedPost()
	go func() {
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			code, msg, name, avatar, err := netease.QRCheck(ctx, key)
			var prof *netease.Profile
			if code == netease.QRConfirmed {
				prof, _ = netease.Account(ctx)
			}
			done := make(chan bool, 1)
			post(func() {
				l := &a.login
				if gen != l.gen || !l.open {
					done <- true
					return
				}
				switch {
				case err != nil:
					// Try again: the network may come back.
				case code == netease.QRConfirmed:
					if saveErr := netease.SaveSession(); errors.Is(saveErr, errors.ErrUnsupported) {
						a.toast = "系统凭据库不可用，重启后需要重新登录"
					} else if saveErr != nil {
						a.toast = "无法保存登录状态，重启后需要重新登录"
					}
					l.status, l.finished = code, true
					a.signedIn(prof)
					if prof != nil {
						a.pickUp(prof.UserID)
					}
					a.closeLoginSoon(gen)
				case code == netease.QRExpired || code == netease.QRWaiting || code == netease.QRScanned:
					l.status = code
					if name != "" {
						l.scanner, l.avatar = name, avatar
					}
				default:
					l.err = msg
					if l.err == "" {
						l.err = "登录失败，请稍后再试"
					}
				}
				publish(&a.loginRevision)
				done <- l.status == netease.QRExpired || l.finished || l.err != ""
			})
			select {
			case <-ctx.Done():
				return
			case finished := <-done:
				if finished {
					return
				}
			}
		}
	}()
}

// closeLoginSoon closes the dialog a moment after it showed the welcome.
func (a *app) closeLoginSoon(gen int) {
	post := a.scopedPost()
	go func() {
		time.Sleep(1200 * time.Millisecond)
		post(func() {
			if gen == a.login.gen {
				a.login.open = false
				a.loginSignal().Set(false)
			}
		})
	}()
}

func (a *app) signOut() {
	ctx := a.scope
	a.login.gen++
	a.signedIn(nil)
	go netease.Logout(ctx)
}

// loginDialog shows the QR code to scan with the NetEase app on a phone.
func (a *app) loginDialog() {
	p := paletteFor(ui.Current().Theme())
	l := &a.login
	open := a.loginSignal()
	ui.Watch(open.Get, func(open, _ bool) { l.open = open })
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		dialogFrame(backdrop, panel, "login", p, 340, style.Padding(28, 28, 26, 28), style.Radius(22), style.Gap(6), style.Align(style.Center))
		ui.Dynamic(func() {
			revisionSignal(&a.loginRevision).Get()
			a.loginContents(l, p)
		})
	})
}

func (a *app) loginContents(l *loginState, p palette) {
	title, sub := "扫码登录", "打开网易云音乐 App，扫一扫登录"
	switch {
	case l.finished:
		title, sub = "登录成功", "欢迎回来，"+a.profileName()
	case l.err != "":
		sub = l.err
	case l.status == netease.QRScanned:
		title, sub = "扫描成功", "请在手机上确认登录"
	case l.status == netease.QRExpired:
		sub = "二维码已失效"
	}
	ui.Text(title).Style(style.FontSize(20), style.FontWeight(700))

	ui.Text(sub).Style(style.FontSize(13), style.TextColor(p.muted), style.TextAlign(style.Center), style.Margin(0, 0, 14, 0))

	ui.Box().Style(style.Width(212), style.Height(212), style.Radius(16), style.Background(style.RGB(255, 255, 255)), style.BorderWidth(1), style.BorderColor(p.hairline)).Children(func() {

		if l.code != nil {
			code := l.code
			opacity := float32(1)
			if l.status == netease.QRScanned || l.status == netease.QRExpired || l.finished || l.err != "" {
				opacity = 0.12
			}
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Opacity(opacity)).
				Draw(func(pt *ui.Painter, r ui.Rect) { drawQR(pt, r, code, 14) })
		} else if l.err == "" {
			// On white whatever the appearance, as the code is.
			s := shimmer{base: style.RGBA(0, 0, 0, 0.08), sheen: style.RGBA(0, 0, 0, 0.03)}.in()
			qrSkeleton(s, 14).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
		}
		ui.Column().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Align(style.Center), style.Justify(style.Center), style.Gap(10)).Children(func() {

			switch {
			case l.finished || l.status == netease.QRScanned:
				if l.avatar != "" {
					a.avatar(l.avatar, 72, style.Transparent)
				}
				if l.scanner != "" {
					ui.Text(l.scanner).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(style.Hex("#1d1d1f")))
				}
			case l.status == netease.QRExpired || l.err != "":

				pillButton(iconRepeat, "刷新二维码", p.accent, p.onAccent).OnClick(func() {
					a.openLogin()
				})
			}
		})
	})

	ui.Text("登录后，每日推荐与歌单将根据你的口味生成").Style(style.FontSize(11.5), style.TextColor(p.faint), style.Margin(16, 0, 0, 0))

}

// drawQR draws a QR code in r, as crisp squares on white, inside a quiet
// zone of pad.
func drawQR(p *ui.Painter, r ui.Rect, code *qr.Code, pad float32) {
	n := code.Size
	cell := (min(r.W, r.H) - 2*pad) / float32(n)
	x0 := r.X + (r.W-cell*float32(n))/2
	y0 := r.Y + (r.H-cell*float32(n))/2
	ink := style.Hex("#141416")
	for y := range n {
		for x := range n {
			if code.Black(x, y) {
				// A hair larger, so neighbors join without seams.
				p.Fill(ui.Rect{X: x0 + float32(x)*cell, Y: y0 + float32(y)*cell, W: cell + 0.3, H: cell + 0.3}, ink, 0)
			}
		}
	}
}

func (a *app) profileName() string {
	if a.profile == nil {
		return ""
	}
	return a.profile.Nickname
}

// accountRow sits at the foot of the sidebar: who is signed in, with a
// dropdown to open their page or the settings or sign out, or a way to
// sign in.
func (a *app) accountRow() {
	p := a.pal
	b := ui.ButtonBase().Key("account").Style(style.Height(40), style.Padding(0, 8, 0, 8), style.Gap(10), style.Radius(10), style.Align(style.Center), style.Justify(style.Start)).FocusRing(false)

	open := a.accountMenuSignal()
	b.Style(style.Checked(style.Background(p.hover)), style.Hover(style.Background(p.hover)))
	b.Expanded(open).Checked(open)

	if a.profile == nil {
		b.Label("登录").Children(func() {

			ui.Box().Style(style.Width(26), style.Height(26), style.Radius(13), style.Background(p.press), style.Align(style.Center), style.Justify(style.Center)).Children(func() {

				ui.Icon(iconUser).Style(style.Width(14), style.Height(14), style.TextColor(p.muted))
			})

			ui.Text("登录网易云音乐").Style(style.FontSize(13), style.FontWeight(500), style.TextColor(p.muted), style.Grow(1), style.Shrink(1), style.MinWidth(0))

			ui.Icon(iconUpDown).Style(style.Width(13), style.Height(13), style.TextColor(p.faint))
		})
		b.OnClick(func() {
			a.setAccountMenuOpen(!open.Get())
		})
		a.accountMenu(b)
		return
	}
	prof := a.profile
	b.Label(prof.Nickname).Children(func() {
		a.avatar(prof.AvatarURL, 26, p.press)
		ui.Text(prof.Nickname).Style(style.FontSize(13), style.FontWeight(600), style.SingleLine(true), style.Grow(1), style.Shrink(1), style.MinWidth(0))

		ui.Icon(iconUpDown).Style(style.Width(13), style.Height(13), style.TextColor(p.faint))
	})

	b.OnClick(func() {
		a.setAccountMenuOpen(!open.Get())
	})
	a.accountMenu(b)
}

// accountMenu drops up from the account row, as wide as it, in the colors
// of the volume popover: the listener's own page and the settings, then
// signing out.
func (a *app) accountMenu(row ui.Element) {
	pop := popoverColors(a.pal.dark)

	open := a.accountMenuSignal()
	ui.Watch(open.Get, func(open, _ bool) { a.accountOpen = open })
	ui.PopoverBase(row, open, func(panel ui.Element) {
		panel.Key("account-menu").Style(style.Padding(5), style.Gap(1), style.Radius(12), style.Background(pop.fill),
			style.BorderWidth(.5), style.BorderColor(pop.edge), style.Shadow(style.BoxShadow{Y: 8, Blur: 24, Spread: -4, Color: style.RGBA(0, 0, 0, .2)}),
			style.Enter(style.Scale(.96), style.Y(4)), style.Exit(style.Scale(.98)), ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true})).
			Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label("账户")
		if w := row.Bounds().W; w > 0 {

			panel.Style(style.Width(w))
		}
		shortcut := "Ctrl+,"
		if runtime.GOOS == "darwin" {
			shortcut = "⌘,"
		}

		if a.profile != nil {

			a.menuItem(iconUser, "我的主页", "").AutoFocus().OnClick(func() {
				a.setAccountMenuOpen(false)
				a.open(route{page: pageUser, id: a.profile.UserID})
			})
			a.menuItem(iconSettings, "设置…", shortcut).OnClick(func() {
				a.setAccountMenuOpen(false)
				a.openSettings()
			})

			ui.Box().Style(style.Height(0.5), style.Margin(4, 8), style.Background(pop.edge))
			a.menuItem(iconSignOut, "退出登录", "").OnClick(func() {
				a.setAccountMenuOpen(false)
				a.signOut()
			})
		} else {
			a.menuItem(iconSettings, "设置…", shortcut).AutoFocus().OnClick(func() {
				a.setAccountMenuOpen(false)
				a.openSettings()
			})

			ui.Box().Style(style.Height(0.5), style.Margin(4, 8), style.Background(pop.edge))
			a.menuItem(iconUser, "登录网易云音乐…", "").OnClick(func() {
				a.setAccountMenuOpen(false)
				a.openLogin()
			})
		}
	}, ui.Placement{Side: ui.SideTop, Align: style.Start, Offset: 6})

}

// menuItem is an item of a dropdown: an icon, its label, and the shortcut
// that does the same, if any.
func (a *app) menuItem(icon *ui.SVG, label, shortcut string) ui.Element {
	p := a.pal
	b := ui.ButtonBase().Key(label).Role(ui.RoleMenuItem).Label(label).Style(style.Height(30), style.Padding(0, 8, 0, 8), style.Gap(9), style.Radius(7), style.Align(style.Center), style.Justify(style.Start)).FocusRing(false)

	b.Style(style.Hover(style.Background(p.press)), style.FocusVisible(style.Background(p.press)))
	b.Children(func() {

		ui.Icon(icon).Style(style.Width(15), style.Height(15), style.TextColor(p.muted))
		ui.Text(label).Style(style.FontSize(13), style.Grow(1))
		if shortcut != "" {

			ui.Text(shortcut).Style(style.FontSize(12), style.TextColor(p.faint))
		}
	})
	return b
}

// myPlaylists lists the listener's playlists under a header that opens
// and closes them: those they made, if mine, with a button to make one
// and a menu to rename them, or else with a menu to unsave them.
func (a *app) myPlaylists(title string, lists []netease.Playlist, mine bool, collapsed *bool) {
	if len(lists) == 0 {
		return
	}
	p := a.pal
	closed := ui.NewSignal(*collapsed)
	ui.Row().Key(title).Style(style.Align(style.Center), style.Margin(18, 4, 6, 6)).Children(func() {
		b := ui.ButtonBase().Key("toggle").Style(style.Grow(1), style.Height(26), style.Padding(0, 4, 0, 4), style.Gap(6), style.Radius(6), style.Align(style.Center), style.Justify(style.Start)).Role(ui.RoleDisclosure).Label(title)

		b.OnClick(func() {
			*collapsed = !*collapsed
			closed.Set(*collapsed)
		})
		b.Expanded(func() bool { return !closed.Get() })

		b.Style(style.Hover(style.Background(p.hover)))
		b.Children(func() {

			ui.Text(title).Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(p.faint), style.Grow(1))
			ui.Show(closed, func() {
				ui.Icon(iconForward).Style(style.Width(12), style.Height(12), style.TextColor(p.faint))
			}, func() {
				ui.Icon(iconDown).Style(style.Width(12), style.Height(12), style.TextColor(p.faint))
			})
		})

		if mine {
			iconButton(iconPlus, 13, p.faint, "新建歌单").Style(style.Width(26), style.Height(26), style.Radius(6)).OnClick(func() {
				a.newPlaylist(nil)
			})
		}
	})
	ui.Show(func() bool { return !closed.Get() }, func() {
		for i := range lists {
			pl := &lists[i]
			selected := func() bool {
				revisionSignal(&a.navigationRevision).Get()
				return a.route.page == pagePlaylist && a.route.id == pl.ID && !a.nowPlayingSignal().Get()
			}
			b := ui.ButtonBase().Key(pl.ID).Style(style.Height(34), style.Padding(0, 8, 0, 8), style.Gap(10), style.Radius(8), style.Align(style.Center), style.Justify(style.Start)).FocusRing(false).Label(pl.Name)

			b.Style(style.Background(func() style.Color {
				if selected() {
					return p.press
				}
				return style.Transparent
			}), style.Hover(style.Background(p.hover)))
			b.Children(func() {
				a.cover(pl.Cover(), 80, 22, 5)
				ui.Text(pl.Name).Style(style.FontSize(13), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			})
			switch {
			case mine && pl.SpecialType != 5:
				b.ContextMenu(func(m *ui.Menu) {
					m.Item("重命名…").OnClick(func() {
						a.startRename(pl)
					})
					m.Separator()
					m.Item("删除歌单…").OnClick(func() {
						a.confirmDelete(pl)
					})
				})
			case !mine:
				b.ContextMenu(func(m *ui.Menu) {
					m.Item("取消收藏").OnClick(func() {
						a.toggleSaved(*pl)
					})
				})
			}
			b.OnClick(func() {
				a.open(route{page: pagePlaylist, id: pl.ID})
			})
		}
	})
}

func (a *app) loginSignal() *ui.Signal[bool] {
	if a.loginViewOpen == nil {
		a.loginViewOpen = ui.NewSignal(a.login.open)
	}
	return a.loginViewOpen
}

func (a *app) accountMenuSignal() *ui.Signal[bool] {
	if a.accountMenuOpen == nil {
		a.accountMenuOpen = ui.NewSignal(a.accountOpen)
	}
	return a.accountMenuOpen
}

func (a *app) setAccountMenuOpen(open bool) {
	a.accountOpen = open
	a.accountMenuSignal().Set(open)
}

func dialogFrame(backdrop, panel ui.Element, key string, p palette, width float32, attrs ...style.Attr) {
	backdrop.Style(style.Background(style.RGBA(0, 0, 0, .35)))
	panel.Key(key).Style(style.Width(width), style.Background(p.bg),
		style.BorderWidth(1), style.BorderColor(p.hairline), style.Shadow(style.BoxShadow{Y: 24, Blur: 60, Spread: -12, Color: style.RGBA(0, 0, 0, .4)}),
		style.Enter(style.Scale(.94)), style.Exit(style.Scale(.96)), ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true})).Style(attrs...)
}
