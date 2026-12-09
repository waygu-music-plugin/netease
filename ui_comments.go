package netease

import (
	"fmt"
	"github.com/waygu-music-plugin/sdk/pluginapi"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/waygu-music-plugin/netease/internal/client"
)

// These load a page of a thread's comments, and like a comment or unlike
// it, with NetEase; tests replace them.
var (
	threadComments = netease.ThreadComments
	likeComment    = netease.LikeComment
)

// commentState is the comments of the song or episode Now Playing shows:
// the hot ones, and the latest, loaded a page at a time as they scroll.
type commentState struct {
	track   int64
	thread  string // whose comments they are, as NetEase names it
	hot     []netease.Comment
	latest  []netease.Comment
	total   int
	more    bool
	loaded  bool
	loading bool
	err     string
	scroll  *ui.ScrollState
	change  *ui.Signal[uint64]
}

// commentPage is how many comments a page loads.
const commentPage = 30

// commentsFor makes the comments those of tr, loading their first page
// once it changed: Now Playing does it as it shows, for the count on the
// pane's tab.
func (a *app) commentsFor(tr *netease.Track) *commentState {
	cs := &a.comments
	if cs.track != tr.ID {
		if cs.loaded {
			a.tabCount.n = cs.total
		}
		thread := netease.TrackThread(tr)
		*cs = commentState{track: tr.ID, thread: thread, scroll: ui.NewScrollState(), change: cs.change}
		a.loadComments()
	}
	return cs
}

// loadComments loads the next page of comments.
func (a *app) loadComments() {
	ctx := a.scope
	cs := &a.comments
	if cs.loading {
		return
	}
	thread, offset := cs.thread, len(cs.latest)
	load := threadComments
	cs.loading, cs.err = true, ""
	publish(&cs.change)
	post := a.scopedPost()
	go func() {
		page, err := load(ctx, thread, offset, commentPage)
		post(func() {
			if cs.thread != thread {
				return
			}
			defer publish(&cs.change)
			cs.loading = false
			if err != nil {
				cs.err = "评论加载失败"
				return
			}
			cs.loaded = true
			if offset == 0 {
				cs.hot = page.Hot
			}
			// New comments shift the pages: those already shown come again.
			seen := make(map[int64]bool, len(cs.latest))
			for _, cm := range cs.latest {
				seen[cm.ID] = true
			}
			for _, cm := range page.Latest {
				if !seen[cm.ID] {
					cs.latest = append(cs.latest, cm)
				}
			}
			cs.total, cs.more = page.Total, page.More && len(page.Latest) > 0
		})
	}()
}

// commentsTab names the comments' pane, with how many there are.
func (a *app) commentsTab() string {
	if n := a.commentCount(); n > 0 {
		return "评论 " + count(n)
	}
	return "评论"
}

// commentCount is the count the comments' tab shows: the last song's
// while the next one's loads, so that it rolls from one to the other.
func (a *app) commentCount() int {
	revisionSignal(&a.comments.change).Get()
	switch cs := &a.comments; {
	case cs.loaded:
		a.tabCount.n = cs.total
		return cs.total
	case cs.err != "":
		return 0
	}
	return a.tabCount.n
}

// rollState is a count as it rolls from one value to another.
type rollState struct{ n int }

const rollLine = 16

func rollCount(countValue func() int, fg func() style.Color) {
	type digit struct {
		at   int
		text rune
	}
	digits := ui.NewMemoFunc(func() []rune {
		n := countValue()
		if n <= 0 {
			return nil
		}
		return []rune(" " + count(n))
	}, slices.Equal[[]rune])
	ui.Row().Style(style.Overflow(style.ClipY)).Children(func() {
		items := func() []digit {
			chars := digits.Get()
			out := make([]digit, len(chars))
			for i, ch := range chars {
				out[i] = digit{len(chars) - 1 - i, ch}
			}
			return out
		}
		ui.For(items, func(d digit) int { return d.at }, func(d digit) {
			ui.DynamicOn(func() rune {
				chars := digits.Get()
				i := len(chars) - d.at - 1
				if i < 0 {
					return ' '
				}
				return chars[i]
			}, func(ch rune) {
				roll := ui.Animation{Spring: ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: .15}, Delay: time.Duration(d.at) * 30 * time.Millisecond}
				ui.Text(string(ch)).Style(style.FontSize(13), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(fg),
					ui.Animate(&ui.Transition{Animation: roll, Pose: true}), style.Enter(style.Y(rollLine)), style.Exit(style.Y(-rollLine)))
			})
		})
	})
}

// count formats a count as people in China read it, to a tenth of a 万.
func count(n int) string {
	if n >= 1e4 && n < 1e6 {
		return fmt.Sprintf("%.1f万", float64(n)/1e4)
	}
	return plays(float64(n))
}

type commentKey struct {
	hot bool
	id  int64
}

// commentsPane lists the comments of tr: the hot ones, then the latest,
// which load on as they scroll into view.
func (a *app) commentsPane(tr *netease.Track) {
	cs := a.commentsFor(tr)
	if cs.scroll == nil {
		cs.scroll = ui.NewScrollState()
	}
	ui.Dynamic(func() {
		revisionSignal(&cs.change).Get()
		a.renderComments(cs)
	})
}

func (a *app) renderComments(cs *commentState) {
	c := ui.Current()
	if len(cs.hot) == 0 && len(cs.latest) == 0 {
		if cs.loading || !cs.loaded && cs.err == "" {
			ui.Column().Style(style.Grow(1), style.Padding(4, 8, 0, 0), style.Gap(2)).Children(func() {
				s := npShimmer()
				s.text(13, 1.3).Style(style.Width(56), style.Margin(18, 12, 6, 12))
				commentSkeleton(s, 6)
			})
			return
		}
		ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(14)).Children(func() {
			switch {
			case cs.err != "":
				ui.Text(cs.err).Style(style.FontSize(15), style.TextColor(white.Alpha(0.5)))

				pillButton(iconComment, "重试", white.Alpha(0.14), white).OnClick(func() {
					a.loadComments()
				})
			default:
				ui.Icon(iconComment).Style(style.Width(40), style.Height(40), style.TextColor(white.Alpha(0.3)))
				ui.Text("还没有评论，快来抢沙发").Style(style.FontSize(17), style.FontWeight(600), style.TextColor(white.Alpha(0.45)))
			}
		})
		return
	}
	now := c.Now()
	scroll := ui.ScrollView().Key("comments").Style(style.Grow(1), style.Padding(4, 8, 48, 0)).TrackScroll(cs.scroll)
	scroll.Children(func() {
		ui.Column().Style(style.Gap(2)).Children(func() {
			if len(cs.hot) > 0 {
				commentHeading("精彩评论")
				for i := range cs.hot {

					a.commentRow(&cs.hot[i], now)
				}
			}
			commentHeading("最新评论 " + count(cs.total))
			for i := range cs.latest {

				a.commentRow(&cs.latest[i], now)
			}
			if cs.loading {

				commentSkeleton(npShimmer(), 2)
			}
			ui.Row().Key("foot").Style(style.Height(56), style.Align(style.Center), style.Justify(style.Center)).Children(func() {

				switch {
				case cs.loading:
				case cs.err != "":
					retry := ui.ButtonBase().Key("retry").Style(style.Padding(6, 14), style.Radius(999), style.Background(white.Alpha(0.1))).Label("重试")
					retry.Children(func() {
						ui.Text("加载失败，点按重试").Style(style.FontSize(12.5), style.TextColor(white.Alpha(0.7)))
					})
					retry.OnClick(func() {
						a.loadComments()
					})
				case !cs.more:
					ui.Text("没有更多评论了").Style(style.FontSize(12), style.TextColor(white.Alpha(0.35)))
				}
			})

		})
	})
	nearEnd := func() bool { return cs.scroll.MaxY()-cs.scroll.Y() < c.Size().Get().Height }
	next := func() {
		if nearEnd() && cs.more && !cs.loading && cs.err == "" {
			a.loadComments()
		}
	}
	ui.Watch(nearEnd, func(near, _ bool) {
		if near {
			next()
		}
	})
	ui.Current().After(0, next)
}

func commentHeading(title string) {
	ui.Text(title).Style(style.FontSize(13), style.FontWeight(700), style.TextColor(white.Alpha(0.55)), style.LetterSpacing(0.2), style.Padding(18, 12, 6, 12))
}

// commentRow is a comment: who wrote it, what, and what it replies to,
// when, from where, and how many liked it, with a thumb to like it too.
func (a *app) commentRow(cm *netease.Comment, now time.Time) {
	ui.Row().Style(style.Padding(12), style.Gap(12), style.Radius(12), style.Align(style.Start)).Children(func() {
		a.avatar(cm.User.AvatarURL, 34, white.Alpha(0.1))
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(6)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text(cm.User.Nickname).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(white.Alpha(0.6)), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				ui.Spacer()

				a.commentLike(cm)

			})
			ui.Text(cm.Content).Style(style.FontSize(15), style.LineHeight(1.55), style.TextColor(white.Alpha(0.92)))

			if len(cm.BeReplied) > 0 {
				r := cm.BeReplied[0]
				ui.Box().Style(style.Padding(8, 12), style.Radius(10), style.Background(white.Alpha(0.07))).Children(func() {
					ui.RichText(func() {
						ui.Text("@"+r.User.Nickname+"：").Style(style.TextColor(white.Alpha(0.75)), style.FontWeight(600))
						ui.Text(r.Content).Style(style.TextColor(white.Alpha(0.6)))
					}).Style(style.FontSize(13), style.LineHeight(1.5), style.MaxLines(3))
				})
			}
			meta := commentTime(time.UnixMilli(cm.Time), now)
			if loc := cm.IPLocation.Location; loc != "" {
				meta += " · " + loc
			}
			ui.Text(meta).Style(style.FontSize(11.5), style.TextColor(white.Alpha(0.38)))
		})
	})
}

// commentLike is a comment's thumb, with how many liked it, which likes it
// or unlikes it: in red once liked.
func (a *app) commentLike(cm *netease.Comment) {
	label, fg := "赞", white.Alpha(0.42)
	if cm.Liked {
		label, fg = "取消赞", a.pal.accent
	}
	b := ui.ButtonBase().Style(style.Gap(4), style.Padding(3, 6), style.Margin(-3, -6), style.Radius(999), style.Align(style.Center)).FocusRing(false).Label(label)

	b.Style(style.TextColor(fg))
	if !cm.Liked {
		b.Style(style.Hover(style.TextColor(white.Alpha(.75))), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true}))
	}
	b.Children(func() {
		icon := iconThumb
		if cm.Liked {
			icon = iconThumbFill
		}
		ui.Icon(icon).Style(style.Width(13), style.Height(13))

		if cm.LikedCount > 0 {
			ui.Text(count(cm.LikedCount)).Style(style.FontSize(12), style.FontFeatures("tnum"))
		}
	})
	b.OnClick(func() {
		a.toggleCommentLike(cm.ID)
	})
}

// toggleCommentLike likes a comment, or unlikes it, at once in the app and
// then with NetEase, which may refuse: it goes back then. Signed out, it
// asks the listener to sign in.
func (a *app) toggleCommentLike(id int64) {
	ctx := a.scope
	if a.profile == nil {
		a.openLogin()
		return
	}
	cs := &a.comments
	thread, like := cs.thread, true
	if cm := cs.find(id); cm != nil {
		like = !cm.Liked
	}
	cs.setLiked(id, like)
	publish(&cs.change)
	post := a.scopedPost()
	go func() {
		err := likeComment(ctx, thread, id, like)
		post(func() {
			if err != nil && cs.thread == thread {
				cs.setLiked(id, !like)
				publish(&cs.change)
				a.toast = "操作失败，请稍后再试"
			}
		})
	}()
}

// find returns the comment id, hot or latest, or nil.
func (cs *commentState) find(id int64) *netease.Comment {
	for _, list := range [][]netease.Comment{cs.hot, cs.latest} {
		for i := range list {
			if list[i].ID == id {
				return &list[i]
			}
		}
	}
	return nil
}

// setLiked marks the comment id liked, or not, counting the listener in or
// out, both where it is hot and where it is latest.
func (cs *commentState) setLiked(id int64, like bool) {
	for _, list := range [][]netease.Comment{cs.hot, cs.latest} {
		for i := range list {
			if cm := &list[i]; cm.ID == id && cm.Liked != like {
				cm.Liked = like
				if like {
					cm.LikedCount++
				} else {
					cm.LikedCount = max(cm.LikedCount-1, 0)
				}
			}
		}
	}
}

// avatar shows a listener's picture, round, over empty while it loads.
func (a *app) avatar(url string, size float32, empty style.Color) {
	box := ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(size/2), style.Background(empty))
	box.Children(func() { artImage(pluginapi.ArtworkView(a.host, url, int(size*2), box), size/2) })
}

// commentTime says when a comment was written, as NetEase does: in
// minutes or hours while recent, then by the day.
func commentTime(t, now time.Time) string {
	d := now.Sub(t)
	y1, m1, d1 := t.Date()
	y2, m2, d2 := now.Date()
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d分钟前", int(d/time.Minute))
	case y1 == y2 && m1 == m2 && d1 == d2:
		return t.Format("15:04")
	case now.AddDate(0, 0, -1).Format("20060102") == t.Format("20060102"):
		return "昨天 " + t.Format("15:04")
	case y1 == y2:
		return fmt.Sprintf("%d月%d日", m1, d1)
	default:
		return fmt.Sprintf("%d年%d月%d日", y1, m1, d1)
	}
}
