package netease

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/waygu-music-plugin/sdk/desktop"
)

func (a *app) settingsWindow() {
	c := ui.Current()
	accentTheme := func(base *ui.Theme) *ui.Theme {
		t := *base
		p := paletteFor(base)
		t.Accent, t.AccentText = p.accent, p.onAccent
		return &t
	}
	c.SetThemes(accentTheme(ui.LightTheme()), accentTheme(ui.DarkTheme()))
	c.Root().Style(style.Background(func() style.Color { return paletteFor(c.Theme()).sidebar }))
	ui.Shortcut(ui.Cmd, ui.KeyW, a.host.CloseSettings)
	desktop.ShowHostToasts(a.host)
	a.refreshSharedSettings()
	ui.DynamicOn(c.Theme, func(theme *ui.Theme) {
		p := paletteFor(theme)
		ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24, 28, 32, 28), style.Gap(8)).Children(func() {
			desktop.PreferencesView(a.host, desktop.PreferencesViewOptions{
				Background: p.bg, Muted: p.muted, Border: p.hairline,
				LyricsPreset:  func() style.Color { return a.desktopLyricsPreset(a.host.DesktopLyricsState().Color) },
				EqualizerIcon: iconEqualizer,
				Provider:      a.platformSettings,
			})
		})
	})
	a.loginDialog()
}

func (a *app) platformSettings(group func(string, func()), row func(string, string, string, func())) {
	s := &a.settings
	group("播放", func() {
		row("quality", "音质", "无损与 Hi-Res 需要黑胶 VIP，没有时播放所能播放的最高音质；下一首歌曲开始生效", func() {
			labels := make([]string, len(qualityLevels))
			chosen := ui.NewSignal(qualityLevels[2].label)
			for i, q := range qualityLevels {
				labels[i] = q.label
				if q.level == s.Quality {
					chosen.Set(q.label)
				}
			}
			ui.Select(chosen, labels).Key("quality-select").Label("音质").Style(style.Width(150)).OnChange(func() {
				for _, q := range qualityLevels {
					if q.label == chosen.Get() {
						s.Quality = q.level
						break
					}
				}
				a.savePlatformPreferences()
			})
		})
		row("hot-comments", "间奏时显示热评", "前奏、间奏与尾奏时，歌词处换成这首歌的热门评论", func() {
			on := ui.NewSignal(s.HotComments)
			ui.Switch(on, "").Label("间奏时显示热评").OnChange(func() {
				s.HotComments = on.Get()
				a.savePlatformPreferences()
			})
		})
		row("normalize", "音量均衡", "按网易云音乐测得的响度调整每首歌的音量，让歌曲听起来一样响", func() {
			on := ui.NewSignal(s.Normalize)
			ui.Switch(on, "").Label("音量均衡").OnChange(func() {
				s.Normalize = on.Get()
				a.savePlatformPreferences()
				a.pl.SetVolume(a.volume)
			})
		})
	})
	if a.captionsShown() {
		group("播客", func() {
			ui.Dynamic(func() {
				revisionSignal(&a.captionRevision).Get()
				a.captionSettings(func(label, desc string, control func()) { row(label, label, desc, control) })
			})
		})
	}
	group("账户", func() {
		ui.Dynamic(func() {
			revisionSignal(&a.accountRevision).Get()
			if a.profile == nil {
				row("login", "网易云音乐", "登录后可使用每日推荐及同步歌单", func() {
					ui.Button("登录").OnClick(a.openLogin)
				})
				return
			}
			prof := a.profile
			ui.Row().Style(style.Padding(12, 16), style.Gap(12), style.Align(style.Center)).Children(func() {
				a.avatar(prof.AvatarURL, 36, a.pal.press)
				ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
					ui.Text(prof.Nickname).Style(style.FontSize(13.5), style.FontWeight(600))
					ui.Text("已登录网易云音乐").Style(style.FontSize(12), style.TextColor(a.pal.muted))
				})
				ui.Button("退出登录").Key("logout").OnClick(a.signOut)
			})
		})
	})
}

var qualityLevels = []struct{ level, label string }{
	{"standard", "标准（128k）"},
	{"higher", "较高（192k）"},
	{"exhigh", "极高（320k）"},
	{"lossless", "无损（FLAC）"},
	{"hires", "Hi-Res"},
}

func (a *app) applyDesktopPreferences() {
	a.host.ApplyDesktopPreferences(a.settings.DesktopPreferences)
	a.closeUnavailableEqualizer()
}
