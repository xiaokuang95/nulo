package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDeleteFailurePreservesSessionAndEngine(t *testing.T) {
	t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
	a := newAppWithHost(hostOptions{Workspace: t.TempDir(), AgentDir: t.TempDir(), Trusted: true, Sync: true})
	defer a.closeHost()
	s := a.active()
	e := a.host.engine(s)
	browserClosed := false
	s.browserTabs.Address = "http://keep.test/"
	s.browserTabs.dispose = func() { browserClosed = true }
	s.Path = filepath.Join(t.TempDir(), "outside.jsonl")
	writeFile(t, s.Path, "keep this file\n")
	a.sessions = append(a.sessions, &session{ID: "another", Title: "another session"})
	a.deleteSession(s.ID)
	if a.sessionByID(s.ID) != s || a.activeID != s.ID || a.host.engine(s) != e {
		t.Fatal("failed deletion removed the session or disposed its engine")
	}
	if browserClosed || s.browserTabs.Address != "http://keep.test/" {
		t.Fatal("failed deletion disposed the chat's browser")
	}
	if !strings.HasPrefix(a.pendingToast, "Delete:") {
		t.Fatalf("deletion failure was not reported: %q", a.pendingToast)
	}
	if data, err := os.ReadFile(s.Path); err != nil || string(data) != "keep this file\n" {
		t.Fatalf("outside file changed: %q, %v", data, err)
	}
}

func TestDeletedSessionRetainsWorktreeForCleanupRetry(t *testing.T) {
	root := gitTestRepo(t)
	t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
	a := newAppWithHost(hostOptions{Workspace: root, AgentDir: t.TempDir(), Trusted: true, Sync: true})
	defer a.closeHost()
	s := a.active()
	if err := a.host.switchEnvironment(a, s, "Worktree"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, s.Path, "keep this session log\n")
	record, ok := a.host.worktreeFor(s.ID)
	if !ok {
		t.Fatal("worktree record missing")
	}
	runGitTest(t, root, "worktree", "lock", "--reason", "regression test", record.Path)
	if err := a.host.deleteSession(a, s); err != nil {
		t.Fatalf("session deletion should leave failed cleanup pending: %v", err)
	}
	if !strings.Contains(a.pendingToast, "retry in Settings → Worktrees") {
		t.Fatalf("cleanup retry was not reported: %s", a.pendingToast)
	}
	if got, ok := a.host.worktreeFor(s.ID); !ok || got != record {
		t.Fatalf("failed cleanup forgot the worktree: %+v, found=%v", got, ok)
	}
	if !fileExists(record.Path) || fileExists(s.Path) || a.host.engine(s) != nil {
		t.Fatal("session deletion did not retain only its pending workspace cleanup")
	}
	if _, err := gitOutput(root, "show-ref", "--verify", "--quiet", "refs/heads/"+record.Branch); err != nil {
		t.Fatalf("failed cleanup deleted the branch: %v", err)
	}
	runGitTest(t, root, "worktree", "unlock", record.Path)
	a.sessions = []*session{{ID: "remaining", Title: "Another chat"}}
	a.activeID = "remaining"
	a.settingsTab = 9
	a.openPage("settings")
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if !tt.HasText("Session unavailable · cleanup pending") {
		t.Fatal("orphaned worktree is not reachable in settings")
	}
	if err := tt.Click("Remove"); err != nil {
		t.Fatal(err)
	}
	if !a.confirmOpen {
		t.Fatal("cleanup bypassed confirmation")
	}
	if err := tt.Click("Remove worktree"); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.host.worktreeFor(s.ID); ok || fileExists(record.Path) || fileExists(s.Path) || a.host.engine(s) != nil {
		t.Fatal("successful retry did not finish cleanup")
	}
}

func TestSessionLogDeleteFailurePreservesWorktree(t *testing.T) {
	for _, failure := range []string{"outside session directory", "nonempty directory"} {
		t.Run(failure, func(t *testing.T) {
			root := gitTestRepo(t)
			t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
			a := newAppWithHost(hostOptions{Workspace: root, AgentDir: t.TempDir(), Trusted: true, Sync: true})
			defer a.closeHost()
			s := a.active()
			if err := a.host.switchEnvironment(a, s, "Worktree"); err != nil {
				t.Fatal(err)
			}
			e := a.host.engine(s)
			record, ok := a.host.worktreeFor(s.ID)
			if !ok {
				t.Fatal("worktree record missing")
			}
			dirty := filepath.Join(record.Path, "unsaved.txt")
			writeFile(t, dirty, "keep this uncommitted work\n")
			if failure == "outside session directory" {
				s.Path = filepath.Join(t.TempDir(), "outside.jsonl")
				writeFile(t, s.Path, "keep this session\n")
			} else {
				s.Path = filepath.Join(filepath.Dir(s.Path), "blocked.jsonl")
				writeFile(t, filepath.Join(s.Path, "child"), "prevents directory deletion\n")
			}
			if err := a.host.deleteSession(a, s); err == nil {
				t.Fatal("expected session log deletion to fail")
			}
			if got, ok := a.host.worktreeFor(s.ID); !ok || got != record || a.host.engine(s) != e || !fileExists(s.Path) {
				t.Fatal("failed log deletion altered the session or workspace record")
			}
			if data, err := os.ReadFile(dirty); err != nil || string(data) != "keep this uncommitted work\n" {
				t.Fatalf("failed log deletion destroyed uncommitted changes: %q / %v", data, err)
			}
			if _, err := gitOutput(root, "show-ref", "--verify", "--quiet", "refs/heads/"+record.Branch); err != nil {
				t.Fatalf("failed log deletion removed branch: %v", err)
			}
		})
	}
}
