package netease

import (
	"fmt"
	cover "github.com/waygu-music-plugin/sdk/pluginapi/artwork"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/waygu-music-plugin/netease/internal/client"
	"github.com/waygu-music-plugin/sdk/pluginapi"
)

// dailyArt is the cover of the day's songs: their first cover, blurred,
// with the date set large over it.
func (a *app) dailyArt(now time.Time, size float32) {
	radius := size * 0.07

	box := ui.Box().Style(style.Width(size), style.Height(size), style.Radius(radius), style.Background(style.Hex("#3a3a40")), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: a.pal.cardShade}))
	art := func() artwork { return nil }
	if len(a.daily) > 0 {
		art = pluginapi.DecodedArtworkView(a.host, a.daily[0].Album.PicURL, 600, true, box)
	}
	box.Children(func() {
		artImage(func() *ui.Bitmap { return backdrop(art()) }, radius)
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(radius), ui.GradientFill(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: style.RGBA(0, 0, 0, 0), At: 0.35},
			{Color: style.RGBA(0, 0, 0, 0.4), At: 1},
		}}))
		ui.Column().Style(style.Position(style.Absolute), style.Left(size*0.09), style.Bottom(size*0.08), style.TextColor(white)).Children(func() {
			ui.Textf("%d", now.Day()).Style(style.FontSize(size*0.44), style.FontWeight(300), style.LetterSpacing(-size*0.02), style.FontFeatures("tnum"), style.LineHeight(1))
			ui.Textf("%d月 · %s", now.Month(), weekday(now)).Style(style.FontSize(max(11, size*0.075)), style.FontWeight(600), style.TextColor(white.Alpha(0.85)))
		})
	})
}

// dailyCard leads the home page: the day's songs, in the colors of their
// first cover, the day's date set huge and faint behind them. The first
// cover is a sleeve with its record peeking out, the next two behind it;
// on wide pages the first picks are listed between. Under the pointer the
// covers fan and the record slides out, turning; while the day's songs
// play it turns on, and grooves ripple out from it across the card.
func (a *app) dailyCard(now time.Time) {
	c := ui.Current()
	songs := a.daily
	if len(songs) == 0 {
		return
	}

	inner := func() float32 { return c.Size().Get().Width - sidebarWidth - 2*pagePad }
	still := c.Preferences().ReduceMotion
	card := ui.ButtonBase().Key("daily").Style(style.Height(dailyHeight), style.Radius(dailyRadius), style.TextColor(white)).FocusRing(false).Label("每日推荐")
	art := pluginapi.DecodedArtworkView(a.host, songs[0].Album.PicURL, 600, true, card)
	hover := hoverState(card)
	ours := func() bool { ok, _ := a.dailyPlaying(); return ok }
	playing := func() bool { _, active := a.dailyPlaying(); return active }
	fade := ui.Animation{Duration: 600 * time.Millisecond}
	deep := ui.AnimateColorTo(func() style.Color { d, _, _ := dailyColors(art()); return d }, fade)
	rich := ui.AnimateColorTo(func() style.Color { _, r, _ := dailyColors(art()); return r }, fade)
	glow := ui.AnimateColorTo(func() style.Color { _, _, g := dailyColors(art()); return g }, fade)
	lift := ui.AnimateTo(func() float32 { return b2f(hover.Get()) }, ui.Snappy)
	card.Style(style.Background(deep.Get), style.Dynamic(func() style.Attr {
		y := lift.Get()
		return style.Shadow(style.BoxShadow{Y: 14 + 8*y, Blur: 34 + 12*y, Spread: -14, Color: a.pal.cardShade})
	}))
	sweep := ui.NewAnimated(0, ui.Animation{Duration: 1100 * time.Millisecond, Ease: ui.EaseInOut})
	ui.Watch(hover.Get, func(in, _ bool) {
		if in && !still {
			sweep.Set(1)
		} else {
			sweep.Jump(0)
		}
	})
	out := ui.AnimateTo(func() float32 {
		if ours() {
			return 1
		}
		if hover.Get() {
			return .6
		}
		return 0
	}, ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond, Bounce: .25}})
	turn := func() float64 {
		if still {
			return 0
		}
		if playing() {
			return 1
		}
		if hover.Get() {
			return .12
		}
		return 0
	}
	card.Children(func() {
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
			spin := &a.dailySpin

			if spin.step(p.Now(), turn()) {
				p.AnimationFrameRate(dailyRate)
			}
			// Where the record turns: at the right, in its sleeve's stack.
			cx := r.X + r.W - dailyPadX - 120
			if inner() >= 620 {
				cx = r.X + r.W - dailyPadX - stackWidth + sleeveLeft + sleeveSize/2 + recordOut(out.Get())
			}
			drawDailyBackdrop(p, r, backdrop(art()), deep.Get(), rich.Get(), glow.Get(), cx, float32(spin.angle), sweep.Get())
			// The day, set huge and faint after the words, cut off by the
			// foot, where the covers leave it room.
			if inner() >= 900 {
				day := ui.Span{Text: fmt.Sprint(now.Day()), Style: style.Of(style.FontSize(240), style.FontWeight(800), style.LetterSpacing(-12), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.055)))}
				p.Clip(r, dailyRadius, func() { p.RichText(r.X+dailyPadX+300, r.Y+r.H*0.22, 0, day) })
			}
		})
		ui.Row().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Padding(0, dailyPadX), style.Gap(28), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(6)).Children(func() {
				ui.Textf("%d月%d日 %s · %s", now.Month(), now.Day(), weekday(now), a.dailyNote()).Style(style.FontSize(12), style.FontWeight(600), style.LetterSpacing(0.3), style.TextColor(white.Alpha(0.66)), style.MaxLines(1))
				ui.Text("每日推荐").Style(style.FontSize(32), style.FontWeight(800), style.LetterSpacing(-0.8), style.LineHeight(1.15))
				ui.Text(dailyArtists(songs)).Style(style.FontSize(13), style.TextColor(white.Alpha(0.8)), style.MaxLines(1))
				ui.Row().Style(style.Gap(10), style.Margin(12, 0, 0, 0)).Children(func() {

					a.dailyPlayButton(songs, ours, playing)

					if a.profile == nil {
						pillButton(iconUser, "登录", white.Alpha(0.16), white).OnClick(func() {
							a.openLogin()
						})
					}
				})
			})
			ui.Show(func() bool { return inner() >= 1040 }, func() { a.dailyPicks(songs, ours) })
			ui.Show(func() bool { return inner() >= 620 }, func() {
				a.dailyStack(songs, func() bool { return hover.Get() && !still }, out.Get)
			})
		})
	})
	card.OnClick(func() {
		a.open(route{page: pageDaily})
	})
}

// The daily card's measures; the stack of covers is laid out by hand.
const (
	dailyHeight = 212
	dailyRadius = 24
	dailyPadX   = 32
	stackWidth  = 300
	sleeveLeft  = 64 // where the first cover's sleeve is in the stack
	sleeveSize  = 156
	recordSize  = 146
)

// dailyRate is how many frames a second the daily card draws what moves
// on it, its record turning and the bars on its play button: every frame
// of a 120 Hz display, it redrew the whole card 120 times a second, for
// motion that looks as smooth at half of that; at a quarter, the record's
// label steps.
const dailyRate = 60

// recordOut is how far right of its sleeve's middle the record's is, as
// far out as out.
func recordOut(out float32) float32 { return 30 + 46*out }

// dailyPlaying reports whether the day's songs are what plays, and whether
// they play now rather than paused.
func (a *app) dailyPlaying() (ours, playing bool) {
	q, cur := a.pl.Queue(), a.pl.Current()
	if cur == nil || len(q) != len(a.daily) || len(q) == 0 || q[0].ID != a.daily[0].ID || q[len(q)-1].ID != a.daily[len(q)-1].ID {
		return false, false
	}
	return true, a.pl.Playing()
}

// dailyColors returns the card's colors for the day's first cover: a deep
// and a rich shade of its hue, a little turned, and a bright one to glow,
// at depths that white reads over whatever the cover. A gray cover, or one
// still loading, takes NetEase's red.
func dailyColors(art artwork) (deep, rich, glow style.Color) {
	h, s := 356.0, 0.74
	if art != nil && !art.Failed() {
		th, ts, _ := cover.HSV(float64(art.Tint().R)/255, float64(art.Tint().G)/255, float64(art.Tint().B)/255)
		if ts > 0.15 {
			h, s = th, min(max(ts*1.2, 0.5), 0.78)
		}
	}
	return hsvColor(h, s, 0.24), hsvColor(math.Mod(h+16, 360), s*0.9, 0.5), hsvColor(math.Mod(h+32, 360), s*0.55, 1)
}

// drawDailyBackdrop paints the daily card in r: a gradient of the cover's
// colors, the cover itself blurred faintly through it, a glow where the
// record turns at cx, and grooves rippling out from it, which travel as
// the record turns to angle; and, as sweep goes from 0 to 1, a sheen
// crossing it.
func drawDailyBackdrop(p *ui.Painter, r ui.Rect, blurred *ui.Bitmap, deep, rich, glow style.Color, cx, angle, sweep float32) {
	cy := r.Y + r.H/2
	p.Clip(r, dailyRadius, func() {
		p.FillGradient(r, ui.LinearGradient{Angle: 100, Oklab: true, Stops: []ui.GradientStop{
			{Color: deep, At: 0.1}, {Color: rich, At: 0.85}, {Color: rich.Mix(deep, 0.3), At: 1},
		}}, 0)
		if blurred != nil {
			p.ImageRegion(blurred, ui.Rect{W: 48, H: 48}, coverRect(r, 48, 48), ui.ImageOptions{Tint: white.Alpha(0.28)})
		}
		// Deeper behind the words, at the left.
		p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: deep.Alpha(0.85), At: 0}, {Color: deep.Alpha(0), At: 0.6},
		}}, 0)
		// The glow behind the record, and light from above.
		p.Shadow(ui.Rect{X: cx - 60, Y: cy - 60, W: 120, H: 120}, 60, 0, 0, 140, 30, glow.Alpha(0.32))
		p.Shadow(ui.Rect{X: r.X + r.W*0.3, Y: r.Y - 80, W: r.W * 0.4, H: 40}, 20, 0, 0, 120, 0, white.Alpha(0.08))
		// Grooves rippling out, fainter as they go, travelling a groove a
		// turn by whole pixels of the screen, which the rings are drawn
		// at: the card around the record is drawn again only as they move
		// one, not for each frame the record turns.
		const gap = 18
		off := float32(math.Round(float64(angle/360*gap*p.Scale()))) / p.Scale()
		for rr := float32(recordSize/2+6) + off; rr < r.W; rr += gap {
			a := 0.05 * (1 - (rr-recordSize/2)/(r.H*1.6))
			if a <= 0.004 {
				break
			}
			// Faded in as each leaves the record.
			a *= min(1, (rr-recordSize/2-6)/gap)
			p.Border(ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}, white.Alpha(a), 1, rr)
		}
		if sweep > 0 && sweep < 1 {
			at := -0.25 + 1.5*sweep
			p.FillGradient(r, ui.LinearGradient{Angle: 110, Stops: []ui.GradientStop{
				{Color: white.Alpha(0), At: clamp01(at - 0.12)},
				{Color: white.Alpha(0.13 * (1 - sweep*0.5)), At: clamp01(at)},
				{Color: white.Alpha(0), At: clamp01(at + 0.12)},
			}}, 0)
		}
	})
	// A hairline of light around its edge, as on glass.
	p.Border(r, white.Alpha(0.1), 1, dailyRadius)
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// spinState turns the daily card's record: its angle, in degrees, and how
// fast it turns, as a part of a turntable's speed, which eases up and
// glides to a stop.
type spinState struct {
	angle, speed float64
	last         time.Time
}

// step turns the record on to now, its speed easing to to, and reports
// whether it still turns.
func (s *spinState) step(now time.Time, to float64) bool {
	dt := now.Sub(s.last).Seconds()
	if s.last.IsZero() || dt > 0.2 {
		dt = 1.0 / 60
	}
	s.last = now
	s.speed += (to - s.speed) * min(1, 2.2*dt)
	if math.Abs(to-s.speed) < 0.002 {
		s.speed = to
	}
	// 33⅓ turns a minute.
	s.angle = math.Mod(s.angle+s.speed*dt*200, 360)
	return s.speed > 0
}

// dailyArtists names the first few singers of songs, and how many songs.
func dailyArtists(songs []netease.Track) string {
	var names []string
	seen := map[string]bool{}
	for i := range songs {
		if len(songs[i].Artists) == 0 {
			continue
		}
		n := songs[i].Artists[0].Name
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		names = append(names, n)
		if len(names) == 3 {
			break
		}
	}
	if len(names) == 0 {
		return fmt.Sprintf("今日 %d 首", len(songs))
	}
	return fmt.Sprintf("%s 等 %d 首", strings.Join(names, "、"), len(songs))
}

// dailyPlayButton plays the day's songs; while they play it says so, its
// bars dancing, and pauses them; paused, it goes on.
func (a *app) dailyPlayButton(songs []netease.Track, ours, playing func() bool) {
	ink := style.Hex("#1d1d1f")
	b := ui.ButtonBase().Style(style.Height(38), style.Padding(0, 20, 0, 20), style.Gap(8), style.Radius(999), style.Align(style.Center), style.TextColor(ink), style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 16, Spread: -6, Color: style.RGBA(0, 0, 0, 0.35)}))
	hover := hoverState(b)
	b.Style(style.Background(white), style.Hover(style.Background(style.Hex("#f2f2f4"))), style.Pressed(style.Scale(.95)),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true, Colors: true}))
	label := func() string {
		switch {
		case playing() && hover.Get():
			return "暂停播放"
		case playing():
			return "正在播放"
		case ours():
			return "继续播放"
		default:
			return "播放"
		}
	}
	b.Label(label)
	b.Children(func() {

		ui.Show(func() bool { return playing() && !hover.Get() }, func() {
			accent := a.pal.accent
			ui.Box().Style(style.Width(14), style.Height(13)).Draw(func(p *ui.Painter, r ui.Rect) {
				lv, live := a.pl.Levels()
				a.dailyBars.step(p.Now(), lv, live)
				drawBars(p, r, &a.dailyBars, 4, accent, 2.5)
				if live || a.dailyBars.group(0, pluginapi.SpectrumBands) > 0.01 {
					p.AnimationFrameRate(dailyRate)
				}
			})
		}, func() {
			ui.Show(playing, func() {
				ui.Icon(iconPause).Style(style.Width(14), style.Height(14))
			}, func() {
				ui.Icon(iconPlay).Style(style.Width(14), style.Height(14))
			})
		})
		ui.Text(label).Style(style.FontSize(14), style.FontWeight(650), style.SingleLine(true))
	})
	b.OnClick(func() {
		if ours() {
			a.pl.TogglePlay()
		} else {
			a.pl.PlayQueue(songs, firstPlayable(songs))
		}
	})
}

// dailyPicks lists the day's first songs, numbered, the one playing with
// its bars; each plays the day's songs from it.
func (a *app) dailyPicks(songs []netease.Track, ours func() bool) {
	ui.Column().Key("picks").Style(style.Width(236), style.NoShrink(true), style.Gap(2)).Children(func() {
		for i := range min(3, len(songs)) {
			tr := &songs[i]
			row := ui.ButtonBase().Key(tr.ID).Style(style.Direction(style.Horizontal), style.Gap(12), style.Padding(7, 12), style.Radius(12), style.Align(style.Center)).FocusRing(false).Label(tr.Name).
				ContextMenu(a.songItems(tr, 0))
			row.Style(style.Hover(style.Background(white.Alpha(.1))),
				ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true}))
			current := func() bool {
				cur := a.pl.Current()
				return ours() && cur != nil && cur.ID == tr.ID
			}
			row.Children(func() {
				ui.Box().Style(style.Width(18), style.Align(style.Center), style.Justify(style.Center)).Children(func() {

					ui.Show(current, func() {
						ui.Icon(iconPlay).Style(style.Width(11), style.Height(11), style.TextColor(white))
					}, func() {
						ui.Textf("%02d", i+1).Style(style.FontSize(12), style.FontWeight(700), style.FontFeatures("tnum"), style.TextColor(white.Alpha(.45)))
					})
				})
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(1)).Children(func() {
					ui.Text(tr.Name).Style(style.FontSize(13), style.FontWeight(600), style.MaxLines(1))
					a.artistLinks(tr, white.Alpha(0.6), white).Style(style.FontSize(11.5), style.MaxLines(1))
				})
			})
			row.OnClick(func() {
				a.pl.PlayQueue(songs, i)
			})
		}
	})
}

// dailyStack is the day's first cover, as a sleeve with its record out as
// far as out, the two covers after it behind; fanned, they spread.
func (a *app) dailyStack(songs []netease.Track, fanned func() bool, out func() float32) {
	spring := ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.3}}
	ui.Box().Key("stack").Style(style.Width(stackWidth), style.Height(sleeveSize), style.NoShrink(true)).Children(func() {
		// The covers behind, the farthest first.
		for i := min(2, len(songs)-1); i >= 1; i-- {
			size := float32(sleeveSize - 18*i)

			cov := ui.Box().Key(i).Style(style.Position(style.Absolute), style.Left(sleeveLeft-30*float32(i)), style.Top((sleeveSize-size)/2), style.Width(size), style.Height(size), style.Radius(10), style.Opacity(1-0.12*float32(i)), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 22, Spread: -6, Color: style.RGBA(0, 0, 0, 0.45)}))

			x := ui.AnimateTo(func() float32 { return -10 * float32(i) * b2f(fanned()) }, spring)
			y := ui.AnimateTo(func() float32 { return 2 - 4*b2f(fanned()) }, spring)
			rotation := ui.AnimateTo(func() float32 { return (-5 - 4*b2f(fanned())) * float32(i) }, spring)
			cov.Style(style.X(x.Get), style.Y(y.Get), style.Rotate(rotation.Get))
			cov.Children(func() { a.coverFill(songs[i].Album.PicURL, 240, 10) })
		}
		// The record, behind its sleeve.
		mid := float32(sleeveLeft + sleeveSize/2)
		recordBox := ui.Box().Key("record").Style(style.Position(style.Absolute), style.Left(func() float32 { return mid + recordOut(out()) - recordSize/2 }), style.Top((sleeveSize-recordSize)/2), style.Width(recordSize), style.Height(recordSize), style.Radius(recordSize/2), style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 20, Spread: -4, Color: style.RGBA(0, 0, 0, 0.5)}))
		record := pluginapi.ArtworkView(a.host, songs[0].Album.PicURL, 240, recordBox)
		recordBox.Children(func() {
			ui.DynamicOn(record, func(bitmap *ui.Bitmap) {
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
					drawRecord(p, r, bitmap, float32(a.dailySpin.angle))
				})
			})
		})
		// The sleeve.
		sleeve := ui.Box().Key("sleeve").Style(style.Position(style.Absolute), style.Left(sleeveLeft), style.Top(0), style.Width(sleeveSize), style.Height(sleeveSize), style.Radius(12), style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: 30, Spread: -8, Color: style.RGBA(0, 0, 0, 0.5)}))
		rise := ui.AnimateTo(func() float32 { return b2f(fanned()) }, spring)
		sleeve.Style(style.Rotate(func() float32 { return -2 * rise.Get() }), style.Y(func() float32 { return -3 * rise.Get() }))
		sleeve.Children(func() {
			a.coverFill(songs[0].Album.PicURL, 400, 12)
			// Light on its gloss, and its edge.
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(12), style.BorderWidth(1), style.BorderColor(white.Alpha(0.14)), ui.GradientFill(ui.LinearGradient{Angle: 145, Stops: []ui.GradientStop{
				{Color: white.Alpha(0.22), At: 0}, {Color: white.Alpha(0), At: 0.42},
				{Color: style.RGBA(0, 0, 0, 0), At: 0.7}, {Color: style.RGBA(0, 0, 0, 0.18), At: 1},
			}})).PassThrough(true)

		})
	})
}

// drawRecord paints a vinyl record in r, its label the cover bmp, turned
// to angle: grooves catching the light, which stays where it is as the
// record turns, round a label that turns with it.
func drawRecord(p *ui.Painter, r ui.Rect, bmp *ui.Bitmap, angle float32) {
	d := r.W
	cx, cy := r.X+d/2, r.Y+d/2
	p.Fill(r, style.Hex("#0e0e10"), d/2)
	for i, rr := 0, d*0.21; rr < d*0.48; i, rr = i+1, rr+2.2 {
		a := float32(0.035)
		if i%3 == 0 {
			a = 0.07
		}
		p.Border(ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}, white.Alpha(a), 0.7, rr)
	}
	// The light on it, in two opposite fans.
	p.FillConicGradient(r, ui.ConicGradient{Angle: 20, Stops: []ui.GradientStop{
		{Color: white.Alpha(0), At: 0}, {Color: white.Alpha(0.13), At: 0.08}, {Color: white.Alpha(0), At: 0.2},
		{Color: white.Alpha(0), At: 0.5}, {Color: white.Alpha(0.13), At: 0.58}, {Color: white.Alpha(0), At: 0.7},
		{Color: white.Alpha(0), At: 1},
	}}, d/2)
	p.Border(r, white.Alpha(0.1), 1, d/2)
	// The label, turning: clipped still, its cover turning inside.
	lr := d * 0.18
	label := ui.Rect{X: cx - lr, Y: cy - lr, W: 2 * lr, H: 2 * lr}
	p.Fill(label, style.Hex("#d8262d"), lr)
	if bmp != nil {
		p.Clip(label, lr, func() {
			p.Transform(ui.Rotation(angle).Around(cx, cy), func() { p.Image(bmp, label, ui.Cover) })
		})
	}
	p.Border(label, style.RGBA(0, 0, 0, 0.35), 1.5, lr)
	// The spindle hole.
	p.Fill(ui.Rect{X: cx - 2.5, Y: cy - 2.5, W: 5, H: 5}, style.Hex("#0e0e10"), 2.5)
}

// dailyNote says, shortly, how the day's songs are picked.
func (a *app) dailyNote() string {
	if a.profile == nil {
		return "登录后为你专属生成"
	}
	return "每天 6:00 更新"
}

// dailyBlurb says whose taste the day's songs follow.
func (a *app) dailyBlurb() string {
	if a.profile == nil {
		return "大家都在听的好歌，登录后为你专属生成"
	}
	return "根据你的音乐口味生成，每天 6:00 更新"
}

func (a *app) dailyPage() {
	c := ui.Current()
	loading := len(a.daily) == 0
	if loading && !a.homeLoading {
		a.centered("暂时没有推荐", a.loadHome)
		return
	}
	now := c.Now()
	songs := a.daily
	s := a.pageShimmer()
	header := func() {
		p := a.pal
		ui.Row().Style(style.Gap(28), style.Align(style.End), style.Padding(0, 0, 26, 0)).Children(func() {
			a.dailyArt(now, 212)
			ui.Column().Style(style.Gap(8)).Children(func() {

				ui.Text("每日推荐").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.accent))
				ui.Text("每日歌曲推荐").Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6))

				if loading {
					s.text(13, 1.3).Style(style.Width(240))
					ui.Row().Style(style.Gap(10), style.Margin(8, 0, 0, 0)).Children(func() {
						s.bone(18).Style(style.Width(112), style.Height(36))
						s.bone(18).Style(style.Width(112), style.Height(36))
					})
					return
				}

				ui.Textf("%d 首 · %s", len(songs), a.dailyBlurb()).Style(style.FontSize(13), style.TextColor(p.muted))
				ui.Row().Style(style.Gap(10), style.Margin(8, 0, 0, 0)).Children(func() {

					pillButton(iconPlay, "播放全部", p.accent, p.onAccent).OnClick(func() {
						if a.pl.Shuffle() {
							a.pl.ToggleShuffle()
						}
						a.pl.PlayQueue(songs, firstPlayable(songs))
					})

					pillButton(iconShuffle, "随机播放", p.hover.Over(p.bg), p.text).OnClick(func() {
						if !a.pl.Shuffle() {
							a.pl.ToggleShuffle()
						}
						a.pl.PlayQueue(songs, firstPlayable(songs))
					})
				})
			})
		})
	}
	if loading {
		a.trackSkeleton(s, true, header)
		return
	}
	a.trackRows(songs, true, header)
}
