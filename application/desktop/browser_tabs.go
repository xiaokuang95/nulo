package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Live tabs belong to a chat. Shell processes are not restored on app restart.
type browserTabState struct {
	TerminalOpen   bool
	TerminalActive bool
	BrowserOpen    bool
	ChatActive     bool

	View         *mygo.WebView
	Address      string
	CommittedURL string
	Error        string
	HasPage      bool
	Editing      bool
	dispose      func()
}

func (a *app) focusBrowserTerminal(s *session) {
	s.browserTabs.ChatActive = false
	s.browserTabs.TerminalActive = true
	a.focusComposer = false
	a.focusTerminalID = s.ID
}

func (a *app) browserWorkspaceTabs(c *ui.Context, s *session, width float32) {
	p := a.pal()
	tabs := &s.browserTabs
	if tabs.TerminalOpen {
		tab := ui.Row(c).Width(width).Height(30).Shrink(0).Padding(0, 4).Gap(2).Radius(8).AlignItems(ui.Center)
		if tabs.TerminalActive && !tabs.ChatActive {
			tab.Background(chooser(p.dark, p.surface2, ui.Hex("#f2f3f3")))
		}
		tab.Children(func() {
			terminal := ui.ButtonBase(c).Grow(1).MinWidth(0).Height(30).Padding(0, 6).Gap(8).Radius(6).
				Label("Select terminal tab")
			if terminal.Hovered() {
				terminal.Background(p.hover)
			}
			if terminal.Clicked() {
				a.focusBrowserTerminal(s)
			}
			terminal.Children(func() {
				a.icon(c, "terminal-window", 13, p.text3).Shrink(0)
				ui.Text(c, a.browserTerminalLabel(s)).FontSize(13).TextColor(p.text2).Grow(1).MinWidth(0).Clip().SingleLine()
			})
			close := ui.ButtonBase(c).Size(22, 22).Shrink(0).Radius(5).Label("Close terminal tab")
			if close.Hovered() {
				close.Background(p.hover)
			}
			if close.Clicked() {
				tabs.TerminalOpen = false
				tabs.TerminalActive = false
				a.closeTerminal(s.ID)
				if a.dockTab == 2 {
					a.closeDock()
				}
			}
			close.Children(func() { a.icon(c, "x", 11, p.text4) })
		})
	}
	if !tabs.TerminalOpen || tabs.BrowserOpen {
		tab := ui.Row(c).Width(width).Height(30).Shrink(0).Padding(0, 4).Gap(2).Radius(8).AlignItems(ui.Center).Label("New tab")
		if !tabs.ChatActive && !tabs.TerminalActive {
			tab.Background(chooser(p.dark, p.surface2, ui.Hex("#f2f3f3")))
		}
		tab.Children(func() {
			browser := ui.ButtonBase(c).Grow(1).MinWidth(0).Height(30).Padding(0, 6).Gap(8).Radius(6).
				Label("Select browser tab")
			if browser.Hovered() {
				browser.Background(p.hover)
			}
			if browser.Clicked() {
				tabs.ChatActive = false
				tabs.TerminalActive = false
				if !a.browserChatCollapsed {
					a.focusComposer = true
				}
			}
			browser.Children(func() {
				a.icon(c, "plus", 13, p.text3).Shrink(0)
				ui.Text(c, "New tab").FontSize(13).TextColor(p.text2).Grow(1).MinWidth(0).Clip().SingleLine()
			})
			close := ui.ButtonBase(c).Size(22, 22).Shrink(0).Radius(5).Label("Close browser tab")
			if close.Hovered() {
				close.Background(p.hover)
			}
			if close.Clicked() {
				a.closeBrowser(s)
				if tabs.BrowserOpen {
					tabs.BrowserOpen = false
					if tabs.TerminalOpen {
						a.focusBrowserTerminal(s)
					}
				}
			}
			close.Children(func() { a.icon(c, "x", 11, p.text4) })
		})
	}
	if tabs.TerminalOpen {
		newTab := ui.ButtonBase(c).Size(28, 30).Shrink(0).Radius(7).Label("Open new browser tab")
		if newTab.Hovered() {
			newTab.Background(p.hover)
		}
		if newTab.Clicked() {
			if !tabs.BrowserOpen {
				a.closeBrowser(s)
			}
			tabs.BrowserOpen = true
			tabs.TerminalActive = false
			tabs.ChatActive = false
			a.focusComposer = true
		}
		newTab.Children(func() { a.icon(c, "plus", 14, p.text3) })
	}
}
