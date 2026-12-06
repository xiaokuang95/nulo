package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestLatestSettingsNavigationAndSearch(t *testing.T) {
	a := newFixtureApp()
	a.openPage("settings")
	tt := ui.NewTester(a.view, 1280, 1000)
	tt.Frame()
	for _, label := range []string{"App", "Data & Privacy", "Integrations", "Search settings", "Notifications", "Voice", "Configuration", "Mini & Pets", "Keyboard shortcuts", "Archived chats", "Device storage", "Computer use", "Browser"} {
		if !tt.HasText(label) {
			t.Errorf("latest settings navigation is missing %q", label)
		}
	}
	if err := tt.Click("Search settings"); err != nil {
		t.Fatal(err)
	}
	tt.Type("privacy")
	if !tt.HasText("Archived chats") || !tt.HasText("Device storage") || tt.HasText("Appearance") || tt.HasText("Notifications") {
		r, _ := tt.Find("Search settings")
		t.Fatalf("settings search did not filter by group: query=%q rect=%+v texts=%v", a.settingsSearch, r, tt.Texts())
	}
	// Filtering rebuilds the list; typing must continue in the same search input.
	tt.Type(" archived")
	if a.settingsSearch != "privacy archived" || !tt.HasText("Archived chats") || tt.HasText("Device storage") {
		t.Fatalf("settings search lost focus or multi-word matching: query=%q texts=%v", a.settingsSearch, tt.Texts())
	}
	if err := tt.Click("Archived chats"); err != nil {
		t.Fatal(err)
	}
	if a.settingsTab != settingsArchivedChats || !tt.HasText("No archived chats") {
		t.Fatalf("search result did not open its actual page: tab=%d texts=%v", a.settingsTab, tt.Texts())
	}
	a.settingsSearch = "no-such-setting"
	tt.Frame()
	if !tt.HasText("No settings found") || !tt.HasText("Search settings") || !tt.HasText("Back to app") {
		t.Fatalf("empty search trapped settings navigation: %v", tt.Texts())
	}
}

func TestSettingsConfigurationKeepsSDKPagesReachable(t *testing.T) {
	a := newFixtureApp()
	a.openPage("settings")
	tt := ui.NewTester(a.view, 1280, 1000)
	tt.Frame()
	if err := tt.Click("Configuration"); err != nil {
		t.Fatal(err)
	}
	for _, target := range []struct {
		label string
		tab   int
	}{{"Providers & models", 1}, {"Usage", 11}, {"About", 5}} {
		if err := tt.Click(target.label); err != nil {
			t.Fatal(err)
		}
		if a.settingsTab != target.tab {
			t.Fatalf("%s opened tab %d", target.label, a.settingsTab)
		}
		a.navigateHistory(-1)
		tt.Frame()
		if a.settingsTab != 6 || !tt.HasText("Providers & models") {
			t.Fatal("Back did not restore Configuration and its SDK links")
		}
	}
}

func TestSettingsArchivedRestoreUpdatesActualChat(t *testing.T) {
	a := newFixtureApp()
	chat := a.sessions[1]
	a.sessionFlags = map[string]sessionFlags{chat.ID: {Archived: true}}
	a.openPage("settings")
	a.selectSettingsTab(settingsArchivedChats)
	tt := ui.NewTester(a.view, 1280, 1000)
	tt.Frame()
	if err := tt.Click("Restore " + chat.Title); err != nil {
		t.Fatal(err)
	}
	if a.sessionFlags[chat.ID].Archived || a.archivedCount() != 0 || !tt.HasText("No archived chats") {
		t.Fatal("settings Restore did not restore the archived chat")
	}
}

func TestSettingsBrowserActionOpensNewChatWithoutLosingDraft(t *testing.T) {
	a := newFixtureApp()
	originalID := a.activeID
	a.draft = "Preserve the earlier chat draft"
	a.openPage("settings")
	a.selectSettingsTab(settingsBrowser)
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	if err := tt.Click("Open browser"); err != nil {
		t.Fatal(err)
	}
	if a.destination() != "chat" || !a.active().Welcome || a.activeID == originalID || !tt.HasText("Search files or enter a URL") {
		t.Fatal("browser settings action did not open a new browser workspace")
	}
	a.selectSession(originalID)
	if a.draft != "Preserve the earlier chat draft" {
		t.Fatalf("opening browser lost the previous draft: %q", a.draft)
	}
}

func TestNarrowSettingsSelectionClosesNavigationDrawer(t *testing.T) {
	a := newFixtureApp()
	a.openPage("settings")
	a.sidebarDrawer = true
	tt := ui.NewTester(a.view, 880, 620)
	tt.Frame()
	if err := tt.Click("Notifications"); err != nil {
		t.Fatal(err)
	}
	if a.sidebarDrawer || a.settingsTab != settingsNotifications || !tt.HasText("Notify when a turn finishes") {
		t.Fatal("narrow settings selection left its page covered by the navigation drawer")
	}
}
