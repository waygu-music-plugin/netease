package netease

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/waygu-music-plugin/netease/internal/client"
)

// likes are the songs and episodes the listener likes, which hearts show
// filled.

// These like or unlike a song or an episode with NetEase, and ask which
// episodes the listener likes; tests replace them.
var (
	likeSong      = netease.Like
	likeProgram   = netease.LikeProgram
	programsLiked = netease.ProgramsLiked
)

// loadLiked loads the listener's liked songs.
func (a *app) loadLiked(uid int64) {
	ctx := a.scope
	post := a.scopedPost()
	go func() {
		ids, err := netease.LikedIDs(ctx, uid)
		post(func() {
			if err != nil || a.profile == nil || a.profile.UserID != uid {
				return
			}
			a.liked = make(map[int64]bool, len(ids))
			for _, id := range ids {
				a.liked[id] = true
			}
		})
	}()
}

// toggleLike likes a song or an episode, or unlikes it, at once in the app
// and then with NetEase, which may refuse: the heart goes back then. Signed
// out, it asks the listener to sign in.
func (a *app) toggleLike(tr *netease.Track) {
	ctx := a.scope
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	if tr.ProgramID != 0 {
		a.toggleProgramLike(tr.ProgramID)
		return
	}
	if a.liked == nil {
		a.liked = map[int64]bool{}
	}
	id, like := tr.ID, !a.liked[tr.ID]
	a.setLiked(id, like)
	post := a.scopedPost()
	update := likeSong
	go func() {
		err := update(ctx, id, like)
		post(func() {
			if err != nil {
				a.setLiked(id, !like)
				a.toast = "操作失败，请稍后再试"
				return
			}
			// The liked songs' playlist changed: load it anew when shown.
			for _, pl := range a.mine {
				if pl.SpecialType == 5 {
					delete(a.playlists, pl.ID)
					if a.route.page == pagePlaylist && a.route.id == pl.ID {
						a.loadPlaylist(pl.ID, false)
					}
				}
			}
		})
	}()
}

func (a *app) toggleProgramLike(id int64) {
	ctx := a.scope
	like := !a.likedPrograms[id]
	a.setProgramLiked(id, like)
	post := a.scopedPost()
	update := likeProgram
	go func() {
		err := update(ctx, id, like)
		post(func() {
			if err != nil {
				a.setProgramLiked(id, !like)
				a.toast = "操作失败，请稍后再试"
			}
		})
	}()
}

// isLiked reports whether the listener likes tr, a song or an episode.
func (a *app) isLiked(tr *netease.Track) bool {
	if tr.ProgramID != 0 {
		return a.likedPrograms[tr.ProgramID]
	}
	return a.liked[tr.ID]
}

// likeCurrent likes the song or episode playing, or unlikes it, from the
// keyboard (⌘D), which shows no heart: a toast says which it did.
func (a *app) likeCurrent() {
	tr := a.pl.Current()
	if tr == nil {
		return
	}
	a.toggleLike(tr)
	switch {
	case a.profile == nil:
		return // asked to sign in
	case !a.isLiked(tr):
		a.toast = "已取消喜欢"
	case tr.ProgramID != 0:
		a.toast = "已喜欢这期节目"
	default:
		a.toast = "已添加到我喜欢的音乐"
	}
}

func (a *app) setLiked(id int64, like bool) {
	defer publish(&a.likeRevision)
	if like {
		a.liked[id] = true
	} else {
		delete(a.liked, id)
	}
}

// setProgramLiked says the listener likes an episode, or doesn't, over
// what NetEase may still answer of it.
func (a *app) setProgramLiked(id int64, like bool) {
	defer publish(&a.likeRevision)
	if a.likedPrograms == nil {
		a.likedPrograms = map[int64]bool{}
	}
	a.likedPrograms[id] = like
	delete(a.askedPrograms, id)
}

// askProgramLikes asks NetEase whether the listener likes the episodes
// ids, those not asked about yet: NetEase lists no episodes they like.
// An episode it doesn't answer of shows not liked, and isn't asked again.
func (a *app) askProgramLikes(ids []int64) {
	ctx := a.scope
	if a.profile == nil {
		return
	}
	var ask []int64
	for _, id := range ids {
		if _, known := a.likedPrograms[id]; !known && !a.askedPrograms[id] {
			ask = append(ask, id)
		}
	}
	if len(ask) == 0 {
		return
	}
	if a.askedPrograms == nil {
		a.askedPrograms = map[int64]bool{}
	}
	for _, id := range ask {
		a.askedPrograms[id] = true
	}
	uid := a.profile.UserID
	post := a.scopedPost()
	load := programsLiked
	go func() {
		liked, _ := load(ctx, ask)
		post(func() { a.programLikesAnswered(uid, ask, liked) })
	}()
}

// programLikesAnswered takes NetEase's answer of whether uid likes the
// episodes asked about.
func (a *app) programLikesAnswered(uid int64, asked []int64, liked map[int64]bool) {
	if a.profile == nil || a.profile.UserID != uid {
		return
	}
	for _, id := range asked {
		// A heart clicked meanwhile knows better.
		if a.askedPrograms[id] {
			a.setProgramLiked(id, liked[id])
		}
	}
}

// likeButton is a heart that likes tr: filled in red once liked. Liking
// pops it in on a spring while a ring swells around it and confetti flies
// out; unliking lets it give a little.
func (h *app) likeButton(tr *netease.Track, size float32, color s.Color) ui.Element {
	c := ui.Current()
	if tr.ProgramID != 0 {
		h.askProgramLikes([]int64{tr.ProgramID})
	}
	wrap := ui.Box().Style(s.Align(s.Center), s.Justify(s.Center))
	state := func() bool {
		revisionSignal(&h.likeRevision).Get()
		return h.isLiked(tr)
	}
	liked := ui.NewSignal(state())
	ui.Watch(revisionSignal(&h.likeRevision).Get, func(_, _ uint64) { liked.Set(state()) })
	scale := ui.NewAnimated(1, ui.Animation{Spring: ui.SpringOptions{Duration: 550 * time.Millisecond, Bounce: .55}})
	burst := time.Time{}
	wrap.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if !burst.IsZero() && drawBurst(p, r, size, p.Now().Sub(burst), h.pal.accent) {
			p.RepaintNext()
		}
	})
	wrap.Children(func() {
		ui.DynamicOn(liked.Get, func(liked bool) {
			icon, label, tint := iconHeart, "喜欢", color
			if liked {
				icon, label, tint = iconHeartFill, "取消喜欢", h.pal.like
			}
			iconButton(icon, size, tint, label).Style(s.Scale(scale.Get)).OnClick(func() {
				pressed := !liked
				if h.profile == nil {
					h.toggleLike(tr)
					return
				}
				if pressed {
					scale.Jump(.2)
					burst = c.Now()
					wrap.Repaint()
				} else {
					scale.Jump(.8)
				}
				scale.Set(1)
				h.toggleLike(tr)
			})
		})
	})
	return wrap
}

// burstColors are the confetti's colors, around the heart's red.
var burstColors = []s.Color{
	s.Hex("#ff4d6d"), s.Hex("#ff9f1c"), s.Hex("#ffd166"),
	s.Hex("#c77dff"), s.Hex("#4cc9f0"), s.Hex("#ff70a6"),
}

const burstTime = 750 * time.Millisecond

// drawBurst draws the burst of a heart of size in r, at elapsed since the
// like, and reports whether it goes on.
func drawBurst(p *ui.Painter, r ui.Rect, size float32, elapsed time.Duration, accent s.Color) bool {
	t := float32(elapsed) / float32(burstTime)
	if t >= 1 || t < 0 {
		return false
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	out := func(x float32) float32 { return 1 - (1-x)*(1-x)*(1-x) } // ease out

	// The ring swells from the heart and thins away, in the first half.
	if rt := t * 2; rt < 1 {
		radius := size * (0.35 + 0.65*out(rt))
		width := size * 0.22 * (1 - rt)
		ring := (&ui.Path{}).Circle(cx, cy, radius)
		p.StrokePath(ring, width, accent.Alpha(0.9*(1-rt)))
	}

	// Two rings of confetti fly out, slowing, shrinking and fading; the
	// inner one a little behind and turned, as if thrown at once.
	for ring := range 2 {
		lag := float32(ring) * 0.08
		pt := (t - 0.12 - lag) / (0.88 - lag)
		if pt <= 0 {
			continue
		}
		pt = min(pt, 1)
		const n = 7
		dist := size * (0.55 + (1.15-0.25*float32(ring))*out(pt))
		dot := size * (0.16 - 0.04*float32(ring)) * (1 - pt*pt)
		alpha := 1 - pt*pt
		for i := range n {
			angle := (float64(i)/n + float64(ring)*0.5/n - 0.25) * 2 * math.Pi
			x := cx + dist*float32(math.Cos(angle))
			y := cy + dist*float32(math.Sin(angle))
			color := burstColors[(i+ring*3)%len(burstColors)].Alpha(alpha)
			p.Fill(ui.Rect{X: x - dot, Y: y - dot, W: 2 * dot, H: 2 * dot}, color, dot)
		}
	}
	return true
}
