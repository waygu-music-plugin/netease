package netease

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/waygu-music-plugin/netease/internal/client"
	"github.com/waygu-music-plugin/sdk/desktop"

	"github.com/waygu-music-plugin/sdk/pluginapi"
	coverart "github.com/waygu-music-plugin/sdk/pluginapi/artwork"
)

// palette holds the app's colors, for the light and the dark appearance.
type palette struct {
	dark      bool
	bg        style.Color // the content's background
	sidebar   style.Color // under the sidebar where no material shows
	text      style.Color
	muted     style.Color
	faint     style.Color
	hairline  style.Color
	hover     style.Color
	press     style.Color
	accent    style.Color
	like      style.Color // hearts, which stay red on a platform with another accent
	onAccent  style.Color
	cardShade style.Color
}

func paletteFor(t *ui.Theme) palette {
	if t.Dark {
		return palette{
			dark:      true,
			bg:        style.Hex("#141416"),
			sidebar:   style.Hex("#1c1c1f"),
			text:      style.Hex("#f5f5f7"),
			muted:     style.RGBA(235, 235, 245, 0.56),
			faint:     style.RGBA(235, 235, 245, 0.3),
			hairline:  style.RGBA(255, 255, 255, 0.07),
			hover:     style.RGBA(255, 255, 255, 0.06),
			press:     style.RGBA(255, 255, 255, 0.1),
			accent:    style.Oklch(0.66, 0.2, 22),
			like:      style.Oklch(0.66, 0.2, 22),
			onAccent:  style.Hex("#ffffff"),
			cardShade: style.RGBA(0, 0, 0, 0.45),
		}
	}
	return palette{
		bg:        style.Hex("#ffffff"),
		sidebar:   style.Hex("#f4f4f6"),
		text:      style.Hex("#1d1d1f"),
		muted:     style.RGBA(60, 60, 67, 0.62),
		faint:     style.RGBA(60, 60, 67, 0.32),
		hairline:  style.RGBA(0, 0, 0, 0.07),
		hover:     style.RGBA(0, 0, 0, 0.04),
		press:     style.RGBA(0, 0, 0, 0.08),
		accent:    style.Oklch(0.6, 0.21, 24),
		like:      style.Oklch(0.6, 0.21, 24),
		onAccent:  style.Hex("#ffffff"),
		cardShade: style.RGBA(0, 0, 0, 0.16),
	}
}

// iconButton is a borderless button showing an icon, which a soft circle
// marks under the pointer and which gives a little as it is pressed.
func iconButton(icon *ui.SVG, size float32, color style.Color, label string) ui.Element {
	b := roundButton(size, color, label)
	b.Children(func() { ui.Icon(icon).Style(style.Width(size), style.Height(size)) })
	return b
}

// playButton is the icon button that plays and pauses, its icon turning
// from one into the other.
func playButton(playing func() bool, size float32, color style.Color) ui.Element {
	b := roundButton(size, color, "播放/暂停")
	value := ui.AnimateTo(func() float32 {
		if playing() {
			return 1
		}
		return 0
	}, ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.3}})
	b.Children(func() {
		ui.Box().Style(style.Width(size), style.Height(size)).Children(func() {
			for _, icon := range []struct {
				svg   *ui.SVG
				pause bool
			}{{iconPlay, false}, {iconPause, true}} {
				opacity := func() float32 {
					v := value.Get()
					if !icon.pause {
						v = 1 - v
					}
					return max(0, min(v, 1))
				}
				ui.Icon(icon.svg).Style(style.Position(style.Absolute), style.Top(0), style.Left(0),
					style.Width(size), style.Height(size), style.Opacity(opacity),
					style.Scale(func() float32 { return 0.4 + 0.6*opacity() }))
			}
		})
	})
	return b
}

func roundButton(size float32, color style.Color, label string) ui.Element {
	return ui.ButtonBase().Style(style.Width(size+16), style.Height(size+16), style.Align(style.Center),
		style.Justify(style.Center), style.Radius(999), style.TextColor(color),
		style.Hover(style.Background(style.RGBA(128, 128, 128, 0.14))),
		style.Pressed(style.Scale(0.88))).Label(label)
}

func pillButton(icon *ui.SVG, label string, bg, fg style.Color) ui.Element {
	b := ui.ButtonBase().Style(style.Height(36), style.Padding(0, 18, 0, 18), style.Gap(8),
		style.Radius(999), style.Align(style.Center), style.TextColor(fg), style.Background(bg),
		style.Hover(style.Background(bg.Mix(style.RGB(255, 255, 255), 0.12))),
		style.Pressed(style.Scale(0.96)))
	b.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(style.Width(14), style.Height(14))
		}
		ui.Text(label).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true))
	})
	return b
}

func (h *app) cover(url string, px int, size, radius float32) ui.Element {
	c := ui.Current()
	p := paletteFor(c.Theme())
	box := ui.Box().Style(style.Width(size), style.Height(size), style.Radius(radius), style.Align(style.Center), style.Justify(style.Center))
	bitmap := pluginapi.ArtworkView(h.host, url, px, box)
	fade := coverart.CoverFade(bitmap)
	box.Style(style.Background(func() style.Color {
		if fade.Get() < 1 {
			return p.hover
		}
		return style.Transparent
	}))
	box.Children(func() {
		ui.Icon(iconNote).Style(style.Width(size*0.3), style.Height(size*0.3),
			style.TextColor(p.faint), style.Opacity(func() float32 { return 1 - fade.Get() }))
		coverart.CoverImage(bitmap, radius, fade)
	})
	return box
}

// bitmap returns the cover of art, nil while it loads.
func bitmap(art artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.Bitmap()
}

// backdrop returns the blurred cover of art, nil while it loads.
func backdrop(art artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.Blurred()
}

// artFade is how an artwork fades in over its placeholder.
var artFade = ui.Animation{Duration: 320 * time.Millisecond}

// artImage fills its parent with bmp, its corners rounded by radius, as
// far faded in as in.
func artImage(bitmap func() *ui.Bitmap, radius float32) {
	in := ui.AnimateTo(func() float32 {
		if bitmap() != nil {
			return 1
		}
		return 0
	}, artFade)
	ui.Image(func() ui.ImageSource { return bitmap() }).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(radius), style.Opacity(in.Get))
}

// clock formats a duration as minutes and seconds.
func clock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// plays formats a play count as people in China read it.
func plays(n float64) string {
	switch {
	case n >= 1e8:
		return fmt.Sprintf("%.1f亿", n/1e8)
	case n >= 1e4:
		return fmt.Sprintf("%.0f万", n/1e4)
	default:
		return fmt.Sprintf("%.0f", n)
	}
}

// greeting returns what to say at this hour.
func greeting(now time.Time) string {
	switch h := now.Hour(); {
	case h < 5:
		return "夜深了"
	case h < 11:
		return "早上好"
	case h < 13:
		return "中午好"
	case h < 18:
		return "下午好"
	default:
		return "晚上好"
	}
}

// bars draws n bars of an equalizer in r, from the levels of what plays,
// smoothed in st between frames; idle bars rest low.
type barState struct {
	h    [pluginapi.SpectrumBands]float32
	last time.Time
}

func (st *barState) step(now time.Time, target [pluginapi.SpectrumBands]float32, live bool) {
	dt := float32(now.Sub(st.last).Seconds())
	if st.last.IsZero() || dt > 0.2 {
		dt = 0.016
	}
	st.last = now
	for i := range st.h {
		tg := target[i]
		if !live {
			tg = 0
		}
		k := float32(18) // rises fast
		if tg < st.h[i] {
			k = 6 // falls slowly
		}
		st.h[i] += (tg - st.h[i]) * min(1, k*dt)
	}
}

// group returns the mean of bands [from, to).
func (st *barState) group(from, to int) float32 {
	var s float32
	for i := from; i < to; i++ {
		s += st.h[i]
	}
	return s / float32(to-from)
}

func drawBars(p *ui.Painter, r ui.Rect, st *barState, n int, color style.Color, minH float32) {
	gap := r.W / float32(n) * 0.38
	w := (r.W - gap*float32(n-1)) / float32(n)
	per := pluginapi.SpectrumBands / n
	for i := range n {
		// Shape the response: low bands are loud already.
		v := st.group(i*per, (i+1)*per)
		v = v * v * 1.15
		h := max(minH, min(r.H, r.H*v))
		x := r.X + float32(i)*(w+gap)
		p.Fill(ui.Rect{X: x, Y: r.Y + (r.H-h)/2, W: w, H: h}, color, w/2)
	}
}

// segmented is a segmented control as AppKit draws one: segments of one
// width in a small gray track, divided by hairlines, the one chosen raised
// on a capsule that slides to the next as it changes. It reports whether
// the user chose another.
func segmented(current int, labels []string, change func(int)) ui.Element {
	selected := ui.NewSignal(current)
	return desktop.Segmented(selected, labels...).OnChange(func() { change(selected.Get()) })
}

// paged is how a list loaded a page at a time is coming along.
type paged struct {
	loaded  bool // whether the first page came
	loading bool
	more    bool   // whether there is a page after those loaded
	err     string // why the last page didn't load
}

// pageFoot ends a list loaded a page at a time, asking next for the next
// page once it is within a screen of coming into view: where the last
// failed, it says so, with a button to try again.
func (a *app) pageFoot(pg *paged, next func()) {
	c := ui.Current()
	foot := ui.Row().Key("foot").Style(style.Height(56), style.Gap(12), style.Align(style.Center), style.Justify(style.Center))
	foot.Children(func() {

		switch {
		case pg.loading:

			ui.Text("正在加载…").Style(style.FontSize(12.5), style.TextColor(a.pal.muted))
		case pg.err != "":

			ui.Text(pg.err).Style(style.FontSize(12.5), style.TextColor(a.pal.muted))
			ui.Button("重试").Key("retry").OnClick(func() {
				next()
			})
		}
	})

	near := func() bool {
		height := c.Size().Get().Height
		scroll := a.pageScroll
		if a.route.page == pageSearch && a.route.kind == netease.SearchSongs {
			scroll = a.trackList
		}
		return scroll != nil && scroll.MaxY()-scroll.Y() < height
	}
	load := func() {
		if pg.more && !pg.loading && pg.err == "" && near() {
			next()
		}
	}
	ui.Watch(near, func(near, _ bool) {
		if near {
			load()
		}
	})
	cancel := c.After(0, load)
	ui.OnCleanup(cancel)
}

func cardLift(art ui.Element, hover func() bool, shade style.Color) {
	y := ui.AnimateTo(func() float32 {
		if hover() {
			return -3
		}
		return 0
	}, ui.Snappy)
	art.Style(style.Y(y.Get), style.Dynamic(func() style.Attr {
		if hover() {
			return style.Shadow(style.BoxShadow{Y: 12, Blur: 28, Spread: -6, Color: shade})
		}
		return style.Shadow(style.BoxShadow{Y: 2, Blur: 8, Spread: -2, Color: shade})
	}))
}

func hoverState(el ui.Element) *ui.Signal[bool] {
	hover := ui.NewSignal(false)
	el.OnHover(hover.Set)
	return hover
}

func (a *app) followScrollEdges(scroll *ui.ScrollState) {
	update := func() { a.setEdges(scroll.Y() > .5, scroll.Y() < scroll.MaxY()-.5) }
	ui.Watch(scroll.Y, func(float32, float32) { update() })
	ui.Watch(scroll.MaxY, func(float32, float32) { update() })
	ui.Current().After(0, update)
}

func rowIndices(rows int) []int {
	indices := make([]int, rows)
	for i := range indices {
		indices[i] = i
	}
	return indices
}
