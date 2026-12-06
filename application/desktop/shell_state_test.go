package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/xiaokuang95/nulo/sdk"
)

func TestChatSwitchRestoresIndependentWorkspaceState(t *testing.T) {
	a := newFixtureApp()
	a.draft, a.attachments, a.dockTab = "first draft", []string{"first.txt"}, 2
	a.threadScroll = ui.ScrollState{Y: 120, MaxY: 900}
	a.selectSession("s2")
	if a.draft != "" || len(a.attachments) != 0 || a.threadScroll.Y != 0 || !a.scrollToEnd {
		t.Fatalf("new chat carried workspace state: draft=%q files=%v scroll=%+v", a.draft, a.attachments, a.threadScroll)
	}
	a.draft, a.attachments, a.dockTab = "second draft", []string{"second.txt"}, 3
	a.threadScroll = ui.ScrollState{Y: 250, MaxY: 700}
	a.selectSession("s1")
	if a.draft != "first draft" || len(a.attachments) != 1 || a.attachments[0] != "first.txt" || a.dockTab != 2 || a.threadScroll.Y != 120 || a.scrollToEnd {
		t.Fatalf("first chat not restored: %+v", a.shellStates)
	}
	a.selectSession("s2")
	if a.draft != "second draft" || a.attachments[0] != "second.txt" || a.dockTab != 3 || a.threadScroll.Y != 250 {
		t.Fatalf("second chat not restored: %+v", a.shellStates)
	}
	a.selectSession("missing")
	if a.activeID != "s2" {
		t.Fatal("invalid chat selection replaced active chat")
	}
}

func TestNewAndForkedChatsPreserveParentDraft(t *testing.T) {
	a := newFixtureApp()
	a.draft, a.attachments = "parent draft", []string{"parent.txt"}
	a.newSession()
	if a.draft != "" || len(a.attachments) != 0 || a.dockOpen {
		t.Fatal("new chat inherited parent workspace")
	}
	a.selectSession("s1")
	if a.draft != "parent draft" {
		t.Fatal("new chat lost parent draft")
	}
	a.forkSession(a.active())
	if a.draft != "" || len(a.attachments) != 0 {
		t.Fatal("fork inherited parent draft")
	}
	a.selectSession("s1")
	if a.draft != "parent draft" || a.attachments[0] != "parent.txt" {
		t.Fatal("fork lost parent workspace")
	}
}

func TestSDKBackgroundEventsDoNotScrollActiveTranscript(t *testing.T) {
	for _, event := range []string{"tool_execution_start", "tool_execution_end", "host_error"} {
		t.Run(event, func(t *testing.T) {
			a := newFixtureApp()
			a.scrollToEnd = false
			a.threadScroll = ui.ScrollState{Y: 200, MaxY: 200}
			a.handleSDKEvent(a.sessionByID("s2"), &sessionEngine{}, sdk.Event{Type: event, Result: "test error"})
			if a.scrollToEnd {
				t.Fatal("background event scrolled the current chat")
			}
		})
	}
	a := newFixtureApp()
	a.scrollToEnd = false
	a.threadScroll = ui.ScrollState{Y: 100, MaxY: 600}
	a.followSession(a.active())
	if a.scrollToEnd {
		t.Fatal("streaming interrupted reading earlier messages")
	}
	a.threadScroll.Y = 590
	a.followSession(a.active())
	if !a.scrollToEnd {
		t.Fatal("active transcript did not follow output at bottom")
	}
}

func TestSavedTranscriptSearchWithoutLoadingRuntime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "saved.jsonl")
	text := "{\"type\":\"session\",\"id\":\"saved\"}\n" +
		"{\"type\":\"message\",\"id\":\"a\",\"parentId\":null,\"message\":{\"role\":\"user\",\"content\":\"shared root\"}}\n" +
		"{\"type\":\"message\",\"id\":\"b\",\"parentId\":\"a\",\"message\":{\"role\":\"assistant\",\"content\":\"abandoned branch\"}}\n" +
		"{\"type\":\"message\",\"id\":\"c\",\"parentId\":\"a\",\"message\":{\"role\":\"assistant\",\"content\":\"保存的历史正文 needle\"}}\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	a := baseApp()
	s := &session{ID: "saved", Title: "Historical chat", Real: true, Path: path}
	a.sessions, a.activeID, a.search = []*session{s}, s.ID, "needle"
	if matches := a.visibleSessions(); len(matches) != 1 {
		t.Fatalf("saved transcript missing: %v", matches)
	}
	if a.host != nil || len(s.Messages) != 0 {
		t.Fatal("search started the runtime")
	}
	if result := a.savedTranscriptText(s); strings.Contains(result, "abandoned") || !strings.Contains(result, "shared root") {
		t.Fatalf("wrong branch: %q", result)
	}
	text = strings.ReplaceAll(text, "needle", "replacement text")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if matches := a.visibleSessions(); len(matches) != 0 {
		t.Fatal("saved transcript cache was not invalidated")
	}
}

func TestSearchResultRevealsMatchingMessage(t *testing.T) {
	a := newFixtureApp()
	a.search = "orphaned tool call"
	s := a.sessionByID("s3")
	a.openSearchResult(s)
	if a.destination() != "chat" || a.revealSession != "s3" || a.scrollToEnd {
		t.Fatal("result did not request message navigation")
	}
	if !strings.Contains(strings.ToLower(messageSearchText(s.Messages[a.revealMessage])), a.search) {
		t.Fatal("wrong message selected")
	}
}

func TestShellPreferencesRestoreAndKeepDefaults(t *testing.T) {
	dir := t.TempDir()
	h := &desktopHost{agentDir: dir}
	a := baseApp()
	a.paper, a.sidebarOpen, a.dockOpen, a.dockWidth, a.dockSized = false, false, true, 510, true
	if err := h.savePreferences(a); err != nil {
		t.Fatal(err)
	}
	restored := baseApp()
	if err := h.loadPreferences(restored); err != nil {
		t.Fatal(err)
	}
	if restored.paper || restored.sidebarOpen || !restored.dockOpen || restored.dockWidth != 510 || !restored.dockSized {
		t.Fatal("shell preferences did not restore")
	}
	if err := os.WriteFile(desktopPreferencesPath(dir), []byte(`{"defaultApproval":"manual"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := h.loadPreferences(restored); err != nil {
		t.Fatal(err)
	}
	if !restored.paper || !restored.sidebarOpen || restored.dockOpen {
		t.Fatal("older settings lost new defaults")
	}
}
