package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/xiaokuang95/nulo/sdk"
)

func persistTestChat(t *testing.T, a *app, s *session, name string) {
	t.Helper()
	e := a.host.engine(s)
	if e == nil {
		t.Fatal("missing session engine")
	}
	if err := e.sess.SetName(name); err != nil {
		t.Fatal(err)
	}
	if _, err := e.sess.Manager().AppendMessage(sdk.Message{Role: "user", Content: json.RawMessage(`"saved chat"`), Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	s.Path, s.Title, s.Welcome, s.Status = e.sess.Manager().File(), name, false, "done"
}

func TestChatPinArchiveRestorePersistsAcrossRestart(t *testing.T) {
	workspace, agentDir := t.TempDir(), t.TempDir()
	t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
	opts := hostOptions{Workspace: workspace, AgentDir: agentDir, Trusted: true, Sync: true}
	a := newAppWithHost(opts)
	defer a.closeHost()
	first := a.active()
	persistTestChat(t, a, first, "older pinned chat")
	a.newSessionFor(a.projectByKey(first.Project))
	second := a.active()
	persistTestChat(t, a, second, "newer chat")
	first.Modified, second.Modified = 1, 100
	a.pinSession(first, true)
	if got := a.visibleSessions(); len(got) != 2 || got[0].ID != first.ID {
		t.Fatalf("pinned chat not first: %+v", got)
	}
	if got := a.projectChats(first.Project); len(got) != 2 || got[0].ID != first.ID {
		t.Fatalf("project order differs: %+v", got)
	}
	a.archiveSession(first, true)
	if got := a.visibleSessions(); len(got) != 1 || got[0].ID != second.ID {
		t.Fatalf("archived chat visible by default: %+v", got)
	}
	if all, _, _ := a.filterCounts(); all != 1 || len(a.projectChats(first.Project)) != 1 {
		t.Fatal("archive still counted in active chat lists")
	}
	a.openArchivedChats()
	if got := a.visibleSessions(); len(got) != 1 || got[0].ID != first.ID {
		t.Fatalf("archive filter = %+v", got)
	}
	a.openSearchResult(first)
	before := len(first.Messages)
	a.draft = "do not send while archived"
	a.send(a.draft)
	if len(first.Messages) != before || a.draft == "" {
		t.Fatal("archived chat consumed or sent the draft")
	}
	if err := a.host.send(a, first, "also blocked through host", nil); err == nil {
		t.Fatal("host allowed a send to an archived chat")
	}
	tester := ui.NewTester(a.view, 1440, 900)
	tester.Frame()
	if !tester.HasText("This chat is archived") {
		t.Fatal("archive recovery UI missing")
	}
	if err := tester.Click("Restore chat"); err != nil {
		t.Fatal(err)
	}
	if flags := a.sessionFlags[first.ID]; flags.Archived || !flags.Pinned {
		t.Fatalf("restore lost pin or kept archive: %+v", flags)
	}
	a.archiveSession(first, true)
	if a.activeID == first.ID {
		t.Fatal("archiving left the archived chat active")
	}
	a.closeHost()

	restarted := newAppWithHost(opts)
	defer restarted.closeHost()
	flags := restarted.sessionFlags[first.ID]
	if !flags.Pinned || !flags.Archived || restarted.activeID == first.ID {
		t.Fatalf("restart state: flags=%+v active=%s", flags, restarted.activeID)
	}
	if restarted.archivedCount() != 1 || len(restarted.projectChats(second.Project)) != 1 {
		t.Fatal("restart changed archive membership")
	}
	restarted.archiveSession(restarted.active(), true)
	if restarted.sessionFlags[restarted.activeID].Archived || !restarted.active().Welcome {
		t.Fatal("archiving all chats did not open a fresh chat")
	}
	infos, err := sdk.ListAllSessions(agentDir)
	if err != nil || len(infos) != 2 {
		t.Fatalf("archive deleted history or wrote a phantom chat: %+v, %v", infos, err)
	}
}

func TestChatFlagsRollBackWhenPreferencesCannotBeSaved(t *testing.T) {
	t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
	a := newAppWithHost(hostOptions{Workspace: t.TempDir(), AgentDir: t.TempDir(), Sync: true})
	defer a.closeHost()
	s := a.active()
	blocked := desktopPreferencesPath(a.host.agentDir)
	if err := os.MkdirAll(blocked, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(blocked, "keep.txt"), "keep the failure in place")
	a.pinSession(s, true)
	a.archiveSession(s, true)
	if flags := a.sessionFlags[s.ID]; flags.Pinned || flags.Archived || a.activeID != s.ID {
		t.Fatalf("failed write changed chat state: %+v, active=%s", flags, a.activeID)
	}
	if !strings.Contains(a.pendingToast, "Chat preferences:") {
		t.Fatalf("save failure was hidden: %s", a.pendingToast)
	}
}

func TestArchiveRejectsRunningApprovalAndQueuedMessages(t *testing.T) {
	t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
	a := newAppWithHost(hostOptions{Workspace: t.TempDir(), AgentDir: t.TempDir(), Sync: true})
	defer a.closeHost()
	s := a.active()
	for _, status := range []string{"running", "awaiting"} {
		s.Status = status
		a.archiveSession(s, true)
		if a.sessionFlags[s.ID].Archived {
			t.Fatalf("archived %s chat", status)
		}
	}
	s.Status = "idle"
	e := a.host.engine(s)
	a.host.mu.Lock()
	e.prompts = append(e.prompts, desktopPrompt{ID: 1, Text: "pending", Prompt: "pending"})
	a.host.mu.Unlock()
	a.archiveSession(s, true)
	if a.sessionFlags[s.ID].Archived || len(a.host.queuedPrompts(s)) != 1 {
		t.Fatal("archiving hid or consumed queued work")
	}
}
