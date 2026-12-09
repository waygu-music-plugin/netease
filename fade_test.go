package netease

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A cover that loads while its place shows fades in; one ready as its
// place first shows is there at once.
func TestArtFadesIn(t *testing.T) {
	bmp := ui.NewSignal[*ui.Bitmap](nil)
	render := func() { ui.Box().Style(s.Width(40), s.Height(40)).Children(func() { artImage(bmp.Get, 0) }) }
	tt := ui.NewTester(render, 100, 100)
	in := func(tt *ui.Tester) uint8 {
		_, g, _, _ := tt.Image().At(20, 20).RGBA()
		return 255 - uint8(g>>8)
	}
	tt.Frame()
	if in(tt) != 0 {
		t.Fatalf("shown %v while loading", in(tt))
	}
	bmp.Set(solidBitmap(s.RGB(255, 0, 0)))
	tt.Frame()
	tt.Advance(artFade.Duration / 3)
	partial := in(tt)
	if partial == 0 {
		t.Errorf("shown %v a third of the way", partial)
	}
	tt.Advance(artFade.Duration)
	if in(tt) <= partial {
		t.Errorf("shown %v once faded in", in(tt))
	}

	ready := ui.NewTester(render, 100, 100)
	ready.Frame()
	if in(ready) != in(tt) {
		t.Errorf("a cover ready at once shown %v", in(ready))
	}
}
