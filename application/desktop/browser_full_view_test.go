package main

import (
	"fmt"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBrowserFullViewReferenceGeometry(t *testing.T) {
	a := newFixtureApp()
	a.newSession()
	a.dockOpen = false
	tt := ui.NewTester(a.view, 1280, 820)
	tt.SetTitleBar(ui.TitleBar{})
	tt.Frame()
	if err := tt.Click("Expand browser"); err != nil {
		t.Fatal(err)
	}
	panel, panelOK := tt.Find("Floating chat")
	collapse, collapseOK := tt.Find("Collapse floating chat")
	if !panelOK || !collapseOK || collapse.X < panel.X || collapse.Y < panel.Y || collapse.Y+collapse.H > panel.Y+44 {
		t.Errorf("floating chat header or collapse control is misplaced: panel=%+v collapse=%+v", panel, collapse)
	}
	for _, want := range []struct {
		label      string
		x, y, w, h float32
	}{
		{"Browser address", 522, 272, 576, 50},
		{"Floating chat", 530, 705, 560, 100},
	} {
		r, ok := tt.Find(want.label)
		if !ok || math.Abs(float64(r.X-want.x)) > 3 || math.Abs(float64(r.Y-want.y)) > 3 ||
			math.Abs(float64(r.W-want.w)) > 3 || math.Abs(float64(r.H-want.h)) > 3 {
			t.Errorf("%s = %+v, want near (%v,%v,%v,%v)", want.label, r, want.x, want.y, want.w, want.h)
		}
	}
	for _, label := range []string{"Select chat tab", "Select browser tab", "Exit full view", "Collapse floating chat", "Message nulo", "Chat options", "Send message"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("full view missing %q: %v", label, tt.Texts())
		}
	}
}

func TestBrowserFullViewKeepsDraftAcrossCollapseAndTabs(t *testing.T) {
	for _, size := range [][2]int{{1280, 820}, {880, 620}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a := newFixtureApp()
			a.newSession()
			a.dockOpen = false
			a.active().browserTabs.Address = "https://example.test/retained"
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.SetTitleBar(ui.TitleBar{})
			tt.Frame()
			tt.Type("Before expand")
			for _, label := range []string{"Expand browser", "Collapse floating chat"} {
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			if tt.HasText("Message nulo") || !tt.HasText("Expand floating chat") || a.draft != "Before expand" {
				t.Fatalf("collapse lost draft or left editor visible: %q %v", a.draft, tt.Texts())
			}
			if err := tt.Click("Expand floating chat"); err != nil {
				t.Fatal(err)
			}
			tt.Type(" after reopen")
			if err := tt.Click("Select chat tab"); err != nil {
				t.Fatal(err)
			}
			if !tt.HasText("What should we build?") || tt.HasText("Browser address") || !tt.HasText("Exit full view") {
				t.Fatalf("Chat tab did not select the full chat: %v", tt.Texts())
			}
			tt.Type(" in chat")
			if err := tt.Click("Select browser tab"); err != nil {
				t.Fatal(err)
			}
			tt.Type(" back in browser")
			if a.draft != "Before expand after reopen in chat back in browser" || a.active().browserTabs.Address != "https://example.test/retained" {
				t.Fatalf("tabs lost focus or state: draft=%q address=%q", a.draft, a.active().browserTabs.Address)
			}
			panel, panelOK := tt.Find("Floating chat")
			input, inputOK := tt.Find("Message nulo")
			send, sendOK := tt.Find("Send message")
			if !panelOK || !inputOK || !sendOK || panel.X < 0 || panel.X+panel.W > float32(size[0]) ||
				panel.Y+panel.H > float32(size[1]) || math.Abs(float64(input.Y+input.H/2-send.Y-send.H/2)) > 3 ||
				input.X+input.W > send.X || send.X+send.W > panel.X+panel.W {
				t.Fatalf("floating controls escape window or overlap: panel=%+v input=%+v send=%+v", panel, input, send)
			}
			if err := tt.Click("Exit full view"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Type(" restored")
			if a.browserExpanded || !tt.HasText("What should we build?") || !tt.HasText("Browser address") || a.draft != "Before expand after reopen in chat back in browser restored" {
				t.Fatalf("exit did not restore split composer and focus: draft=%q texts=%v", a.draft, tt.Texts())
			}
		})
	}
}

func TestBrowserFullViewTerminalOpensAsVisibleTab(t *testing.T) {
	a := newFixtureApp()
	a.newSession()
	a.dockOpen = false
	tt := ui.NewTester(a.view, 1280, 820)
	tt.SetTitleBar(ui.TitleBar{})
	tt.Frame()
	if err := tt.Click("Expand browser"); err != nil {
		t.Fatal(err)
	}
	a.setTerminalMode(a.active(), terminalModeAgent)
	if err := tt.Click("Open Terminal"); err != nil {
		t.Fatal(err)
	}
	if a.terminalMode(a.active()) != terminalModeShell || a.focusComposer || a.focusTerminalID != a.activeID {
		t.Fatal("Open Terminal did not select and focus the shell")
	}
	if !a.active().browserTabs.TerminalOpen || !a.active().browserTabs.TerminalActive || a.active().browserTabs.ChatActive ||
		!tt.HasText("Run a command in this session…") || !tt.HasText(a.browserTerminalLabel(a.active())) ||
		tt.HasText("Floating chat") {
		t.Fatalf("Open Terminal did not replace the browser tab with the terminal: state=%+v texts=%v", a, tt.Texts())
	}
	if err := tt.Click("Select chat tab"); err != nil {
		t.Fatal(err)
	}
	if !a.active().browserTabs.ChatActive || !a.active().browserTabs.TerminalOpen || !tt.HasText("Message nulo") {
		t.Fatalf("Chat selection hid the terminal tab or lost the composer: texts=%v", tt.Texts())
	}
	if err := tt.Click("Select terminal tab"); err != nil {
		t.Fatal(err)
	}
	if a.active().browserTabs.ChatActive || !a.active().browserTabs.TerminalActive || !tt.HasText("Run a command in this session…") {
		t.Fatalf("terminal tab was not selectable: texts=%v", tt.Texts())
	}
	if err := tt.Click("Open new browser tab"); err != nil {
		t.Fatal(err)
	}
	if !a.active().browserTabs.BrowserOpen || a.active().browserTabs.TerminalActive || !tt.HasText("New tab") {
		t.Fatalf("new-tab control did not expose a browser tab: texts=%v", tt.Texts())
	}
	a.active().browserTabs.Address = "https://example.test/retained"
	if err := tt.Click("Open Terminal"); err != nil {
		t.Fatal(err)
	}
	if !a.active().browserTabs.BrowserOpen || a.active().browserTabs.Address != "https://example.test/retained" {
		t.Fatal("reselecting the existing terminal discarded the browser tab")
	}
	if err := tt.Click("Select terminal tab"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Close terminal tab"); err != nil {
		t.Fatal(err)
	}
	if a.active().browserTabs.TerminalOpen || a.active().browserTabs.TerminalActive || !tt.HasText("New tab") || tt.HasText("Select terminal tab") {
		t.Fatalf("closing terminal did not return to browser: state=%+v texts=%v", a, tt.Texts())
	}
}

func TestBrowserFullViewTerminalHeaderKeepsActionsInsideWindow(t *testing.T) {
	for _, size := range [][2]int{{1280, 820}, {880, 620}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a := newFixtureApp()
			a.newSession()
			a.dockOpen = false
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.SetTitleBar(ui.TitleBar{})
			tt.Frame()
			for _, label := range []string{"Expand browser", "Open Terminal", "Open new browser tab"} {
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			for _, label := range []string{"Select chat tab", "Select terminal tab", "Close terminal tab", "Select browser tab", "Close browser tab", "Open new browser tab", "Exit full view"} {
				r, ok := tt.Find(label)
				if !ok || r.X < 340 || r.X+r.W > float32(size[0]) || r.Y < 37 || r.Y+r.H > 91 || r.W < 20 || r.H < 20 {
					t.Errorf("terminal header action %q outside %v: %+v", label, size, r)
				}
			}
			if err := tt.Click("Close browser tab"); err != nil {
				t.Fatal(err)
			}
			if !a.active().browserTabs.TerminalActive || a.active().browserTabs.BrowserOpen || !tt.HasText("Run a command in this session…") {
				t.Fatalf("closing browser did not return to terminal: texts=%v", tt.Texts())
			}
		})
	}
}

func TestBrowserFullViewOptionsAndSendUseActualSession(t *testing.T) {
	a := newFixtureApp()
	a.newSession()
	a.dockOpen = false
	a.active().Approval = "manual"
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	if err := tt.Click("Expand browser"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Chat options"); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"Choose computer or project", "Choose project folder", "Switch model", "Ask for approval"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("options missing %q: %v", label, tt.Texts())
		}
	}
	if err := tt.Click("Switch model"); err != nil {
		t.Fatal(err)
	}
	if !a.showModel {
		t.Fatal("model option did not open the real model chooser")
	}
	a.showModel = false
	tt.Frame()
	if err := tt.Click("Ask for approval"); err != nil {
		t.Fatal(err)
	}
	if !a.showPerm {
		t.Fatal("permission option did not open the real permission chooser")
	}
	if err := tt.Click("Manual"); err != nil {
		t.Fatal(err)
	}
	if a.active().Approval != "manual" {
		t.Fatal("permission chooser did not preserve the selected session mode")
	}
	tt.Type("Send from floating chat")
	if err := tt.Click("Send message"); err != nil {
		t.Fatal(err)
	}
	if a.active().Welcome || a.draft != "" || len(a.active().Messages) == 0 || a.active().Messages[0].Text != "Send from floating chat" || !tt.HasText("Exit full view") {
		t.Fatalf("floating send did not update actual session: draft=%q messages=%+v texts=%v", a.draft, a.active().Messages, tt.Texts())
	}
	if err := tt.Click("Select chat tab"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Send from floating chat") || !tt.HasText("Message nulo") {
		t.Fatalf("sent conversation is inaccessible in Chat tab: %v", tt.Texts())
	}
}
