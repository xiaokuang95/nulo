package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestGitChangesIncludesEveryFileAndUntrackedDirectory(t *testing.T) {
	root := gitTestRepo(t)
	for i := 0; i < 65; i++ {
		writeFile(t, filepath.Join(root, "new", fmt.Sprintf("file-%03d.txt", i)), "new file\n")
	}
	writeFile(t, filepath.Join(root, " leading.txt"), "preserve the filename\n")
	changes, err := gitChanges(root)
	if err != nil || changes == nil || len(changes.Files) != 66 {
		t.Fatalf("complete inventory = %+v, err=%v", changes, err)
	}
	if changes.Files[0].Path != " leading.txt" {
		t.Fatalf("filename was trimmed: %q", changes.Files[0].Path)
	}
	for _, file := range changes.Files {
		if file.DiffError != "" || len(file.Diff) == 0 {
			t.Fatalf("missing diff for %q: %s", file.Path, file.DiffError)
		}
	}
	runGit(t, root, "add", "-A")
	writeFile(t, filepath.Join(root, "not-staged.txt"), "not staged\n")
	changes, err = gitChanges(root)
	if err != nil || changes == nil || len(changes.Files) != 67 || changes.Staged {
		t.Fatalf("untracked file incorrectly counted as staged: %+v, err=%v", changes, err)
	}
}

func TestGitDiffForStagedFileBeforeFirstCommit(t *testing.T) {
	root := t.TempDir()
	runGit(t, root, "init")
	writeFile(t, filepath.Join(root, "first.txt"), "first commit content\n")
	runGit(t, root, "add", "first.txt")
	changes, err := gitChanges(root)
	if err != nil || changes == nil || len(changes.Files) != 1 {
		t.Fatalf("changes=%+v, err=%v", changes, err)
	}
	file := changes.Files[0]
	if file.DiffError != "" || !strings.Contains(strings.Join(file.Diff, "\n"), "+first commit content") {
		t.Fatalf("initial staged diff=%+v, err=%s", file.Diff, file.DiffError)
	}
}

func TestChangedDiffInvalidatesReviewBeyondPreview(t *testing.T) {
	root := gitTestRepo(t)
	lines := make([]string, 500)
	for i := range lines {
		lines[i] = fmt.Sprintf("line-%03d", i)
	}
	writeFile(t, filepath.Join(root, "README.md"), strings.Join(lines, "\n")+"\n")
	t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
	a := newAppWithHost(hostOptions{Workspace: root, AgentDir: t.TempDir(), Trusted: true, Sync: true})
	defer a.closeHost()
	s := a.active()
	a.requestChanges(s)
	if s.Changes == nil || len(s.Changes.Files) != 1 {
		t.Fatalf("changes=%+v", s.Changes)
	}
	file := &s.Changes.Files[0]
	file.Reviewed, file.Note = true, "keep the file note"
	file.Comments = []reviewComment{{Row: 1, Text: "old line comment"}}
	a.requestChanges(s)
	if !s.Changes.Files[0].Reviewed || len(s.Changes.Files[0].Comments) != 1 {
		t.Fatal("unchanged refresh lost review state")
	}
	lines[499] = "changed beyond line 400"
	writeFile(t, filepath.Join(root, "README.md"), strings.Join(lines, "\n")+"\n")
	a.requestChanges(s)
	file = &s.Changes.Files[0]
	if file.Reviewed || len(file.Comments) != 0 || file.Note != "keep the file note" {
		t.Fatalf("stale review state survived: %+v", file)
	}
	if len(file.Diff) < 500 || !strings.Contains(strings.Join(file.Diff, "\n"), "changed beyond line 400") {
		t.Fatal("full patch was truncated in the model")
	}
	a.openDock(0)
	tester := ui.NewTester(a.view, 1440, 900)
	tester.Frame()
	if err := tester.Click("Show full diff"); err != nil {
		t.Fatal(err)
	}
	if !file.Expanded {
		t.Fatal("full-diff control did not expand the actual patch")
	}
}

func TestGitReviewSurvivesRestartAndInvalidatesChangedDiff(t *testing.T) {
	opts := recoveryTestOptions(t)
	opts.Workspace = gitTestRepo(t)
	path := filepath.Join(opts.Workspace, "README.md")
	writeFile(t, path, "first review change\n")
	a := newAppWithHost(opts)
	s := a.active()
	persistTestChat(t, a, s, "review this change")
	a.requestChanges(s)
	file := &s.Changes.Files[0]
	file.Note, file.Reviewed = "keep file note", true
	file.Comments = []reviewComment{{Row: 5, Label: "1", Text: "keep line note", Time: "now"}}
	a.closeHost()

	b := newAppWithHost(opts)
	restored := b.active()
	if restored.ID != s.ID || restored.Changes == nil || len(restored.Changes.Files) != 1 {
		t.Fatalf("review session not restored: %+v", restored)
	}
	file = &restored.Changes.Files[0]
	if !file.Reviewed || file.Note != "keep file note" || len(file.Comments) != 1 || file.Comments[0].Text != "keep line note" {
		t.Fatalf("review was lost on restart: %+v", file)
	}
	writeFile(t, path, "different review change\n")
	b.requestChanges(restored)
	file = &restored.Changes.Files[0]
	if file.Reviewed || len(file.Comments) != 0 || file.Note != "keep file note" {
		t.Fatalf("stale review survived a changed diff: %+v", file)
	}
	b.closeHost()

	c := newAppWithHost(opts)
	defer c.closeHost()
	file = &c.active().Changes.Files[0]
	if file.Reviewed || len(file.Comments) != 0 || file.Note != "keep file note" {
		t.Fatalf("invalidated review returned after restart: %+v", file)
	}
	c.newSessionFor(c.projectByKey(c.active().Project))
	if file := c.active().Changes.Files[0]; file.Note != "" || file.Reviewed || len(file.Comments) != 0 {
		t.Fatalf("review leaked to an independent chat: %+v", file)
	}
}

func TestGitReviewRejectsChangedDiffAndAnotherWorkspace(t *testing.T) {
	opts := recoveryTestOptions(t)
	opts.Workspace = gitTestRepo(t)
	path := filepath.Join(opts.Workspace, "README.md")
	writeFile(t, path, "reviewed bytes\n")
	a := newAppWithHost(opts)
	s := a.active()
	persistTestChat(t, a, s, "review while open")
	a.requestChanges(s)
	file := &s.Changes.Files[0]
	file.Reviewed, file.Note = true, "file reminder"
	file.Comments = []reviewComment{{Row: 5, Label: "1", Text: "old line"}}
	saved := captureChangeReview(s)
	other := &session{CWD: t.TempDir()}
	restoreChangeReview(other, saved)
	if other.Changes != nil {
		t.Fatal("review restored into another workspace")
	}
	s.CWD = other.CWD
	if captureChangeReview(s) != nil {
		t.Fatal("old workspace review saved under a new workspace")
	}
	s.CWD = opts.Workspace
	a.closeHost()
	writeFile(t, path, "changed while app closed\n")
	b := newAppWithHost(opts)
	defer b.closeHost()
	file = &b.active().Changes.Files[0]
	if file.Reviewed || len(file.Comments) != 0 || file.Note != "file reminder" {
		t.Fatalf("review on changed bytes was restored: %+v", file)
	}
}

func TestMergeWorktreeRejectsUncommittedSourceChanges(t *testing.T) {
	root := gitTestRepo(t)
	t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
	a := newAppWithHost(hostOptions{Workspace: root, AgentDir: t.TempDir(), Trusted: true, Sync: true})
	defer a.closeHost()
	s := a.active()
	if err := a.host.switchEnvironment(a, s, "Worktree"); err != nil {
		t.Fatal(err)
	}
	before, err := gitOutput(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(s.CWD, "README.md"), "uncommitted worktree edit\n")
	runGit(t, s.CWD, "add", "README.md")
	writeFile(t, filepath.Join(s.CWD, "untracked.txt"), "also keep this\n")
	if err := a.host.mergeWorktree(a, s); err == nil || !strings.Contains(err.Error(), "only committed changes") {
		t.Fatalf("merge should explain uncommitted changes: %v", err)
	}
	after, err := gitOutput(root, "rev-parse", "HEAD")
	if err != nil || string(after) != string(before) {
		t.Fatalf("rejected merge changed local HEAD: %q -> %q, %v", before, after, err)
	}
	if _, err := os.Stat(filepath.Join(s.CWD, "untracked.txt")); err != nil {
		t.Fatalf("source work was lost: %v", err)
	}
}
