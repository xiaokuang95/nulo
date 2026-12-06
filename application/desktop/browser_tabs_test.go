package main

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSplitTerminalTabSurvivesFullViewRoundTrip(t *testing.T) {
	for _, width := range []int{1280, 880} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := newFixtureApp()
			a.newSession()
			tt := ui.NewTester(a.view, width, 620)
			tt.SetTitleBar(ui.TitleBar{})
			tt.Frame()
			if err := tt.Click("Open Terminal"); err != nil {
				t.Fatal(err)
			}
			if a.dockOpen || a.dockDrawer || !tt.HasText("Select terminal tab") || tt.HasText("Browser address") || !tt.HasText("Message nulo") {
				t.Fatalf("split Terminal opened a dock instead of replacing the browser: %v", tt.Texts())
			}
			for _, label := range []string{"Open new browser tab", "Select terminal tab", "Expand browser", "Exit full view"} {
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			if !tt.HasText("Select terminal tab") || !tt.HasText("Select browser tab") || tt.HasText("Browser address") || a.focusTerminalID != a.activeID || a.focusComposer {
				t.Fatalf("full-view exit lost terminal selection or focus: %v", tt.Texts())
			}
			previousRight := float32(0)
			for _, label := range []string{"Select terminal tab", "Close terminal tab", "Select browser tab", "Close browser tab", "Open new browser tab", "Expand browser", "Toggle browser sidebar"} {
				r, ok := tt.Find(label)
				if !ok || r.W < 20 || r.H < 20 || r.X < previousRight || r.X+r.W > float32(width) {
					t.Errorf("split action %q overlaps or escapes viewport: %+v", label, r)
				}
				previousRight = r.X + r.W
			}
			for _, label := range []string{"Close browser tab", "Close terminal tab"} {
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			if !tt.HasText("Browser address") || tt.HasText("Select terminal tab") {
				t.Fatalf("closing split terminal did not restore browser: %v", tt.Texts())
			}
		})
	}
}

func TestBrowserTerminalTabBelongsToItsChat(t *testing.T) {
	a := newFixtureApp()
	a.newSession()
	firstID := a.activeID
	tt := ui.NewTester(a.view, 1280, 820)
	tt.SetTitleBar(ui.TitleBar{})
	tt.Frame()
	for _, label := range []string{"Expand browser", "Open Terminal", "Open new browser tab"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	a.newSession()
	secondID := a.activeID
	tt.Frame()
	if tt.HasText("Select terminal tab") || !tt.HasText("Browser address") {
		t.Fatalf("new chat inherited another chat's terminal tab: %v", tt.Texts())
	}
	if err := tt.Click("Open Terminal"); err != nil {
		t.Fatal(err)
	}
	a.selectSession(firstID)
	tt.Frame()
	if !tt.HasText("Select terminal tab") || !tt.HasText("Select browser tab") || !tt.HasText("Browser address") {
		t.Fatalf("first chat did not restore its tab selection: %v", tt.Texts())
	}
	a.selectSession(secondID)
	tt.Frame()
	if !tt.HasText("Select terminal tab") || tt.HasText("Select browser tab") || tt.HasText("Browser address") {
		t.Fatalf("second chat did not retain its independent terminal selection: %v", tt.Texts())
	}
	if err := tt.Click("Close terminal tab"); err != nil {
		t.Fatal(err)
	}
	a.selectSession(firstID)
	tt.Frame()
	if !tt.HasText("Select terminal tab") || !tt.HasText("Select browser tab") {
		t.Fatal("closing the second chat's terminal closed the first chat's tab")
	}
}

func TestFullViewChatSelectionBelongsToItsChat(t *testing.T) {
	a := newFixtureApp()
	a.newSession()
	tt := ui.NewTester(a.view, 1280, 820)
	tt.SetTitleBar(ui.TitleBar{})
	tt.Frame()
	for _, label := range []string{"Expand browser", "Open Terminal"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	firstID := a.activeID
	a.newSession()
	secondID := a.activeID
	tt.Frame()
	if err := tt.Click("Select chat tab"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Second chat draft")
	a.selectSession(firstID)
	tt.Frame()
	if !tt.HasText("Run a command in this session…") || tt.HasText("Message nulo") || a.focusTerminalID != firstID {
		t.Fatalf("another chat's Chat selection hid the first terminal: %v", tt.Texts())
	}
	a.selectSession(secondID)
	tt.Frame()
	if tt.HasText("Run a command in this session…") || !tt.HasText("Choose project") {
		t.Fatalf("returning to the second chat did not restore Chat selection: %v", tt.Texts())
	}
	tt.Type(" restored")
	if a.draft != "Second chat draft restored" {
		t.Fatalf("restored Chat did not focus its own draft: %q", a.draft)
	}
}

func TestWorkspaceTerminalIsNotMountedInDock(t *testing.T) {
	for _, width := range []int{1280, 880} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := newFixtureApp()
			a.newSession()
			tt := ui.NewTester(a.view, width, 620)
			tt.SetTitleBar(ui.TitleBar{})
			tt.Frame()
			if err := tt.Click("Open Terminal"); err != nil {
				t.Fatal(err)
			}
			a.openDock(0)
			tt.Frame()
			if err := tt.Click("Terminal"); err != nil {
				t.Fatal(err)
			}
			count := 0
			for _, text := range tt.Texts() {
				if text == "Run a command in this session…" {
					count++
				}
			}
			if count != 1 || a.dockOpen || a.dockDrawer || a.focusTerminalID != a.activeID {
				t.Fatalf("dock Terminal did not return to the single workspace terminal: count=%d open=%v drawer=%v", count, a.dockOpen, a.dockDrawer)
			}
			// Session recovery can restore this combination without calling openDock.
			a.dockOpen, a.dockTab = true, 2
			a.dockDrawer = width < 1180
			tt.Frame()
			tt.Frame()
			if a.dockOpen || a.dockDrawer || !tt.HasText("Run a command in this session…") {
				t.Fatal("restored dock state did not return to the workspace terminal")
			}
		})
	}
}

func TestClosingWorkspaceTerminalDoesNotRestartFromStaleDock(t *testing.T) {
	opts := recoveryTestOptions(t)
	a := newAppWithHost(opts)
	defer a.closeHost()
	s := a.active()
	// Keep startup deterministic without loading a platform terminal library.
	s.CWD = ""
	a.terminalErrs = map[string]string{s.ID: "cached startup failure"}
	a.openBrowserTerminal(s)
	a.openDock(0)
	tt := ui.NewTester(a.view, 1280, 820)
	tt.SetTitleBar(ui.TitleBar{})
	tt.Frame()
	a.dockTab = 2
	if err := tt.Click("Close terminal tab"); err != nil {
		t.Fatal(err)
	}
	if cached := a.terminalErrs[s.ID]; cached != "" {
		t.Fatalf("the closed dock attempted to restart the terminal: %q", cached)
	}
	if a.dockOpen || a.dockDrawer || a.terminals[s.ID] != nil {
		t.Fatal("closing the workspace terminal left a hidden terminal or dock")
	}
}
