package main

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestBrowserPageStateBelongsToItsChat(t *testing.T) {
	a := newFixtureApp()
	a.newSession()
	first := a.active()
	first.browserTabs.Address = "http://first.test/draft"
	first.browserTabs.Error = "first chat error"
	a.newSession()
	second := a.active()
	if second.browserTabs.Address != "" || second.browserTabs.Error != "" || second.browserTabs.HasPage {
		t.Fatalf("new chat inherited another chat's browser: %+v", second.browserTabs)
	}
	second.browserTabs.Address = "http://second.test/draft"
	a.selectSession(first.ID)
	if first.browserTabs.Address != "http://first.test/draft" || first.browserTabs.Error != "first chat error" {
		t.Fatal("returning to a chat did not restore its browser draft and error")
	}
	// A background navigation must update its owner, even while another chat is selected.
	view := &mygo.WebView{}
	second.browserTabs.View = view
	a.browserNavigated(second, view, "http://second.test/redirect")
	a.browserLoadFailed(second, view, &mygo.LoadError{URL: "http://second.test/failed", Description: "fixture failure"})
	if second.browserTabs.Address != "http://second.test/redirect" || second.browserTabs.Error == "" ||
		first.browserTabs.Address != "http://first.test/draft" || first.browserTabs.Error != "first chat error" {
		t.Fatal("background browser events escaped their owning chat")
	}
}

func TestBrowserAddressDraftSurvivesNavigationEvents(t *testing.T) {
	a := newFixtureApp()
	s := a.active()
	view := &mygo.WebView{}
	s.browserTabs.View = view
	s.browserTabs.Address = "http://first.test/typing"
	a.browserNavigated(s, view, "about:blank")
	if s.browserTabs.Address != "http://first.test/typing" || s.browserTabs.HasPage {
		t.Fatal("initial blank navigation erased the address draft")
	}
	s.browserTabs.Editing = true
	a.browserNavigated(s, view, "http://first.test/redirect")
	if s.browserTabs.Address != "http://first.test/typing" || s.browserTabs.CommittedURL != "http://first.test/redirect" || !s.browserTabs.HasPage {
		t.Fatal("a commit overwrote the address being edited")
	}
	s.browserTabs.Editing = false
	a.browserNavigated(s, view, "http://first.test/next")
	if s.browserTabs.Address != "http://first.test/next" {
		t.Fatal("a navigation without an address edit did not update the address")
	}
	// The same owner object can receive a new ID when an unsent chat changes workspace.
	s.ID = "changed-workspace-id"
	a.activeID = s.ID
	a.browserNavigated(s, view, "http://first.test/after-workspace-change")
	if s.browserTabs.Address != "http://first.test/after-workspace-change" {
		t.Fatal("workspace identity change detached the page from its owner")
	}
}

func TestClosedBrowserIgnoresStaleEventsAndDisposesOnce(t *testing.T) {
	a := newFixtureApp()
	s := a.active()
	view := &mygo.WebView{}
	s.browserTabs.View = view
	s.browserTabs.Address = "http://first.test/loaded"
	s.browserTabs.HasPage = true
	closed := 0
	s.browserTabs.dispose = func() {
		closed++
		if s.browserTabs.View != nil {
			t.Fatal("native teardown ran before ownership was detached")
		}
		a.browserNavigated(s, view, "http://first.test/late")
		a.browserLoadFailed(s, view, &mygo.LoadError{Description: "late error"})
	}
	a.closeBrowser(s)
	a.closeBrowser(s)
	if closed != 1 || s.browserTabs.Address != "" || s.browserTabs.HasPage || s.browserTabs.Error != "" || s.browserTabs.View != nil {
		t.Fatalf("closing a page did not discard it exactly once: closed=%d state=%+v", closed, s.browserTabs)
	}
	replacement := &mygo.WebView{}
	s.browserTabs.View = replacement
	a.browserNavigated(s, replacement, "http://replacement.test/")
	a.browserNavigated(s, view, "http://first.test/too-late")
	if s.browserTabs.Address != "http://replacement.test/" {
		t.Fatal("a replaced page's callback changed the new page")
	}
	a.shuttingDown = true
	a.browserNavigated(s, replacement, "http://replacement.test/after-shutdown")
	if s.browserTabs.Address != "http://replacement.test/" {
		t.Fatal("a browser callback mutated state during shutdown")
	}
}

func TestClosingBrowserAndDeletingChatDisposeOnlyOwnedPages(t *testing.T) {
	a := newFixtureApp()
	a.newSession()
	first := a.active()
	closed := map[string]int{}
	first.browserTabs.Address = "http://first.test/"
	first.browserTabs.dispose = func() { closed["first"]++ }
	a.newSession()
	second := a.active()
	second.browserTabs.Address = "http://second.test/"
	second.browserTabs.dispose = func() { closed["second"]++ }
	tt := ui.NewTester(a.view, 1280, 820)
	tt.SetTitleBar(ui.TitleBar{})
	tt.Frame()
	if err := tt.Click("Close browser tab"); err != nil {
		t.Fatal(err)
	}
	if closed["second"] != 1 || closed["first"] != 0 || first.browserTabs.Address != "http://first.test/" {
		t.Fatal("closing a browser disposed another chat's page")
	}
	a.forkSession(first)
	fork := a.active()
	if fork.browserTabs.View != nil || fork.browserTabs.Address != "" || fork.browserTabs.dispose != nil {
		t.Fatal("a fork inherited the source page or its native cleanup")
	}
	fork.browserTabs.dispose = func() { closed["fork"]++ }
	a.deleteSession(first.ID)
	if closed["first"] != 1 || closed["fork"] != 1 || closed["second"] != 1 {
		t.Fatalf("chat deletion did not dispose only the removed chat tree: %v", closed)
	}
	a.closeBrowsers()
	if closed["first"] != 1 || closed["fork"] != 1 || closed["second"] != 1 {
		t.Fatalf("application cleanup disposed a page twice: %v", closed)
	}
}

func TestOpenTerminalPreservesExistingBrowserDraft(t *testing.T) {
	a := newFixtureApp()
	s := a.active()
	s.browserTabs.Address = "http://first.test/unsent"
	a.openBrowserTerminal(s)
	if !s.browserTabs.BrowserOpen || s.browserTabs.Address != "http://first.test/unsent" {
		t.Fatal("opening a terminal discarded an existing browser draft")
	}
}
