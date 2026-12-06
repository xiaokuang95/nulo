package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *app) closeSearchPage() {
	if a.navigation.index > 0 && a.navigation.entries[a.navigation.index].Page == "search" {
		a.navigateHistory(-1)
		return
	}
	a.openPage("chat")
}

func (a *app) searchDialog(c *ui.Context) {
	p := a.pal()
	width, height := c.Size()
	scrollSelection := false
	ui.DialogBase(c, &a.searchOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.16)).Justify(ui.Start).Padding(height*0.28, 0, 16, 0)
		panel.Width(min(520, width-32)).MaxHeight(max(120, min(520, height*0.72-16))).Padding(5).Radius(20).
			Background(p.surface).Shadow(0, 16, 32, 0, ui.RGBA(0, 0, 0, 0.18)).Clip()
		ui.Column(c).FillWidth().MinHeight(0).Children(func() {
			in := ui.TextInputBase(c, &a.search).Placeholder("Search chats").Label("Search sessions").
				FillWidth().Height(43).Padding(10, 10).FontSize(14).TextColor(p.text)
			if a.focusSearch {
				in.AutoFocus().KeepFocus()
				a.focusSearch = false
			}
			in.OnTextKey(func(k ui.TextKey) bool {
				matches := a.visibleSessions()
				switch k.Key {
				case ui.KeyEscape:
					a.closeSearchPage()
					return true
				case ui.KeyUp:
					if len(matches) > 0 {
						a.searchIndex = (a.searchIndex - 1 + len(matches)) % len(matches)
						scrollSelection = true
					}
					return true
				case ui.KeyDown:
					if len(matches) > 0 {
						a.searchIndex = (a.searchIndex + 1) % len(matches)
						scrollSelection = true
					}
					return true
				case ui.KeyEnter:
					if len(matches) > 0 {
						a.openSearchResult(matches[max(0, min(a.searchIndex, len(matches)-1))])
					}
					return true
				}
				return false
			})
			if in.Changed() {
				a.searchIndex = 0
			}
			ui.Column(c).FillWidth().Padding(2, 8, 8, 8).Children(func() { a.filterRow(c) })
			label := "Recent chats"
			if a.filter == 3 {
				label = "Archived chats"
			} else if strings.TrimSpace(a.search) != "" {
				label = "Search results"
			}
			ui.Text(c, label).FontSize(12).TextColor(p.text4).Padding(4, 8, 6, 8)
			ui.Scroll(c).FillWidth().MinHeight(0).MaxHeight(max(48, min(380, height-200))).Children(func() {
				ui.Column(c).FillWidth().Children(func() {
					matches := a.visibleSessions()
					a.searchIndex = max(0, min(a.searchIndex, len(matches)-1))
					if len(matches) == 0 {
						ui.Text(c, "No chats found").FontSize(13).TextColor(p.text3).Padding(14, 10)
					}
					for i, item := range matches {
						s := item
						row := ui.ButtonBase(c).FillWidth().MinHeight(32).Padding(7, 12).Radius(14).
							Justify(ui.Start).Label("Open chat: " + s.Title)
						if i == a.searchIndex {
							row.Background(p.surface2)
							if scrollSelection || in.Changed() {
								row.ScrollIntoView()
							}
						} else if row.Hovered() {
							row.Background(p.hover)
						}
						if row.Clicked() {
							a.openSearchResult(s)
						}
						row.ContextMenu(func(m *ui.Menu) { a.sessionMenu(c, m, s) })
						row.Children(func() {
							ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
								ui.Text(c, s.Title).FontSize(13).TextColor(p.text).SingleLine()
								if strings.TrimSpace(a.search) != "" {
									ui.Text(c, searchExcerpt(a.sessionSearchText(s), a.search)).FontSize(12).TextColor(p.text3).SingleLine()
								}
							})
							if flags := a.chatFlagsLabel(s); flags != "" {
								ui.Text(c, flags).FontSize(11).TextColor(p.text4).SingleLine()
							}
						})
					}
				})
			})
		})
	})
	if !a.searchOpen && a.destination() == "search" {
		a.closeSearchPage()
	}
}
