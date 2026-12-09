package netease

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) platformTrackRowSkeleton(s shimmer, i int, wide, covers, showAlbum bool) {
	ui.Row().Style(style.Height(54), style.NoShrink(true), style.Padding(0, 12, 0, 12), style.Gap(14), style.Align(style.Center)).Children(func() {
		ui.Box().Style(style.Width(26), style.Align(style.Center), style.Justify(style.Center)).Children(func() { s.text(13, 1.3).Style(style.Width(12)) })
		if covers {
			s.bone(6).Style(style.Width(38), style.Height(38))
		}
		ui.Column().Style(style.Grow(3), style.Basis(0), style.MinWidth(0), style.Gap(3)).Children(func() {
			s.text(14, 1.3).Style(style.Width(style.Percent(boneWidth(i) * 0.8)))
			s.text(12.5, 1.3).Style(style.Width(style.Percent(boneWidth(i+5) * 0.55)))
		})
		if wide && showAlbum {
			ui.Box().Style(style.Grow(2), style.Basis(0), style.MinWidth(0)).Children(func() {
				s.text(12.5, 1.3).Style(style.Width(style.Percent(boneWidth(i+3) * 0.8)))
			})
		}
		ui.Box().Style(style.Width(32), style.Height(32))
		ui.Row().Style(style.Width(44), style.Justify(style.End)).Children(func() { s.text(12.5, 1.3).Style(style.Width(30)) })
	})
}
