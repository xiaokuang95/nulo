package main

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/egoist/mygo/ui"
)

const welcomePaneWidth = float32(320)

func (a *app) welcomeWorkspace(c *ui.Context, s *session) {
	p := a.pal()
	ui.Row(c).Grow(1).MinWidth(0).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
		if !a.browserExpanded && !a.browserHidden {
			ui.Column(c).Width(welcomePaneWidth).Shrink(0).FillHeight().Background(p.surface).
				BorderWidth(0, 1, 0, 0).BorderColor(p.line).Children(func() {
				ui.Box(c).FillWidth().Height(54).Shrink(0).BorderWidth(0, 0, 1, 0).BorderColor(p.line)
				ui.Column(c).Grow(1).MinHeight(0).Padding(0, 0, 58, 0).Center().Children(func() {
					a.icon(c, "welcome", 48, p.text4.Alpha(0.56)).Label("Welcome symbol")
					ui.Text(c, "What should we build?").Width(240).FontSize(28).FontWeight(400).
						LineHeight(1.2).TextAlign(ui.Center).TextColor(p.text).AlignSelf(ui.Center).Margin(26, 0, 0, 0)
				})
				ui.Column(c).Shrink(0).FillWidth().Padding(0, 24, 14, 24).Gap(0).Children(func() {
					ui.Column(c).FillWidth().Padding(0, 16).Children(func() { a.welcomeContextBar(c, s) })
					a.composerBox(c, s)
				})
			})
		}
		a.browserWorkspace(c, s)
	})
}

func (a *app) welcomeContextBar(c *ui.Context, s *session) {
	p := a.pal()
	row := ui.Row(c).FillWidth().Height(40).Padding(0, 8).Gap(7).AlignItems(ui.Center).
		Radius(16, 16, 0, 0).Background(chooser(p.dark, p.surface2, ui.Hex("#f2f4f7")))
	row.Children(func() {
		computer := ui.ButtonBase(c).Height(28).Padding(0, 6).Gap(6).Radius(6).
			Label("Choose computer or project").Tooltip("Choose computer or project")
		if computer.Hovered() {
			computer.Background(p.hover)
		}
		computer.Menu(func(m *ui.Menu) {
			if m.Item("This computer").Checked(s.Env == "Local").Chosen() {
				a.switchEnvironment(s, "Local")
			}
			if m.Item("Worktree").Checked(s.Env == "Worktree").Chosen() {
				a.switchEnvironment(s, "Worktree")
			}
			m.Separator()
			if m.Item("Choose project folder…").Chosen() {
				a.pickProject()
			}
		})
		computer.Children(func() {
			a.icon(c, "monitor", 13, p.text3)
			label := "This computer"
			if s.Env == "Worktree" {
				label = "Worktree"
			}
			ui.Text(c, label).FontSize(12).TextColor(p.text2).SingleLine()
		})
		if !a.browserHidden && !s.browserTabs.ChatActive {
			ui.Spacer(c)
		}
		folder := ui.ButtonBase(c).Height(28).Radius(6).Label("Choose project folder").Tooltip("Choose project folder")
		if a.browserHidden || (a.browserExpanded && s.browserTabs.ChatActive) {
			folder.Padding(0, 6).Gap(7)
		} else {
			folder.Width(28)
		}
		if folder.Hovered() {
			folder.Background(p.hover)
		}
		if folder.Clicked() {
			a.pickProject()
		}
		folder.Children(func() {
			a.icon(c, "folder", 14, p.text3)
			if a.browserHidden || (a.browserExpanded && s.browserTabs.ChatActive) {
				ui.Text(c, "Choose project").FontSize(12).TextColor(p.text4).SingleLine()
			}
		})
	})
}

func (a *app) browserWorkspace(c *ui.Context, s *session) {
	p := a.pal()
	ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).FillHeight().Background(p.surface).Children(func() {
		if a.browserHidden {
			ui.Row(c).Height(54).FillWidth().Padding(0, 4).AlignItems(ui.Center).Background(p.surface).Children(func() {
				ui.Spacer(c)
				a.iconButton(c, "panel-left", "Show browser", false, func() {
					a.browserHidden = false
					a.focusComposer = true
				})
			})
			ui.Column(c).Grow(1).MinHeight(0).Padding(0, 20, 26, 20).Center().Children(func() {
				a.icon(c, "welcome", 48, p.text4.Alpha(0.56)).Label("Welcome symbol")
				ui.Text(c, "What should we build?").Width(736).FontSize(28).FontWeight(400).
					LineHeight(1.2).TextAlign(ui.Center).TextColor(p.text).AlignSelf(ui.Center).Margin(26, 0, 0, 0)
			})
			ui.Column(c).Shrink(0).FillWidth().Padding(0, 24, 14, 24).Gap(0).Children(func() {
				ui.Column(c).FillWidth().MaxWidth(736).AlignSelf(ui.Center).Children(func() {
					ui.Column(c).FillWidth().Padding(0, 16).Children(func() { a.welcomeContextBar(c, s) })
					a.composerBox(c, s)
				})
			})
			return
		}
		ui.Row(c).Height(54).FillWidth().Padding(0, 4).Gap(8).AlignItems(ui.Center).
			Background(p.surface).BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
			tabCount := float32(1)
			reserved := float32(88) // padding, two window controls and gaps
			if s.browserTabs.TerminalOpen {
				reserved += 36
				if s.browserTabs.BrowserOpen {
					tabCount = 2
					reserved += 8
				}
			}
			tabWidth := min(float32(238), (a.mainViewWidth-welcomePaneWidth-reserved)/tabCount)
			a.browserWorkspaceTabs(c, s, tabWidth)
			ui.Spacer(c)
			a.iconButton(c, "maximize", "Expand browser", false, func() {
				a.browserExpanded = true
				s.browserTabs.ChatActive = false
				a.browserChatCollapsed = false
				a.focusComposer = true
				if s.browserTabs.TerminalOpen && s.browserTabs.TerminalActive {
					a.focusBrowserTerminal(s)
				}
			})
			a.iconButton(c, "panel-left", "Toggle browser sidebar", false, func() {
				a.browserHidden = true
				a.focusComposer = true
			})
		})

		if s.browserTabs.TerminalOpen && s.browserTabs.TerminalActive {
			// Expand changes the view tree next frame; keep its focus request for that view.
			if !a.browserExpanded {
				a.dockTerminal(c, s)
			}
			return
		}
		if s.browserTabs.HasPage && s.browserTabs.View != nil {
			ui.Row(c).Height(56).FillWidth().Padding(0, 22).Gap(8).AlignItems(ui.Center).
				Background(p.bg).Children(func() {
				page := s.browserTabs.View.Page()
				back := a.iconButton(c, "arrow-left", "Back", false, func() {
					s.browserTabs.Editing = false
					page.GoBack()
				})
				back.Disabled(!page.CanGoBack())
				forward := a.iconButton(c, "arrow-right", "Forward", false, func() {
					s.browserTabs.Editing = false
					page.GoForward()
				})
				forward.Disabled(!page.CanGoForward())
				a.browserAddressInput(c, s).Width(0).Grow(1)
				a.iconButton(c, "refresh", "Reload", false, func() {
					s.browserTabs.Editing = false
					page.Reload()
				})
			})
			if s.browserTabs.Error != "" {
				ui.Text(c, s.browserTabs.Error).FontSize(12).TextColor(p.bad).Margin(0, 22, 8, 22)
			}
			ui.WebView(c, s.browserTabs.View).Grow(1).MinHeight(0)
		} else {
			ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Padding(0, 22).Children(func() {
				ui.Box(c).Height(182).Shrink(0)
				a.browserAddressInput(c, s)
				ui.Row(c).FillWidth().Height(26).Margin(32, 0, 13, 0).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "Open").FontSize(13).TextColor(p.text3).Grow(1)
					more := ui.ButtonBase(c).Size(26, 26).Radius(5).Label("More browser actions")
					if more.Hovered() {
						more.Background(p.hover)
					}
					more.Menu(func(m *ui.Menu) {
						if m.Item("Open Terminal").Chosen() {
							a.openBrowserTerminal(s)
						}
					})
					more.Children(func() { a.icon(c, "more", 14, p.text4) })
				})
				terminal := ui.ButtonBase(c).Column().Justify(ui.Start).AlignItems(ui.Start).
					Size(138, 88).Padding(20, 24).Radius(16).
					Background(chooser(p.dark, p.surface2, ui.Hex("#f4f4f4"))).Label("Open Terminal")
				if terminal.Hovered() {
					terminal.Background(p.surface3)
				}
				if terminal.Clicked() {
					a.openBrowserTerminal(s)
				}
				terminal.Children(func() {
					a.icon(c, "terminal-window", 15, p.text3)
					ui.Text(c, "Terminal").FontSize(13).TextColor(p.text2).Margin(9, 0, 0, 0)
				})
				if s.browserTabs.Error != "" {
					ui.Text(c, s.browserTabs.Error).FontSize(12).TextColor(p.bad).Margin(12, 0, 0, 0)
				}
			})
		}
	})
}

func (a *app) browserAddressInput(c *ui.Context, s *session) ui.Element {
	p := a.pal()
	field := ui.Row(c).FillWidth().MinWidth(0).Height(50).Shrink(0).Padding(0, 16).Gap(11).AlignItems(ui.Center).
		Radius(25).Label("Browser address").Border(1, p.line.Alpha(0.65)).Background(p.surface).Shadow(0, 5, 16, 0, ui.RGBA(0, 0, 0, 0.035))
	field.Children(func() {
		a.icon(c, "search", 15, p.text3)
		in := ui.TextInputBase(c, &s.browserTabs.Address).Grow(1).MinWidth(0).Height(42).
			Placeholder("Search files or enter a URL").Label("Search files or enter a URL").
			Border(0, ui.Transparent).Background(ui.Transparent).FontSize(13).TextColor(p.text)
		in.OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEnter {
				a.navigateBrowser(s)
				return true
			}
			return false
		})
		if in.Changed() {
			s.browserTabs.Error = ""
			s.browserTabs.Editing = true
		}
	})
	return field
}

func normalizeBrowserAddress(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("enter a URL or search")
	}
	if strings.ContainsAny(raw, "\r\n") {
		return "", fmt.Errorf("enter one URL or search")
	}
	if strings.ContainsAny(raw, " \t") {
		return "https://www.google.com/search?q=" + url.QueryEscape(raw), nil
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid URL")
	}
	if parsed.Scheme == "" {
		raw = "https://" + raw
		parsed, err = url.Parse(raw)
		if err != nil {
			return "", fmt.Errorf("invalid URL")
		}
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("only HTTP and HTTPS addresses are allowed")
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("enter a valid host name")
	}
	return parsed.String(), nil
}
