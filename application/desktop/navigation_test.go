package main

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

func TestApplicationDestinationsAndHistory(t *testing.T) {
	a, tt := newTester()
	a.openPage("projects")
	tt.Frame()
	if a.destination() != "projects" || !tt.HasText("Your workspaces") || tt.HasText("Message nulo") {
		t.Fatalf("project page not rendered: %q", tt.Texts())
	}
	if err := tt.Click("Plugins"); err != nil {
		t.Fatal(err)
	}
	if a.destination() != "plugins" || !tt.HasText("MCP servers") {
		t.Fatalf("plugins page: %q", tt.Texts())
	}
	if err := tt.Click("Back"); err != nil {
		t.Fatal(err)
	}
	if a.destination() != "projects" {
		t.Fatalf("back = %s", a.destination())
	}
	if err := tt.Click("Forward"); err != nil {
		t.Fatal(err)
	}
	if a.destination() != "plugins" {
		t.Fatalf("forward = %s", a.destination())
	}
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	if a.destination() != "settings" || !tt.HasText("Default model") {
		t.Fatalf("settings page: %q", tt.Texts())
	}
	if err := tt.Click("Close settings"); err != nil {
		t.Fatal(err)
	}
	if a.destination() != "plugins" {
		t.Fatalf("settings return = %s", a.destination())
	}
}

func TestSearchPageFindsTranscriptAndOpensChat(t *testing.T) {
	a, tt := newTester()
	tt.Key(ui.Cmd, ui.KeyF)
	if a.destination() != "search" {
		t.Fatal("search shortcut did not navigate")
	}
	if err := tt.Click("Search sessions"); err != nil {
		t.Fatal(err)
	}
	tt.Type("orphaned tool call")
	if !tt.HasText("Open chat: Compaction drops tool results") {
		t.Fatalf("transcript result missing: %q", tt.Texts())
	}
	if err := tt.Click("Open chat: Compaction drops tool results"); err != nil {
		t.Fatal(err)
	}
	if a.activeID != "s3" || a.destination() != "chat" {
		t.Fatalf("opened %s at %s", a.activeID, a.destination())
	}
}

func TestSidebarIgnoresSearchQueryAndFilters(t *testing.T) {
	for _, filter := range []int{0, 1, 2, 3} {
		a, tt := newTester()
		a.search, a.filter = "no matching search result", filter
		a.sessionFlags = map[string]sessionFlags{"s4": {Archived: true}}
		tt.Frame()
		if !tt.HasText("Provider & model settings hierarchy") || tt.HasText("Review plugin ABI changes") {
			t.Fatalf("search filter %d changed sidebar membership", filter)
		}
		if got := a.visibleSessions(); len(got) != 0 {
			t.Fatalf("sidebar ignored the query by changing search results: %+v", got)
		}
		if err := tt.Click("Provider & model settings hierarchy"); err != nil {
			t.Fatal(err)
		}
		if a.activeID != "s2" {
			t.Fatalf("sidebar chat is not reachable with search filter %d", filter)
		}
	}
}

func TestProjectPageCreatesChatInWorkspace(t *testing.T) {
	a, tt := newTester()
	a.openPage("projects")
	tt.Frame()
	if err := tt.Click("New chat in DOTFILES"); err != nil {
		t.Fatal(err)
	}
	if a.destination() != "chat" || a.active().Project != "dotfiles" || !a.active().Welcome {
		t.Fatalf("project new chat = %+v at %s", a.active(), a.destination())
	}
	if a.dockOpen || a.dockDrawer {
		t.Fatal("new chat opened the dock")
	}
}

func TestDesktopViewMenuOpensRealDock(t *testing.T) {
	a, tt := newTester()
	if err := tt.Click("Projects"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("View menu"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Terminal"); err != nil {
		t.Fatal(err)
	}
	if a.destination() != "chat" || !a.dockOpen || a.dockTab != 2 || !tt.HasText("awaiting approval") {
		t.Fatalf("terminal menu failed: %q", tt.Texts())
	}
}

func TestHistorySkipsDeletedSessions(t *testing.T) {
	a := newFixtureApp()
	a.ensureNavigation()
	a.selectSession("s2")
	a.recordNavigation("chat", "s2")
	a.selectSession("s3")
	a.recordNavigation("chat", "s3")
	a.deleteSession("s2")
	a.navigateHistory(-1)
	if a.activeID != "s1" {
		t.Fatalf("history opened %s, want s1", a.activeID)
	}
}

func TestSearchExcerptPreservesUnicode(t *testing.T) {
	text := strings.Repeat("会话历史🙂 ", 25) + "needle" + strings.Repeat("这里是结果 ", 40)
	result := searchExcerpt(text, "needle")
	if !utf8.ValidString(result) || !strings.Contains(result, "needle") || !strings.HasPrefix(result, "…") {
		t.Fatalf("invalid excerpt: %q", result)
	}
}
