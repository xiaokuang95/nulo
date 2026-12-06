package main

import "github.com/egoist/mygo/ui"

func (a *app) browserFullView(c *ui.Context, s *session) {
	p := a.pal()
	w, _ := c.Size()
	tabCount := float32(1)
	reserved := sidebarWidth + 32 + 100 + 12 + 112 + 40
	if s.browserTabs.TerminalOpen {
		reserved += 36 // new-tab button and its gap
		if s.browserTabs.BrowserOpen {
			tabCount = 2
			reserved += 8
		}
	}
	tabWidth := min(float32(238), (w-reserved)/tabCount)
	ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).FillHeight().Background(p.surface).Children(func() {
		ui.Box(c).FillWidth().Height(37).Shrink(0).Background(p.bg)
		ui.Row(c).Height(54).FillWidth().Padding(0, 16).Gap(8).AlignItems(ui.Center).
			Background(p.surface).BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
			ui.Box(c).Width(sidebarWidth).Shrink(0)
			chat := ui.ButtonBase(c).Width(100).Height(30).Shrink(0).Padding(0, 9).Gap(7).Radius(8).
				Label("Select chat tab")
			if s.browserTabs.ChatActive {
				chat.Background(chooser(p.dark, p.surface2, ui.Hex("#f2f3f3")))
			} else if chat.Hovered() {
				chat.Background(p.hover)
			}
			if chat.Clicked() {
				s.browserTabs.ChatActive = true
				a.focusComposer = true
				a.browserChatCollapsed = false
			}
			chat.Children(func() {
				a.icon(c, "chat", 13, p.text3)
				ui.Text(c, "Chat").FontSize(13).TextColor(p.text4).Grow(1)
			})
			a.icon(c, "chevron-right", 12, p.text4).Shrink(0)
			a.browserWorkspaceTabs(c, s, tabWidth)
			ui.Spacer(c)
			exit := ui.ButtonBase(c).Height(28).Shrink(0).Padding(0, 10).Gap(6).Radius(14).
				Background(chooser(p.dark, p.surface2, ui.Hex("#f2f3f3"))).Label("Exit full view")
			if exit.Hovered() {
				exit.Background(p.hover)
			}
			if exit.Clicked() {
				a.browserExpanded = false
				s.browserTabs.ChatActive = false
				a.browserChatCollapsed = true
				a.showChatOptions = false
				a.focusComposer = true
				if s.browserTabs.TerminalOpen && s.browserTabs.TerminalActive {
					a.focusBrowserTerminal(s)
				}
			}
			exit.Children(func() {
				a.icon(c, "compress", 12, p.text3)
				ui.Text(c, "Exit full view").FontSize(12).TextColor(p.text2).SingleLine()
			})
		})

		ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Width(sidebarWidth).Shrink(0).FillHeight().Background(p.bg).
				BorderWidth(0, 1, 0, 0).BorderColor(p.line)
			pane := ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).FillHeight().Background(p.surface)
			pane.Children(func() {
				if s.browserTabs.ChatActive {
					if s.Welcome {
						ui.Column(c).Grow(1).MinHeight(0).Padding(0, 24, 18, 24).Center().Children(func() {
							a.icon(c, "welcome", 48, p.text4.Alpha(0.56)).Label("Welcome symbol")
							ui.Text(c, "What should we build?").Width(736).FontSize(28).FontWeight(400).
								LineHeight(1.2).TextAlign(ui.Center).TextColor(p.text).AlignSelf(ui.Center).Margin(26, 0, 0, 0)
						})
						ui.Column(c).Shrink(0).FillWidth().Padding(0, 24, 14, 24).Children(func() {
							ui.Column(c).FillWidth().MaxWidth(736).AlignSelf(ui.Center).Children(func() {
								ui.Column(c).FillWidth().Padding(0, 16).Children(func() { a.welcomeContextBar(c, s) })
								a.composerBox(c, s)
							})
						})
					} else {
						a.conversation(c, s)
						a.composer(c, s)
					}
					return
				}

				if s.browserTabs.TerminalOpen && s.browserTabs.TerminalActive {
					// Exit changes the view tree next frame; focus the destination terminal.
					if a.browserExpanded {
						a.dockTerminal(c, s)
					}
					return
				}
				if s.browserTabs.HasPage && s.browserTabs.View != nil {
					ui.Row(c).Height(56).FillWidth().Padding(0, 22).Gap(8).AlignItems(ui.Center).
						Background(p.surface).Children(func() {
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
						ui.Column(c).FillWidth().MaxWidth(576).AlignSelf(ui.Center).Children(func() {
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
					})
				}
				if a.browserChatCollapsed {
					bubble := ui.ButtonBase(c).Absolute().Right(16).Bottom(16).Size(38, 38).Radius(19).
						Border(1, p.line).Background(p.surface).Label("Expand floating chat")
					if bubble.Hovered() {
						bubble.Background(p.surface2)
					}
					if bubble.Clicked() {
						a.browserChatCollapsed = false
						a.focusComposer = true
					}
					bubble.Children(func() { a.icon(c, "chat", 17, p.text3) })
				} else {
					ui.Column(c).Absolute().Left(0).Right(0).Bottom(15).AlignItems(ui.Center).Children(func() {
						ui.Column(c).FillWidth().MaxWidth(560).Label("Floating chat").Children(func() {
							a.composerBox(c, s)
						})
					})
				}
			})
		})
	})
}
