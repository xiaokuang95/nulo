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

func recoveryTestOptions(t *testing.T) hostOptions {
	t.Helper()
	t.Setenv("NULO_HOME", t.TempDir())
	t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
	return hostOptions{Workspace: t.TempDir(), AgentDir: t.TempDir(), Sync: true}
}

func TestClosedHostDoesNotWriteRecovery(t *testing.T) {
	opts := recoveryTestOptions(t)
	a := newAppWithHost(opts)
	defer a.closeHost()
	a.draft = "final draft"
	a.closeHost()
	path := desktopSessionRecoveryPath(opts.AgentDir)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(before), "final draft") {
		t.Fatal("close did not save the final draft")
	}

	a.draft = "late worker state"
	if err := a.host.saveSessionRecovery(a); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(before) {
		t.Fatalf("late save changed the final recovery state: %s, %v", after, err)
	}
	if err := os.RemoveAll(opts.AgentDir); err != nil {
		t.Fatal(err)
	}
	if err := a.host.saveSessionRecovery(a); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(opts.AgentDir); !os.IsNotExist(err) {
		t.Fatalf("late save recreated the closed host directory: %v", err)
	}
}

func TestRestartRestoresUnsentChatsDraftsAttachmentsAndModel(t *testing.T) {
	opts := recoveryTestOptions(t)
	a := newAppWithHost(opts)
	first := a.active()
	firstID, firstPath := first.ID, first.Path
	a.draft, a.attachments = "保存的草稿\nsecond line", []string{filepath.Join(opts.Workspace, "notes.txt")}
	a.dockTab, a.threadScroll = 2, ui.ScrollState{Y: 82, MaxY: 400}
	a.newSessionFor(a.projectByKey(first.Project))
	secondID := a.activeID
	a.draft = "independent draft"
	a.closeHost()
	if _, err := os.Stat(firstPath); !os.IsNotExist(err) {
		t.Fatalf("saving a draft wrote an SDK history file: %v", err)
	}

	restarted := newAppWithHost(opts)
	defer restarted.closeHost()
	if restarted.activeID != secondID || restarted.draft != "independent draft" || len(restarted.sessions) != 2 {
		t.Fatalf("active draft did not restore: id=%s draft=%q count=%d", restarted.activeID, restarted.draft, len(restarted.sessions))
	}
	if len(restarted.host.engines) != 1 {
		t.Fatal("restoring background drafts loaded their runtimes")
	}
	restarted.selectSession(firstID)
	if restarted.draft != "保存的草稿\nsecond line" || len(restarted.attachments) != 1 || restarted.dockTab != 2 || restarted.threadScroll.Y != 82 {
		t.Fatalf("background draft did not restore: %+v", restarted.currentShellState())
	}
	if restarted.active().Path != firstPath || restarted.host.engine(restarted.active()).id != firstID || !restarted.active().Welcome {
		t.Fatal("unsent chat identity or welcome state changed")
	}
	if got := restarted.host.engine(restarted.active()).sess.Model(); got.Provider+"/"+got.ID != first.Model {
		t.Fatalf("unsent model changed: %+v", got)
	}
	if infos, err := sdk.ListAllSessions(opts.AgentDir); err != nil || len(infos) != 0 {
		t.Fatalf("draft recovery created phantom history: %+v, %v", infos, err)
	}
}

func TestRestartRecoversQueueWithoutStartingProviderOrBackgroundRuntime(t *testing.T) {
	opts := recoveryTestOptions(t)
	a := newAppWithHost(opts)
	s := a.active()
	persistTestChat(t, a, s, "queued chat")
	e := a.host.engine(s)
	queued := desktopPrompt{ID: 4, Text: "queued task", Prompt: "queued task\n\nAttached files:\n- notes.txt", Attachments: []string{"notes.txt"}, MessageDetails: json.RawMessage(`{"type":"desktop-input","text":"queued task","attachments":["notes.txt"]}`)}
	a.host.mu.Lock()
	e.prompts = []desktopPrompt{queued, {ID: 9, Text: "later", Prompt: "later"}}
	a.host.mu.Unlock()
	a.newSessionFor(a.projectByKey(s.Project))
	a.closeHost()

	restarted := newAppWithHost(opts)
	defer restarted.closeHost()
	if restarted.host.engine(restarted.sessionByID(s.ID)) != nil {
		t.Fatal("recovering a queue started its background runtime")
	}
	if queue := restarted.host.queuedPrompts(restarted.sessionByID(s.ID)); len(queue) != 2 || queue[0].Prompt != queued.Prompt || queue[0].Attachments[0] != "notes.txt" {
		t.Fatalf("queue payload changed after restart: %+v", queue)
	}
	queue := restarted.host.queuedPrompts(restarted.sessionByID(s.ID))
	if text, paths := userMessagePresentation(sdk.Message{Details: queue[0].MessageDetails}); text != "queued task" || len(paths) != 1 || paths[0] != "notes.txt" {
		t.Fatalf("queued attachment presentation changed after restart: %q %v", text, paths)
	}
	restarted.selectSession(s.ID)
	recoveredEngine := restarted.host.engine(restarted.active())
	if recoveredEngine.sending || recoveredEngine.promptSeq != 9 || len(recoveredEngine.prompts) != 2 {
		t.Fatalf("queue resumed automatically or sequence was lost: %+v", recoveredEngine)
	}
	tester := ui.NewTester(restarted.view, 1280, 820)
	if !tester.HasText("Resume queue") || !tester.HasText("queued task · 1 attachments") {
		t.Fatalf("queue recovery UI missing: %q", tester.Texts())
	}
	if !restarted.host.removeQueuedPrompt(restarted.active(), 4) {
		t.Fatal("could not remove a recovered message")
	}
	tester.Frame()
	if err := tester.Click("Edit queued message"); err != nil {
		t.Fatal(err)
	}
	restarted.closeHost()

	third := newAppWithHost(opts)
	defer third.closeHost()
	if third.activeID != s.ID || third.draft != "later" || len(third.host.queuedPrompts(third.active())) != 0 {
		t.Fatalf("queue edit/removal did not persist: draft=%q queue=%+v", third.draft, third.host.queuedPrompts(third.active()))
	}
}

func TestRestartRestoresUnrecordedInFlightPrompt(t *testing.T) {
	opts := recoveryTestOptions(t)
	a := newAppWithHost(opts)
	s := a.active()
	persistTestChat(t, a, s, "in-flight chat")
	e := a.host.engine(s)
	token := "unrecorded-delivery-token"
	e.inFlight = &desktopPrompt{ID: 12, DeliveryToken: token, Text: "crash me", Prompt: "crash me"}
	if err := a.host.saveSessionRecovery(a); err != nil {
		t.Fatal(err)
	}
	a.closeHost()

	restarted := newAppWithHost(opts)
	defer restarted.closeHost()
	recovered := restarted.sessionByID(s.ID)
	if recovered == nil {
		t.Fatal("session was not restored")
	}
	queue := restarted.host.queuedPrompts(recovered)
	if len(queue) != 1 || queue[0].DeliveryToken != token || queue[0].Prompt != "crash me" {
		t.Fatalf("unrecorded in-flight prompt was not restored: %+v", queue)
	}
	if recovered.Status != "paused" || restarted.host.engine(recovered).sending {
		t.Fatalf("recovered in-flight prompt started automatically: status=%q engine=%+v", recovered.Status, restarted.host.engine(recovered))
	}
}

func TestRestartDoesNotReplayRecordedInFlightPrompt(t *testing.T) {
	opts := recoveryTestOptions(t)
	a := newAppWithHost(opts)
	s := a.active()
	persistTestChat(t, a, s, "recorded in-flight chat")
	e := a.host.engine(s)
	token := "recorded-delivery-token"
	if _, err := e.sess.Manager().AppendMessage(sdk.Message{
		Role: "user", Content: json.RawMessage(`"already recorded"`), Timestamp: 2, DeliveryToken: token,
	}); err != nil {
		t.Fatal(err)
	}
	e.inFlight = &desktopPrompt{ID: 13, DeliveryToken: token, Text: "already recorded", Prompt: "already recorded"}
	if err := a.host.saveSessionRecovery(a); err != nil {
		t.Fatal(err)
	}
	a.closeHost()

	restarted := newAppWithHost(opts)
	defer restarted.closeHost()
	recovered := restarted.sessionByID(s.ID)
	if recovered == nil {
		t.Fatal("session was not restored")
	}
	if queue := restarted.host.queuedPrompts(recovered); len(queue) != 0 {
		t.Fatalf("recorded in-flight prompt was replayed: %+v", queue)
	}
	if restarted.host.engine(recovered).sending {
		t.Fatal("recorded in-flight prompt started a duplicate turn")
	}
}
func TestRecoverySaveFailureKeepsComposerInputAndDoesNotStartTurn(t *testing.T) {
	opts := recoveryTestOptions(t)
	a := newAppWithHost(opts)
	defer a.closeHost()
	blocked := desktopSessionRecoveryPath(opts.AgentDir)
	if err := os.Remove(blocked); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.Mkdir(blocked, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(blocked, "keep"), "retain original")
	a.draft = "do not lose this"
	tester := ui.NewTester(a.view, 1280, 820)
	if err := tester.Click("Message nulo"); err != nil {
		t.Fatal(err)
	}
	tester.Key(0, ui.KeyEnter)
	if a.draft != "do not lose this" || len(a.host.queuedPrompts(a.active())) != 0 || a.host.engine(a.active()).sending || !a.active().Welcome {
		t.Fatalf("failed persistence consumed input or ran: draft=%q queue=%+v", a.draft, a.host.queuedPrompts(a.active()))
	}
	if _, err := os.Stat(filepath.Join(blocked, "keep")); err != nil {
		t.Fatal("failed save removed the original target")
	}
	if err := a.host.send(a, a.active(), "still retained", nil); err == nil || !strings.Contains(err.Error(), "save queued message") {
		t.Fatalf("persistence error was not reported: %v", err)
	}
}

func TestInvalidRecoveryFileIsRetainedAndReported(t *testing.T) {
	for _, content := range []string{"{broken", `{"version":99,"sessions":{}}`} {
		t.Run(content, func(t *testing.T) {
			opts := recoveryTestOptions(t)
			path := desktopSessionRecoveryPath(opts.AgentDir)
			writeFile(t, path, content)
			a := newAppWithHost(opts)
			if !strings.Contains(a.pendingToast, "Draft recovery:") {
				t.Fatalf("invalid recovery was silent: %q", a.pendingToast)
			}
			a.draft = "new input"
			a.closeHost()
			data, err := os.ReadFile(path)
			if err != nil || string(data) != content {
				t.Fatalf("invalid recovery was overwritten: %q, %v", data, err)
			}
		})
	}
}

func TestDeletedChatAndDraftDoNotReappearAfterRestart(t *testing.T) {
	opts := recoveryTestOptions(t)
	a := newAppWithHost(opts)
	s := a.active()
	persistTestChat(t, a, s, "delete this")
	a.draft = "delete this draft too"
	a.newSessionFor(a.projectByKey(s.Project))
	a.deleteSession(s.ID)
	a.closeHost()
	restarted := newAppWithHost(opts)
	defer restarted.closeHost()
	if restarted.sessionByID(s.ID) != nil || len(restarted.sessions) != 1 {
		t.Fatal("deleted history was resurrected by recovery state")
	}
	data, err := os.ReadFile(desktopSessionRecoveryPath(opts.AgentDir))
	if err != nil || strings.Contains(string(data), "delete this draft too") {
		t.Fatalf("deleted draft still stored: %s, %v", data, err)
	}
}

func TestRecoveryDoesNotResurrectMissingPersistedHistory(t *testing.T) {
	opts := recoveryTestOptions(t)
	a := newAppWithHost(opts)
	s := a.active()
	persistTestChat(t, a, s, "removed outside app")
	a.draft = "orphaned draft"
	a.closeHost()
	if err := os.Remove(s.Path); err != nil {
		t.Fatal(err)
	}
	restarted := newAppWithHost(opts)
	defer restarted.closeHost()
	if restarted.sessionByID(s.ID) != nil || restarted.draft != "" {
		t.Fatal("missing persisted history was recreated")
	}
	var state desktopSessionRecovery
	data, err := os.ReadFile(desktopSessionRecoveryPath(opts.AgentDir))
	if err != nil || json.Unmarshal(data, &state) != nil {
		t.Fatalf("invalid replacement state: %v", err)
	}
}
