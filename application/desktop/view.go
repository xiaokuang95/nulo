package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *app) view(c *ui.Context) {
	p := a.pal()
	c.SetTheme(p.theme())
	if a.pendingToast != "" {
		c.Toast(a.pendingToast)
		a.pendingToast = ""
	}

	w, _ := c.Size()
	a.lastWidth = w
	a.fitDockWidth(w)
	a.ensureNavigation()
	a.shortcuts(c)
	s := a.active()
	if s == nil {
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, "No sessions").Bold()
		})
		return
	}

	bar := c.TitleBar()
	fullBrowserView := a.destination() == "chat" && a.browserExpanded
	sidebarVisible := a.sidebarOpen && w >= 900 && !fullBrowserView
	dockVisible := a.destination() == "chat" && a.dockOpen && w >= 1180 && !fullBrowserView
	a.mainViewWidth = w
	if sidebarVisible {
		a.mainViewWidth -= sidebarWidth
	} else if !fullBrowserView && a.destination() == "chat" && w >= 900 {
		a.mainViewWidth -= sidebarRailWidth
	}
	if dockVisible {
		a.mainViewWidth -= a.dockWidth
	}

	sidebarDrawerOpen, dockDrawerOpen := a.sidebarDrawer, a.dockDrawer
	ui.Column(c).Fill().Background(p.bg).Children(func() {
		if !fullBrowserView {
			a.titlebar(c, s, bar, sidebarDrawerOpen, dockDrawerOpen)
		}
		ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			if fullBrowserView {
				a.browserFullView(c, s)
				return
			}
			if sidebarVisible {
				if a.destination() == "settings" {
					a.settingsNav(c)
				} else {
					a.sidebar(c, s)
				}
			} else if a.destination() == "chat" && w >= 900 {
				a.sidebarRail(c)
			}
			if a.destination() == "chat" || a.destination() == "search" {
				a.main(c, s)
			} else {
				a.workspacePage(c, s)
			}
			if dockVisible && a.dockOpen && !a.browserExpanded {
				a.dock(c, s, a.dockWidth)
			}
		})
		if !fullBrowserView {
			a.drawers(c, s)
		}
	})

	a.overlays(c, s)
}

func (a *app) drawers(c *ui.Context, s *session) {
	w, _ := c.Size()
	if w < 900 && a.sidebarDrawer {
		back := ui.ButtonBase(c).Absolute().Top(max(34, c.TitleBar().Height)).Left(0).Right(0).Bottom(0).
			Justify(ui.Start).Background(ui.RGBA(0, 0, 0, 0.42)).Label("Close sidebar")
		back.Children(func() {
			panel := ui.ButtonBase(c).Width(sidebarWidth).FillHeight().
				Background(ui.Transparent).Label("Sidebar")
			panel.Children(func() {
				if a.destination() == "settings" {
					a.settingsNav(c)
				} else {
					a.sidebar(c, s)
				}
			})
		})
		if back.Clicked() {
			a.sidebarDrawer = false
		}
	}
	if a.destination() == "chat" && w < 1180 && a.dockDrawer {
		back := ui.ButtonBase(c).Absolute().Top(max(34, c.TitleBar().Height)).Left(0).Right(0).Bottom(0).
			Justify(ui.End).Background(ui.RGBA(0, 0, 0, 0.42)).Label("Close review dock")
		back.Children(func() {
			dw := a.dockWidth
			if dw < 360 {
				dw = 360
			}
			if dw > w-48 {
				dw = w - 48
			}
			panel := ui.ButtonBase(c).Width(dw).FillHeight().
				Background(ui.Transparent).Label("Review dock")
			panel.Children(func() { a.dock(c, s, dw) })
		})
		if back.Clicked() {
			a.dockDrawer = false
		}
	}
}

func (a *app) shortcuts(c *ui.Context) {
	if c.Shortcut(ui.Cmd, ui.KeyK) {
		a.openPalette()
	}
	if c.Shortcut(ui.Cmd, ui.KeyN) {
		a.newSession()
	}
	if c.Shortcut(ui.Cmd, ui.KeyB) {
		a.toggleSidebar()
	}
	if c.Shortcut(ui.Cmd, ui.KeyJ) {
		a.toggleDock()
	}
	if c.Shortcut(ui.Cmd, ui.KeyComma) {
		if a.destination() == "settings" {
			a.closeSettingsPage()
		} else {
			a.openPage("settings")
		}
	}
	if c.Shortcut(ui.Cmd, ui.KeyF) {
		a.openPage("search")
	}
	if c.Shortcut(ui.Alt, ui.KeyLeft) {
		a.navigateHistory(-1)
	}
	if c.Shortcut(ui.Alt, ui.KeyRight) {
		a.navigateHistory(1)
	}
	if c.Shortcut(ui.Cmd, ui.KeyO) {
		a.pickProject()
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyD) {
		a.openDock(0)
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyP) {
		a.openDock(1)
	}
	if c.Shortcut(ui.Shift, ui.KeyTab) {
		a.cycleApproval()
	}
	if a.sidebarDrawer && c.Shortcut(0, ui.KeyEscape) {
		a.sidebarDrawer = false
		return
	}
	if a.dockDrawer && a.dockTab != 2 && c.Shortcut(0, ui.KeyEscape) {
		a.dockDrawer = false
		return
	}
	if a.commentRow >= 0 && c.Shortcut(0, ui.KeyEscape) {
		a.cancelLineComment()
		return
	}
	if a.messageEditID != "" && c.Shortcut(0, ui.KeyEscape) {
		a.cancelMessageEdit(true)
		return
	}
	if a.destination() == "settings" && !a.configOpen && !a.providerFormOpen && !a.modelFormOpen && !a.mcpFormOpen && !a.skillFormOpen && !a.keyOpen && c.Shortcut(0, ui.KeyEscape) {
		a.closeSettingsPage()
		return
	}
	if !a.anyOverlayOpen() && c.Shortcut(0, ui.KeyEscape) {
		if s := a.active(); s != nil && s.Status == "running" {
			a.stopSession(s)
		}
	}
}

func (a *app) titlebar(c *ui.Context, s *session, bar ui.TitleBar, sidebarDrawerOpen, dockDrawerOpen bool) {
	p := a.pal()
	height := float32(37)
	if bar.Height > height {
		height = bar.Height
	}
	left := max(bar.Left+10, 12)
	right := max(bar.Right+10, 10)
	row := ui.Row(c).Height(height).FillWidth().Padding(0, right, 0, left).
		Gap(8).AlignItems(ui.Center).Background(p.bg).DragWindow()
	row.Children(func() {
		sidebarActive := a.sidebarOpen
		if a.lastWidth < 900 {
			sidebarActive = sidebarDrawerOpen
		}
		a.iconButton(c, "panel-left", shortcutLabel("Toggle sidebar · ⌘B"), sidebarActive, func() {
			if a.lastWidth < 900 {
				a.sidebarDrawer = !sidebarDrawerOpen
				a.dockDrawer = false
				return
			}
			a.toggleSidebar()
		})
		for _, direction := range []struct {
			icon, label string
			delta       int
		}{{"arrow-left", "Back", -1}, {"arrow-right", "Forward", 1}} {
			d := direction
			available := a.navigation.index+d.delta >= 0 && a.navigation.index+d.delta < len(a.navigation.entries)
			b := ui.ButtonBase(c).Size(26, 26).Radius(5).Label(d.label).Tooltip(d.label).Disabled(!available)
			if b.Hovered() && available {
				b.Background(p.hover)
			}
			b.Children(func() { a.icon(c, d.icon, 14, chooser(available, p.text3, p.text4.Alpha(0.4))) })
			if b.Clicked() {
				a.navigateHistory(d.delta)
			}
		}
		for _, title := range []string{"File", "Edit", "View", "Help"} {
			a.desktopMenu(c, title)
		}
		ui.Spacer(c)
		if a.lastWidth < 1180 && (a.destination() == "chat" || a.destination() == "search") {
			a.iconButton(c, "panel-right", shortcutLabel("Toggle right panel · ⌘J"), dockDrawerOpen, a.toggleDock)
		}
	})
}

type projectGroup struct {
	Key      string
	Name     string
	Letter   string
	Tint     string
	Branch   string
	CWD      string
	Sessions []*session
}

var projectDefs = []projectGroup{
	{Key: "nulo", Name: "NULO", Letter: "N", Tint: "green", Branch: "main"},
	{Key: "dotfiles", Name: "DOTFILES", Letter: "D", Tint: "blue", Branch: "main"},
	{Key: "pi-lab", Name: "PI-LAB", Letter: "P", Tint: "violet", Branch: "experiment/codemode"},
}

func (a *app) sidebarRail(c *ui.Context) {
	p := a.pal()
	ui.Column(c).Width(sidebarRailWidth).Shrink(0).FillHeight().Padding(7, 5).
		Background(p.sidebar).BorderWidth(0, 1, 0, 0).BorderColor(p.line).Children(func() {
		a.iconButton(c, "search", "Search chats", false, func() { a.openPage("search") })
		ui.Box(c).Height(10)
		a.iconButton(c, "compose", "New chat", true, a.newSession)
		ui.Spacer(c)
		a.iconButton(c, "settings", "Settings", false, func() {
			a.settingsTab = 0
			a.openPage("settings")
		})
	})
}

func (a *app) sidebar(c *ui.Context, active *session) {
	p := a.pal()
	side := ui.Column(c).Width(sidebarWidth).Shrink(0).FillHeight().Background(p.sidebar).
		BorderWidth(0, 1, 0, 0).BorderColor(p.line)
	side.Children(func() {
		ui.Column(c).Padding(8, 8, 4, 8).Gap(0).Children(func() {
			ui.Row(c).FillWidth().Height(44).Padding(0, 8).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Grow(1).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "Codex").FontSize(18).FontWeight(600).TextColor(p.text)
					a.icon(c, "chevron-down", 11, p.text3)
				})
				a.iconButton(c, "search", "Search chats", false, func() { a.openPage("search") })
			})
			a.sidebarNavButton(c, "compose", "New chat", "New session", "⌘N", a.newSession)
			a.sidebarNavButton(c, "clock", "Scheduled", "Scheduled", "", func() { a.openPage("scheduled") })
			a.sidebarNavButton(c, "grid", "Plugins", "Plugins", "", func() { a.openPage("plugins") })
		})

		ui.Scroll(c).Grow(1).Padding(8, 8, 8, 8).Children(func() {
			ui.Row(c).FillWidth().Height(30).Padding(0, 8).Gap(4).AlignItems(ui.Center).Children(func() {
				projects := ui.ButtonBase(c).Grow(1).Height(28).Padding(0, 0).Justify(ui.Start).
					Label("Projects")
				if projects.Hovered() {
					projects.Background(p.hover)
				}
				if projects.Clicked() {
					a.openPage("projects")
				}
				projects.Children(func() {
					ui.Text(c, "Projects").FontSize(12).TextColor(p.text3).Grow(1)
					a.icon(c, "chevron-down", 11, p.text4)
				})
				a.iconButton(c, "sliders", "Organize projects", false, func() { a.openPage("projects") })
				a.iconButton(c, "plus", "Add project", false, a.pickProject)
			})
			visibleProjects := 0
			for _, group := range a.projects {
				g := group
				if a.projectHidden(g) {
					continue
				}
				visibleProjects++
				a.sidebarProjectRow(c, g)
			}
			if visibleProjects == 0 {
				ui.Text(c, "No projects").FontSize(12).TextColor(p.text4).Margin(8, 8, 12, 8)
			}

			ui.Row(c).FillWidth().Height(30).Padding(0, 8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Recents").FontSize(12).TextColor(p.text3)
			})
			a.sessionTree(c, active)
		})

		ui.Column(c).Padding(8).Children(func() {
			a.sidebarFooterButton(c, "settings", "Settings", "", func() {
				a.settingsTab = 0
				a.openPage("settings")
			})
		})
	})
}

func (a *app) sidebarProjectRow(c *ui.Context, g projectGroup) {
	p := a.pal()
	row := ui.Row(c).FillWidth().Height(30).Padding(0, 8).Gap(7).AlignItems(ui.Center).Radius(6)
	if row.Hovered() {
		row.Background(p.hover)
	}
	row.Children(func() {
		open := ui.ButtonBase(c).Grow(1).Height(28).Padding(0, 0).Gap(7).
			Justify(ui.Start).Label("Open project " + g.Name)
		if open.Hovered() {
			open.Background(p.hover)
		}
		if open.Clicked() {
			chats := a.projectChats(g.Key)
			if len(chats) > 0 {
				a.selectSession(chats[0].ID)
				a.openPage("chat")
			} else {
				a.openPage("projects")
			}
		}
		open.Children(func() {
			a.icon(c, "folder", 13, p.text4)
			ui.Text(c, strings.ToLower(g.Name)).FontSize(12).TextColor(p.text2).Grow(1).SingleLine()
		})
		add := ui.ButtonBase(c).Size(22, 22).Radius(5).Label("New chat in " + g.Name).Tooltip("New chat")
		if add.Hovered() {
			add.Background(p.surface2)
		}
		if add.Clicked() {
			a.newSessionFor(g)
			a.openPage("chat")
		}
		add.Children(func() { a.icon(c, "plus", 12, p.text4) })
	})
}

func (a *app) sidebarNavButton(c *ui.Context, icon, title, label, shortcut string, onClick func()) ui.Element {
	p := a.pal()
	b := ui.ButtonBase(c).FillWidth().Height(32).Padding(0, 8).Gap(9).Radius(6).
		Justify(ui.Start).Label(label)
	if (label == "Plugins" && a.destination() == "plugins") || b.Hovered() {
		b.Background(p.hover)
	}
	if b.Clicked() && onClick != nil {
		onClick()
	}
	b.Children(func() {
		a.icon(c, icon, 15, p.text3)
		ui.Text(c, title).FontSize(13).TextColor(p.text2).Grow(1).SingleLine()
		if shortcut != "" && b.Hovered() {
			ui.Text(c, shortcutLabel(shortcut)).Font("monospace").FontSize(10).TextColor(p.text4).SingleLine()
		}
	})
	return b
}

func (a *app) filterRow(c *ui.Context) {
	p := a.pal()
	all, active, review := a.filterCounts()
	labels := []string{"All", "Active", "Review", "Archived"}
	counts := []int{all, active, review, a.archivedCount()}
	ui.Row(c).FillWidth().Gap(4).Children(func() {
		for i := range labels {
			idx := i
			b := ui.ButtonBase(c).Height(24).Padding(0, 6).Gap(5).Radius(5).
				Background(ui.Transparent).Label(labels[i])
			if a.filter == i {
				b.Background(p.accentSoft)
			} else if b.Hovered() {
				b.Background(p.hover)
			}
			if b.Clicked() {
				a.filter = i
			}
			b.Children(func() {
				color := p.text4
				if a.filter == idx {
					color = p.accent
				}
				ui.Text(c, strings.ToUpper(labels[idx])).Font("monospace").FontSize(10).
					TextColor(color).LetterSpacing(0.4).SingleLine()
				ui.Textf(c, "%d", counts[idx]).Font("monospace").FontSize(10).TextColor(color).SingleLine()
			})
		}
	})
}

func (a *app) sessionTree(c *ui.Context, active *session) {
	p := a.pal()
	chats := a.sidebarSessions()
	if len(chats) == 0 {
		ui.Column(c).Padding(18, 16).Gap(5).Children(func() {
			ui.Text(c, "No chats yet").FontSize(12).TextColor(p.text3)
		})
		return
	}
	for _, s := range chats {
		indent := s.ForkOf != "" && s.ForkOf != s.ID
		a.sessionRow(c, s, s.ID == active.ID, indent)
	}
}

func groupOrder(s *session) int {
	if strings.HasPrefix(s.ID, "new-") || strings.HasPrefix(s.ID, "fork-") {
		return -1
	}
	switch s.ID {
	case "s1":
		return 0
	case "s2":
		return 1
	case "s9":
		return 2
	case "s3":
		return 3
	case "s4":
		return 4
	case "s5":
		return 5
	}
	return 20
}

func (a *app) projectHead(c *ui.Context, g projectGroup, collapsed bool) {
	p := a.pal()
	head := ui.Row(c).FillWidth().Height(25).AlignItems(ui.Center).Radius(5)
	if head.Hovered() {
		head.Background(p.hover)
	}
	head.Children(func() {
		toggle := ui.ButtonBase(c).Grow(1).Height(25).Padding(0, 8).Gap(7).Radius(5).
			Justify(ui.Start).Label(g.Name)
		if toggle.Clicked() {
			a.collapsedGroups[g.Key] = !a.collapsedGroups[g.Key]
		}
		toggle.ContextMenu(func(m *ui.Menu) { a.projectMenu(m, g) })
		toggle.Children(func() {
			if collapsed {
				a.icon(c, "chevron-right", 10, p.text4)
			} else {
				a.icon(c, "chevron-down", 10, p.text4)
			}
			a.icon(c, "folder", 13, p.text4)
			ui.Text(c, strings.ToLower(g.Name)).FontSize(12).TextColor(p.text3).Grow(1).SingleLine()
			ui.Textf(c, "%d", len(g.Sessions)).Font("monospace").FontSize(10).TextColor(p.text4)
		})

		add := ui.ButtonBase(c).Size(22, 22).Radius(5).
			Label("New session in " + g.Name).Tooltip("New session in " + g.Name)
		if add.Hovered() {
			add.Background(p.surface2)
		}
		if add.Clicked() {
			a.newSessionFor(g)
		}
		add.Children(func() {
			if head.Hovered() || add.Hovered() {
				a.icon(c, "plus", 12, p.text4)
			}
		})
	})
}

func (a *app) sessionRow(c *ui.Context, s *session, active, indent bool) {
	p := a.pal()
	row := ui.ButtonBase(c).Key("session-"+s.ID).FillWidth().Height(32).Padding(0, 9).Gap(7).
		Radius(8).Justify(ui.Start).AlignItems(ui.Center).Label(s.Title)
	if active && a.destination() == "chat" {
		row.Background(p.surface3)
	} else if row.Hovered() {
		row.Background(p.hover)
	}
	if row.Clicked() {
		a.selectSession(s.ID)
		a.openPage("chat")
	}
	row.ContextMenu(func(m *ui.Menu) { a.sessionMenu(c, m, s) })
	row.Children(func() {
		if indent {
			thread := ui.Column(c).Width(14).FillHeight().Padding(0, 0, 0, 6).Children(func() {
				ui.Box(c).Width(1).Grow(1).Background(p.line).Margin(2, 0, 0, 0)
			})
			thread.Children(func() {
				a.icon(c, "corner", 12, p.text4).Margin(12, 0, 0, 0)
			})
		}
		if s.Status == "awaiting" || s.Status == "running" || s.Status == "error" {
			a.statusDot(c, s.Status, 5)
		}
		ui.Text(c, s.Title).FontSize(13).TextColor(chooser(active, p.text, p.text2)).Grow(1).MinWidth(0).SingleLine()
		if a.sessionFlags[s.ID].Pinned {
			a.icon(c, "pin", 11, p.text4)
		}
		ui.Text(c, s.Updated).FontSize(11).TextColor(p.text4).SingleLine()
		if s.ForkOf != "" {
			a.icon(c, "fork", 11, p.text4)
		}
		if count := a.forkCount(s.ID); count > 0 {
			badge := ui.Box(c).Height(16).Padding(0, 4).Radius(4).Background(p.surface2).Center()
			badge.Children(func() {
				ui.Textf(c, "%d", count).Font("monospace").FontSize(9).TextColor(p.text4)
			})
		}
	})
}

func (a *app) hasFork(id string) bool { return a.forkCount(id) > 0 }

func (a *app) forkCount(id string) int {
	count := 0
	for _, s := range a.sessions {
		if s.ForkOf == id {
			count++
		}
	}
	return count
}

func (a *app) sidebarFooterButton(c *ui.Context, icon, label, right string, onClick func()) {
	p := a.pal()
	b := ui.ButtonBase(c).FillWidth().Height(31).Padding(0, 16).Gap(8).Radius(4).
		Justify(ui.Start).Label(label)
	if b.Hovered() {
		b.Background(p.hover)
	}
	if b.Clicked() {
		onClick()
	}
	b.Children(func() {
		a.icon(c, icon, 15, p.text2)
		ui.Text(c, label).FontSize(13).TextColor(p.text2).Grow(1).SingleLine()
		if right != "" {
			ui.Text(c, right).Font("monospace").FontSize(9).TextColor(p.text4).SingleLine()
		}
	})
}

func chooser[T any](cond bool, a, b T) T {
	if cond {
		return a
	}
	return b
}
