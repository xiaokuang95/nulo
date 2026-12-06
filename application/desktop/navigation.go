package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

type navigationEntry struct {
	Page    string
	Session string
	Tab     int
}

type navigationState struct {
	page       string
	entries    []navigationEntry
	index      int
	traversing bool
}

func (a *app) destination() string {
	if a.settingsOpen {
		return "settings"
	}
	if a.navigation.page == "" || a.navigation.page == "settings" {
		return "chat"
	}
	return a.navigation.page
}

func (a *app) ensureNavigation() {
	if len(a.navigation.entries) == 0 {
		a.navigation.entries = []navigationEntry{{Page: "chat", Session: a.activeID}}
	}
}

func (a *app) recordNavigation(page, id string) {
	a.ensureNavigation()
	entry := navigationEntry{Page: page, Session: id, Tab: a.settingsTab}
	if page != "settings" {
		entry.Tab = 0
	}
	a.navigation.page = page
	a.settingsOpen = page == "settings"
	a.searchOpen = page == "search"
	if a.navigation.traversing {
		return
	}
	current := a.navigation.entries[a.navigation.index]
	if current == entry {
		return
	}
	a.navigation.entries = append(a.navigation.entries[:a.navigation.index+1], entry)
	a.navigation.index = len(a.navigation.entries) - 1
}

func (a *app) openPage(page string) {
	a.recordNavigation(page, a.activeID)
	a.showPerm, a.showEnv, a.showModel = false, false, false
	a.slashOpen, a.mentionOpen = false, false
	a.sidebarDrawer, a.dockDrawer = false, false
	if page == "search" {
		a.searchOpen, a.focusSearch = true, true
	}
}

func (a *app) navigateHistory(delta int) {
	a.ensureNavigation()
	if delta != -1 && delta != 1 {
		return
	}
	index := a.navigation.index + delta
	for index >= 0 && index < len(a.navigation.entries) && a.sessionByID(a.navigation.entries[index].Session) == nil {
		index += delta
	}
	if index < 0 || index >= len(a.navigation.entries) {
		return
	}
	entry := a.navigation.entries[index]
	a.navigation.traversing = true
	a.selectSession(entry.Session)
	a.settingsTab = entry.Tab
	a.recordNavigation(entry.Page, entry.Session)
	a.navigation.traversing = false
	a.navigation.index = index
}

func (a *app) closeSettingsPage() {
	a.closeNavigationPage("settings")
}

func (a *app) closeNavigationPage(page string) {
	a.ensureNavigation()
	for a.navigation.index > 0 {
		previous := a.navigation.index
		a.navigateHistory(-1)
		if a.destination() != page {
			return
		}
		if a.navigation.index == previous {
			break
		}
	}
	a.openPage("chat")
}

func (a *app) desktopMenu(c *ui.Context, title string) {
	p := a.pal()
	button := ui.ButtonBase(c).Height(28).Padding(0, 8).Radius(5).Label(title + " menu")
	if button.Hovered() {
		button.Background(p.hover)
	}
	button.Children(func() { ui.Text(c, title).FontSize(13).TextColor(p.text3) })
	button.Menu(func(m *ui.Menu) {
		switch title {
		case "File":
			if m.Item("New chat").Shortcut(ui.Cmd, ui.KeyN).Chosen() {
				a.newSession()
			}
			if m.Item("Open project…").Shortcut(ui.Cmd, ui.KeyO).Chosen() {
				a.pickProject()
			}
			m.Separator()
			if m.Item("Settings").Shortcut(ui.Cmd, ui.KeyComma).Chosen() {
				a.openPage("settings")
			}
			if m.Item("Close window").Chosen() && a.win != nil {
				a.win.Close()
			}
		case "Edit":
			m.EditItems()
			m.Separator()
			if m.Item("Search chats").Shortcut(ui.Cmd, ui.KeyF).Chosen() {
				a.openPage("search")
			}
		case "View":
			if m.Item("Toggle sidebar").Checked(a.sidebarOpen).Shortcut(ui.Cmd, ui.KeyB).Chosen() {
				a.toggleSidebar()
			}
			if m.Item("Toggle right panel").Checked(a.dockOpen).Shortcut(ui.Cmd, ui.KeyJ).Chosen() {
				a.toggleDock()
			}
			for i, label := range []string{"Changes", "Plan", "Terminal", "Context"} {
				if m.Item(label).Chosen() {
					a.openPage("chat")
					a.openDock(i)
				}
			}
			m.Separator()
			if m.Item("Command palette").Shortcut(ui.Cmd, ui.KeyK).Chosen() {
				a.openPalette()
			}
		case "Help":
			if m.Item("Keyboard shortcuts").Chosen() {
				a.settingsTab = 4
				a.openPage("settings")
			}
			if m.Item("About nulo").Chosen() {
				a.settingsTab = 5
				a.openPage("settings")
			}
		}
	})
}

func (a *app) pageHeader(c *ui.Context, title string, actions func()) {
	p := a.pal()
	ui.Row(c).FillWidth().Height(48).Padding(0, 22).Gap(10).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
		ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(p.text).Grow(1)
		if actions != nil {
			actions()
		}
	})
}

func (a *app) workspacePage(c *ui.Context, s *session) {
	p := a.pal()
	ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Clip().Radius(14, 0, 0, 0).
		Border(1, p.line).Background(p.surface).Children(func() {
		switch a.destination() {
		case "projects":
			a.projectsPage(c)
		case "scheduled":
			a.pageHeader(c, "Scheduled", nil)
			ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
				ui.Text(c, "Scheduled tasks").FontSize(20).FontWeight(600).TextColor(p.text)
				ui.Text(c, "Scheduled task workflows are not available yet.").FontSize(13).TextColor(p.text3)
			})
		case "plugins":
			a.pageHeader(c, "Plugins", nil)
			ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
				ui.Column(c).WidthPercent(100).MaxWidth(940).AlignSelf(ui.Center).Padding(30, 32).Children(func() {
					a.settingsCapabilities(c, s)
				})
			})
		case "settings":
			ui.Row(c).FillWidth().Height(48).Padding(0, 12).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(p.line.Alpha(0.55)).Children(func() {
				ui.Spacer(c)
				a.iconButton(c, "x", "Close settings", false, a.closeSettingsPage)
			})
			ui.Scroll(c).Key(fmt.Sprintf("settings-content-%d", a.settingsTab)).Grow(1).MinHeight(0).Children(func() {
				ui.Column(c).WidthPercent(100).MaxWidth(728).AlignSelf(ui.Center).Padding(64, 28, 32, 28).Children(func() {
					a.settingsContent(c, s)
				})
			})
		}
	})
}

func (a *app) openSearchResult(s *session) {
	a.selectSession(s.ID)
	query := strings.ToLower(strings.TrimSpace(a.search))
	if query == "" {
		return
	}
	for index, msg := range s.Messages {
		if strings.Contains(strings.ToLower(messageSearchText(msg)), query) {
			a.revealSession, a.revealMessage = s.ID, index
			a.scrollToEnd = false
			return
		}
	}
}

func messageSearchText(msg message) string {
	var text strings.Builder
	text.WriteString(msg.Text)
	for _, block := range msg.Blocks {
		for _, value := range []string{block.Text, block.Title, block.Output, block.Command} {
			text.WriteByte(' ')
			text.WriteString(value)
		}
	}
	return text.String()
}

func searchExcerpt(text, query string) string {
	text = strings.Join(strings.Fields(text), " ")
	at := strings.Index(strings.ToLower(text), strings.ToLower(strings.TrimSpace(query)))
	start := max(0, at-50)
	for start > 0 && !utf8.RuneStart(text[start]) {
		start--
	}
	end := min(len(text), start+190)
	for end < len(text) && !utf8.RuneStart(text[end]) {
		end++
	}
	excerpt := text[start:end]
	if start > 0 {
		excerpt = "…" + excerpt
	}
	if end < len(text) {
		excerpt += "…"
	}
	return excerpt
}

func (a *app) projectsPage(c *ui.Context) {
	p := a.pal()
	a.pageHeader(c, "Projects", func() {
		if a.archivedCount() > 0 && a.smallButton(c, "Archived chats").Clicked() {
			a.openArchivedChats()
		}
		if a.host != nil && a.win != nil && a.smallButton(c, "Open project…").Clicked() {
			a.pickProject()
		}
	})
	ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(880).AlignSelf(ui.Center).Padding(28, 30).Gap(18).Children(func() {
			ui.Text(c, "Your workspaces").FontSize(24).FontWeight(600).TextColor(p.text)
			ui.Text(c, "Continue a chat, start a task, or open a local workspace.").FontSize(13).TextColor(p.text3)
			visible := 0
			for _, group := range a.projects {
				g := group
				if a.projectHidden(g) {
					continue
				}
				visible++
				chats := a.projectChats(g.Key)
				ui.Column(c).FillWidth().Padding(18).Gap(12).Radius(10).Border(1, p.line).Children(func() {
					collapsed := a.collapsedGroups[g.Key]
					ui.Row(c).FillWidth().Gap(9).AlignItems(ui.Center).Children(func() {
						toggle := ui.ButtonBase(c).Grow(1).Height(28).Padding(0, 4).Gap(8).Radius(5).
							Justify(ui.Start).Label(chooser(collapsed, "Expand project "+g.Name, "Collapse project "+g.Name))
						if toggle.Hovered() {
							toggle.Background(p.hover)
						}
						if toggle.Clicked() {
							a.collapsedGroups[g.Key] = !collapsed
						}
						toggle.Children(func() {
							a.icon(c, chooser(collapsed, "chevron-right", "chevron-down"), 12, p.text4)
							a.icon(c, "folder", 18, p.text3)
							ui.Text(c, strings.ToLower(g.Name)).FontSize(16).FontWeight(600).TextColor(p.text).Grow(1)
						})
						if g.CWD != "" && a.smallButton(c, "Remove "+g.Name+" from projects").Clicked() {
							a.beginRemoveWorkspace(g)
						}
						if a.smallButton(c, "New chat in "+g.Name).Clicked() {
							a.newSessionFor(g)
							a.openPage("chat")
						}
					})
					path := g.CWD
					if path == "" {
						path = filepath.Join("~", strings.ToLower(g.Name))
					}
					ui.Text(c, path).FontSize(12).TextColor(p.text4).SingleLine()
					ui.Text(c, fmt.Sprintf("%s · %d chats", g.Branch, len(chats))).FontSize(12).TextColor(p.text3)
					if collapsed {
						return
					}
					for _, s := range chats {
						chat := s
						b := ui.ButtonBase(c).FillWidth().Height(32).Padding(0, 8).Gap(8).Radius(5).Justify(ui.Start).
							Label("Continue " + chat.Title)
						if b.Hovered() {
							b.Background(p.hover)
						}
						if b.Clicked() {
							a.selectSession(chat.ID)
							a.openPage("chat")
						}
						b.ContextMenu(func(m *ui.Menu) { a.sessionMenu(c, m, chat) })
						b.Children(func() {
							ui.Text(c, chat.Title).FontSize(13).TextColor(p.text2).Grow(1).SingleLine()
							if a.sessionFlags[chat.ID].Pinned {
								a.icon(c, "pin", 11, p.text4)
							}
							if chat.Env == "Worktree" {
								ui.Text(c, chat.Branch).FontSize(11).TextColor(p.text4).SingleLine()
							}
							ui.Text(c, chat.Updated).FontSize(11).TextColor(p.text4)
						})
					}
				})
			}
			if visible == 0 {
				ui.Text(c, "Open a folder to add a project. Saved chats remain available in Search.").FontSize(13).TextColor(p.text3)
			}
		})
	})
}
