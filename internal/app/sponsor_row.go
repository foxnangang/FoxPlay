package app

import (
	"github.com/egoist/mygo/ui"
)

// sponsorNote is the sentence shown under the 赞助开发 row; its author name
// links to the author's blog (sponsorAuthorURL).
const sponsorNote = "FoxPlay 由安卿辰免费开源。喜欢的话去 GitHub 点个 Star 支持。"

const sponsorAuthorURL = "https://foxnan.com"

var iconArrowUpRight = fillIcon(`<path d="M9 5v2h6.59L4 18.59 5.41 20 17 8.41V15h2V5z"/>`)

// sponsorProjects are the author's other projects shown as pills beside the
// 赞助开发 title.
var sponsorProjects = []struct {
	Key, Name, URL string
}{
	{"foxmusic", "FoxMusic", "https://github.com/foxnangang/FoxMusic"},
	{"foxnews", "AI快讯", "https://hot.foxnan.com/"},
	{"foxkit", "FoxKit · 创作者工具箱", "https://dy.foxnan.com/"},
}

// sponsorRow renders the 赞助开发 row on the About page: its title shares a
// line with the author's other projects, the Star button sits on the right,
// and the note links the author's name to the blog.
func (a *app) sponsorRow(s *settingsUI, c *ui.Context) {
	if s.collecting {
		s.pending = append(s.pending, settingsCollectedItem{
			kind:    settingsItemRow,
			label:   "赞助开发",
			note:    sponsorNote,
			control: func() { a.sponsorStarButton(c) },
		})
		return
	}
	if s.rows > 0 {
		ui.Box(c).Height(1).Margin(0, 16, 0, 16).Background(pal.hairline)
	}
	s.rows++
	ui.Column(c).Gap(7).Padding(11, 16, 11, 16).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl("赞助开发")).FontSize(13.5).FontWeight(500).TextColor(pal.text)
			for _, p := range sponsorProjects {
				p := p
				chip := ui.ButtonBase(c.Key("sponsor-project-" + p.Key)).Row().Height(26).PaddingX(10).Gap(4).Radius(13).
					AlignItems(ui.Center).FocusRing(false).Label(tl(p.Name))
				chip.Background(onOff(chip.Hovered() || chip.FocusVisible(), pal.press, pal.hover))
				chip.Border(1, pal.hairline)
				chip.Children(func() {
					ui.Text(c, tl(p.Name)).FontSize(12).FontWeight(500).TextColor(pal.text).SingleLine()
					ui.Icon(c, iconArrowUpRight).Size(11, 11).TextColor(pal.muted)
				})
				if chip.Clicked() {
					a.openInBrowser(p.URL)
				}
			}
			ui.Spacer(c)
			a.sponsorStarButton(c)
		})
		ui.Row(c).Gap(0).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl("FoxPlay 由")).FontSize(12).TextColor(pal.muted)
			author := ui.ButtonBase(c.Key("sponsor-author")).Row().Height(18).PaddingX(0).FocusRing(false).Label(tl("前往安卿辰的博客"))
			author.Children(func() {
				ui.Text(c, tl("安卿辰")).FontSize(12).TextColor(pal.text).Underline()
			})
			if author.Clicked() {
				a.openInBrowser(sponsorAuthorURL)
			}
			ui.Text(c, tl("免费开源。喜欢的话去 GitHub 点个 Star 支持。")).FontSize(12).TextColor(pal.muted)
		})
	})
}

// sponsorStarButton is the GitHub Star pill shown at the right of the
// 赞助开发 row.
func (a *app) sponsorStarButton(c *ui.Context) {
	sb := ui.ButtonBase(c.Key("about-sponsor-star")).Row().Height(30).PaddingX(11).Gap(5).Radius(15).
		AlignItems(ui.Center).FocusRing(false).Label(tl("去点 Star")).Tooltip(tl("喜欢 FoxPlay 的话，去 GitHub 点个 Star 支持一下吧"))
	sb.Background(starColor.Alpha(onOff(sb.Hovered() || sb.FocusVisible(), float32(0.24), 0.14)))
	sb.Border(1, starColor.Alpha(0.42))
	sb.Children(func() {
		ui.Icon(c, iconGitHub).Size(14, 14).TextColor(pal.strong)
		ui.Text(c, "Star").FontSize(12.5).FontWeight(boldWeight(600)).TextColor(pal.strong).SingleLine()
		ui.Icon(c, iconStar).Size(13, 13).TextColor(starColor)
	})
	if sb.Clicked() {
		a.openInBrowser(githubRepoURL)
	}
}
