package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// Keep existing tab identities: navigation history and SDK settings shortcuts
// can already refer to tabs 0 through 12.
const (
	settingsNotifications = 13 + iota
	settingsVoice
	settingsMiniPets
	settingsComputerUse
	settingsBrowser
	settingsArchivedChats
)

type settingsNavItem struct {
	label, icon string
	tab         int
}

type settingsNavGroup struct {
	title string
	items []settingsNavItem
}

var settingsNavGroups = []settingsNavGroup{
	{"App", []settingsNavItem{
		{"General", "settings", 0},
		{"Appearance", "sun", 3},
		{"Notifications", "bell", settingsNotifications},
		{"Voice", "microphone", settingsVoice},
		{"Configuration", "terminal-window", 6},
		{"Personalization", "sparkles", 7},
		{"Mini & Pets", "pet", settingsMiniPets},
		{"Keyboard shortcuts", "keyboard", 4},
	}},
	{"Data & Privacy", []settingsNavItem{
		{"Archived chats", "archive", settingsArchivedChats},
		{"Device storage", "folder", 12},
	}},
	{"Integrations", []settingsNavItem{
		{"Plugins", "at", 2},
		{"Computer use", "cursor", settingsComputerUse},
		{"Browser", "browser", settingsBrowser},
	}},
	{"Coding", []settingsNavItem{
		{"Hooks", "terminal", 10},
		{"Git", "git-branch", 8},
		{"Worktrees", "folder", 9},
	}},
}

func matchesSettingsSearch(query, group, label string) bool {
	text := strings.ToLower(group + " " + label)
	for _, word := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(text, word) {
			return false
		}
	}
	return true
}

func (a *app) selectSettingsTab(tab int) {
	a.settingsTab = tab
	a.sidebarDrawer = false
	a.recordNavigation("settings", a.activeID)
}

func (a *app) settingsNav(c *ui.Context) {
	p := a.pal()
	ui.Column(c).Key("settings-sidebar").Width(sidebarWidth).Shrink(0).FillHeight().Background(p.sidebar).Padding(0, 8, 0, 8).Children(func() {
		back := ui.ButtonBase(c).FillWidth().Height(32).Padding(0, 8).Gap(9).Radius(6).
			Justify(ui.Start).Label("Back to app")
		if back.Hovered() {
			back.Background(p.hover)
		}
		if back.Clicked() {
			a.closeSettingsPage()
		}
		back.Children(func() {
			a.icon(c, "arrow-left", 14, p.text3)
			ui.Text(c, "Back to app").FontSize(13).TextColor(p.text2)
		})
		ui.Row(c).FillWidth().Height(32).Shrink(0).Padding(0, 12).Gap(8).Margin(16, 0, 18, 0).
			Radius(20).Border(1, p.lineStrong).AlignItems(ui.Center).Children(func() {
			a.icon(c, "search", 14, p.text4)
			search := ui.TextInputBase(c, &a.settingsSearch).Grow(1).MinWidth(0).Height(30).FontSize(13).
				TextColor(p.text2).Placeholder("Search").Label("Search settings")
			// Consume this frame's input before filtering the list below.
			search.Changed()
		})
		ui.Scroll(c).Key("settings-navigation-list").Grow(1).MinHeight(0).FillWidth().Padding(0, 0, 20, 0).Children(func() {
			visibleGroups := 0
			for _, group := range settingsNavGroups {
				var items []settingsNavItem
				for _, item := range group.items {
					if matchesSettingsSearch(a.settingsSearch, group.title, item.label) {
						items = append(items, item)
					}
				}
				if len(items) == 0 {
					continue
				}
				top := float32(22)
				if visibleGroups == 0 {
					top = 0
				}
				visibleGroups++
				ui.Text(c, group.title).FontSize(13).FontWeight(500).TextColor(p.text4).Margin(top, 8, 10, 8)
				for _, item := range items {
					idx := item.tab
					selected := a.settingsTab == idx || (idx == 6 && (a.settingsTab == 1 || a.settingsTab == 5 || a.settingsTab == 11))
					b := ui.ButtonBase(c).Key(item.label).FillWidth().Height(31).Padding(0, 8).Gap(9).Radius(7).
						Justify(ui.Start).Label(item.label)
					if selected {
						b.Background(p.accentSoft)
					} else if b.Hovered() {
						b.Background(p.hover)
					}
					if b.Clicked() {
						a.selectSettingsTab(idx)
					}
					b.Children(func() {
						a.icon(c, item.icon, 15, p.text2)
						ui.Text(c, item.label).FontSize(13).TextColor(p.text2).SingleLine()
					})
				}
			}
			if visibleGroups == 0 {
				ui.Text(c, "No settings found").FontSize(13).TextColor(p.text4).Margin(0, 8)
			}
		})
	})
}

func (a *app) settingsNotificationsPage(c *ui.Context) {
	a.settingsHeading(c, "Notifications", "Notifications from this desktop app.")
	a.settingsGroup(c, "Desktop notifications", func() {
		a.settingRow(c, "Notify when a turn finishes", "Completion, approval and error notifications appear while the app is in the background.", func() {
			if a.smallButton(c, chooser(a.notifyDone, "On", "Off")).Clicked() {
				a.toggleNotifications()
			}
		})
	})
}

func (a *app) settingsUnavailable(c *ui.Context, title, detail string) {
	a.settingsHeading(c, title, detail)
	ui.Text(c, "Not available yet in this desktop app.").FontSize(13).TextColor(a.pal().text3)
}

func (a *app) settingsBrowserPage(c *ui.Context) {
	a.settingsHeading(c, "Browser", "The new-chat workspace includes a browser.")
	a.settingsGroup(c, "Browser workspace", func() {
		a.settingRow(c, "Open a new tab", "Browse HTTP and HTTPS pages from a new chat.", func() {
			if a.smallButton(c, "Open browser").Clicked() {
				a.newSession()
			}
		})
	})
}

func (a *app) settingsArchivedPage(c *ui.Context) {
	a.settingsHeading(c, "Archived chats", "Restore a chat to make it appear in the sidebar again.")
	count := 0
	for _, chat := range a.sessions {
		if !a.sessionFlags[chat.ID].Archived {
			continue
		}
		count++
		s := chat
		a.settingRow(c, s.Title, s.CWD, func() {
			if a.smallButton(c, "Restore "+s.Title).Clicked() {
				a.archiveSession(s, false)
			}
		})
	}
	if count == 0 {
		ui.Text(c, "No archived chats").FontSize(13).TextColor(a.pal().text3)
	}
}
