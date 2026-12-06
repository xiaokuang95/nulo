package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func gitDeliveryTestRepo(t *testing.T) string {
	t.Helper()
	isolated := t.TempDir()
	for key, value := range map[string]string{
		"GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": filepath.Join(isolated, "gitconfig"),
		"GIT_CONFIG_COUNT": "0", "GIT_TERMINAL_PROMPT": "0", "GIT_ALLOW_PROTOCOL": "file",
		"GIT_AUTHOR_NAME": "Delivery Test", "GIT_AUTHOR_EMAIL": "delivery@example.test",
		"GIT_COMMITTER_NAME": "Delivery Test", "GIT_COMMITTER_EMAIL": "delivery@example.test",
	} {
		t.Setenv(key, value)
	}
	for _, key := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_CONFIG", "GIT_CONFIG_PARAMETERS", "GIT_TEMPLATE_DIR"} {
		old, existed := os.LookupEnv(key)
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if existed {
				_ = os.Setenv(key, old)
			} else {
				_ = os.Unsetenv(key)
			}
		})
	}
	root := filepath.Join(t.TempDir(), "delivery repo")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, root, "init", "--template=", "-b", "main")
	gitDeliveryTestCommit(t, root, "initial")
	return root
}

func gitDeliveryTestCommit(t *testing.T, cwd, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(cwd, "delivery.txt"), []byte(text+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, cwd, "add", "delivery.txt")
	runGitTest(t, cwd, "-c", "commit.gpgsign=false", "commit", "-m", text)
}

func gitDeliveryTestApp(root string) (*app, *session) {
	s := &session{ID: "delivery", CWD: root, Real: true, Status: "idle", Branch: "main"}
	a := baseApp()
	a.host = newDesktopHost(hostOptions{Sync: true})
	a.sessions = []*session{s}
	return a, s
}

func gitDeliveryTestRun(t *testing.T, cwd, operation string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return gitDeliveryRun(ctx, cwd, operation)
}

func installFakeGitHubCLI(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	executable := filepath.Join(dir, "gh")
	if runtime.GOOS == "windows" {
		executable += ".exe"
	}
	build := exec.Command("go", "build", "-o", executable, "./testdata/fake-gh")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build fake GitHub CLI: %v\n%s", err, output)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GH_TEST_ARGS_FILE", filepath.Join(t.TempDir(), "args.json"))
	t.Setenv("GH_TEST_URL", "")
	t.Setenv("GH_TEST_ERROR", "")
	return os.Getenv("GH_TEST_ARGS_FILE")
}

func TestGitDeliveryPullRequestCreateViewAndSynchronization(t *testing.T) {
	root := gitDeliveryTestRepo(t)
	runGitTest(t, root, "switch", "-c", "feature/pr")
	runGitTest(t, root, "remote", "add", "origin", "https://github.com/owner/repo.git")
	runGitTest(t, root, "config", "branch.feature/pr.remote", "origin")
	runGitTest(t, root, "config", "branch.feature/pr.merge", "refs/heads/feature/pr")
	head := runGitTest(t, root, "rev-parse", "HEAD")
	runGitTest(t, root, "update-ref", "refs/remotes/origin/feature/pr", head)
	argsPath := installFakeGitHubCLI(t)

	url, err := gitDeliveryPR(context.Background(), root, false)
	if err != nil || url != "https://github.com/owner/repo/pull/17" {
		t.Fatalf("View PR = %q, %v", url, err)
	}
	argsData, err := os.ReadFile(argsPath)
	if err != nil {
		t.Fatal(err)
	}
	var args []string
	if err := json.Unmarshal(argsData, &args); err != nil {
		t.Fatal(err)
	}
	wantView := []string{"pr", "view", "owner:feature/pr", "--repo", "github.com/owner/repo", "--json", "url"}
	if !slices.Equal(args, wantView) {
		t.Fatalf("View PR args = %#v, want %#v", args, wantView)
	}

	url, err = gitDeliveryPR(context.Background(), root, true)
	if err != nil || url != "https://github.com/owner/repo/pull/17" {
		t.Fatalf("Create PR = %q, %v", url, err)
	}
	argsData, err = os.ReadFile(argsPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(argsData, &args); err != nil {
		t.Fatal(err)
	}
	wantCreate := []string{"pr", "create", "--fill", "--draft", "--repo", "github.com/owner/repo", "--head", "owner:feature/pr"}
	if !slices.Equal(args, wantCreate) {
		t.Fatalf("Create PR args = %#v, want %#v", args, wantCreate)
	}

	if err := os.Remove(argsPath); err != nil {
		t.Fatal(err)
	}
	gitDeliveryTestCommit(t, root, "ahead of upstream")
	if _, err := gitDeliveryPR(context.Background(), root, true); err == nil || !strings.Contains(err.Error(), "synchronize") {
		t.Fatalf("unsynchronized Create PR error = %v", err)
	}
	if _, err := os.Stat(argsPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unsynchronized branch invoked gh: %v", err)
	}
}

func TestGitDeliveryRejectsInvalidPullRequestURLAndReportsGHFailure(t *testing.T) {
	root := gitDeliveryTestRepo(t)
	runGitTest(t, root, "switch", "-c", "feature/pr")
	runGitTest(t, root, "remote", "add", "origin", "https://github.com/owner/repo.git")
	runGitTest(t, root, "config", "branch.feature/pr.remote", "origin")
	runGitTest(t, root, "config", "branch.feature/pr.merge", "refs/heads/feature/pr")
	runGitTest(t, root, "update-ref", "refs/remotes/origin/feature/pr", "HEAD")
	installFakeGitHubCLI(t)

	t.Setenv("GH_TEST_URL", "https://github.com.evil.test/owner/repo/pull/17")
	if _, err := gitDeliveryPR(context.Background(), root, false); err == nil || !strings.Contains(err.Error(), "did not return") {
		t.Fatalf("accepted invalid PR URL: %v", err)
	}
	t.Setenv("GH_TEST_ERROR", "simulated gh failure")
	if _, err := gitDeliveryPR(context.Background(), root, false); err == nil || !strings.Contains(err.Error(), "simulated gh failure") {
		t.Fatalf("lost gh failure: %v", err)
	}
}

func TestGitDeliveryNativePullRequestMenu(t *testing.T) {
	root := gitDeliveryTestRepo(t)
	a, s := gitDeliveryTestApp(root)
	installFakeGitHubCLI(t)
	tester := ui.NewTester(func(c *ui.Context) { a.gitDeliveryControls(c, s) }, 720, 500)
	tester.Frame()
	if err := tester.Click("PR"); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"View pull request", "Create draft pull request…"} {
		found := false
		for _, item := range tester.Menu() {
			if item == expected {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("PR menu missing %q: %v", expected, tester.Menu())
		}
	}
}

func TestGitDeliveryBranchCreationAndSelection(t *testing.T) {
	root := gitDeliveryTestRepo(t)
	subdir := filepath.Join(root, "subdir")
	if err := os.Mkdir(subdir, 0o700); err != nil {
		t.Fatal(err)
	}
	a, s := gitDeliveryTestApp(root)
	other := &session{ID: "shared", CWD: subdir, Real: true, Branch: "main"}
	a.sessions = append(a.sessions, other)
	runGitTest(t, root, "config", "branch.autoSetupMerge", "always")
	if err := a.gitDeliverySwitch(s, "feature/delivery", true); err != nil {
		t.Fatal(err)
	}
	if branch := runGitTest(t, root, "branch", "--show-current"); branch != "feature/delivery" || s.Branch != branch || other.Branch != branch {
		t.Fatalf("branch=%q sessions=%q/%q", branch, s.Branch, other.Branch)
	}
	if _, err := gitOutput(root, "rev-parse", "--verify", "@{upstream}"); err == nil {
		t.Fatal("new branch unexpectedly acquired an upstream")
	}
	branches, err := gitDeliveryBranches(root)
	if err != nil || !slices.Equal(branches, []string{"feature/delivery", "main"}) {
		t.Fatalf("branches=%v err=%v", branches, err)
	}
	if err := a.gitDeliverySwitch(s, "main", false); err != nil {
		t.Fatal(err)
	}
	for _, branch := range []string{"", "HEAD", "-option", "@{-1}", "bad name", "a..b", "x\ny"} {
		if err := a.gitDeliverySwitch(s, branch, true); err == nil {
			t.Errorf("accepted invalid branch %q", branch)
		}
	}
	if err := a.gitDeliverySwitch(s, "main", true); err == nil {
		t.Fatal("recreated an existing branch")
	}
	if err := a.gitDeliverySwitch(s, "missing", false); err == nil {
		t.Fatal("switched to a nonexistent local branch")
	}
	if got := runGitTest(t, root, "branch", "--show-current"); got != "main" {
		t.Fatalf("failed actions changed HEAD: %q", got)
	}
	if gitDeliveryBusy(root) {
		t.Fatal("failed branch action left the repository busy")
	}
	const unicodeBranch = "feature/交付-é"
	if err := a.gitDeliverySwitch(s, unicodeBranch, true); err != nil {
		t.Fatal(err)
	}
	branches, err = gitDeliveryBranches(root)
	if err != nil || !slices.Contains(branches, unicodeBranch) || s.Branch != unicodeBranch {
		t.Fatalf("Unicode branch=%q branches=%v err=%v", s.Branch, branches, err)
	}
	if err := a.gitDeliverySwitch(s, "main", false); err != nil {
		t.Fatal(err)
	}
	if err := a.gitDeliverySwitch(s, unicodeBranch, false); err != nil {
		t.Fatal(err)
	}
}

func TestGitDeliveryDirtyBranchRefusal(t *testing.T) {
	root := gitDeliveryTestRepo(t)
	a, s := gitDeliveryTestApp(root)
	runGitTest(t, root, "branch", "target")
	for _, kind := range []string{"untracked", "unstaged", "staged"} {
		t.Run(kind, func(t *testing.T) {
			path := filepath.Join(root, "delivery.txt")
			if kind == "untracked" {
				path = filepath.Join(root, "untracked.txt")
			}
			if err := os.WriteFile(path, []byte("keep this edit\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if kind == "staged" {
				runGitTest(t, root, "add", "delivery.txt")
			}
			for _, create := range []bool{false, true} {
				if err := a.gitDeliverySwitch(s, "target", create); err == nil || !strings.Contains(err.Error(), "uncommitted") {
					t.Fatalf("dirty switch create=%v: %v", create, err)
				}
			}
			if got := runGitTest(t, root, "branch", "--show-current"); got != "main" {
				t.Fatalf("dirty branch changed to %q", got)
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != "keep this edit\n" {
				t.Fatalf("edit lost: %q %v", data, err)
			}
			if kind == "untracked" {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			} else {
				runGitTest(t, root, "reset", "--hard", "HEAD")
			}
		})
	}
}

func TestGitDeliveryIgnoredFileIsNotOverwritten(t *testing.T) {
	root := gitDeliveryTestRepo(t)
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("private.txt\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, root, "add", ".gitignore")
	runGitTest(t, root, "commit", "-m", "ignore private file")
	runGitTest(t, root, "switch", "-c", "target")
	path := filepath.Join(root, "private.txt")
	if err := os.WriteFile(path, []byte("tracked on target\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, root, "add", "-f", "private.txt")
	runGitTest(t, root, "commit", "-m", "track private file")
	runGitTest(t, root, "switch", "main")
	if err := os.WriteFile(path, []byte("keep ignored content\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, s := gitDeliveryTestApp(root)
	if err := a.gitDeliverySwitch(s, "target", false); err == nil {
		t.Fatal("overwrote an ignored file")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "keep ignored content\n" {
		t.Fatalf("ignored content lost: %q %v", data, err)
	}
}

func TestGitDeliveryRefusesActiveSharedRepository(t *testing.T) {
	root := gitDeliveryTestRepo(t)
	a, s := gitDeliveryTestApp(root)
	runGitTest(t, root, "branch", "target")
	worktree := filepath.Join(t.TempDir(), "linked")
	runGitTest(t, root, "worktree", "add", "-b", "linked", worktree)
	other := &session{ID: "other", CWD: worktree, Real: true}
	a.sessions = append(a.sessions, other)
	engine := &sessionEngine{id: other.ID}
	a.host.engines[other.ID] = engine
	for _, reason := range []string{"running", "awaiting", "approval", "queued", "sending"} {
		other.Status, other.Messages = "idle", nil
		engine.prompts, engine.sending = nil, false
		switch reason {
		case "running", "awaiting":
			other.Status = reason
		case "approval":
			other.Messages = []message{{Blocks: []block{{Type: "approval", Approval: "pending"}}}}
		case "queued":
			engine.prompts = []desktopPrompt{{Text: "waiting"}}
		case "sending":
			engine.sending = true
		}
		if err := a.gitDeliverySwitch(s, "target", false); err == nil || !strings.Contains(err.Error(), "queued prompts") {
			t.Fatalf("accepted %s sibling worktree session: %v", reason, err)
		}
	}
	other.Status, engine.sending, engine.prompts = "idle", false, nil
	other.CWD = root
	other.Status = "running"
	if err := a.gitDeliverySwitch(s, "target", false); err == nil {
		t.Fatal("accepted running session in the same worktree")
	}
	other.CWD = t.TempDir() // An unrelated active workspace must not block delivery.
	if err := a.gitDeliverySwitch(s, "target", false); err != nil {
		t.Fatal(err)
	}
	if got := runGitTest(t, worktree, "branch", "--show-current"); got != "linked" {
		t.Fatalf("unrelated worktree branch changed: %q", got)
	}
	s.Status = "awaiting"
	if err := a.gitDeliverySwitch(s, "main", false); err == nil {
		t.Fatal("accepted awaiting selected session")
	}
}

func TestGitDeliveryManagedWorktreeKeepsOwnedBranch(t *testing.T) {
	root := gitDeliveryTestRepo(t)
	path := filepath.Join(t.TempDir(), "managed")
	runGitTest(t, root, "worktree", "add", "-b", "owned", path)
	a, s := gitDeliveryTestApp(path)
	a.host.worktrees[s.ID] = worktreeRecord{SessionID: s.ID, Root: root, Path: path, Branch: "owned", Active: true}
	if err := a.gitDeliverySwitch(s, "user-branch", true); err == nil || !strings.Contains(err.Error(), "Local") {
		t.Fatalf("managed branch change: %v", err)
	}
	if branch := runGitTest(t, path, "branch", "--show-current"); branch != "owned" {
		t.Fatalf("managed branch changed: %q", branch)
	}
}

func TestGitDeliveryConfigValues(t *testing.T) {
	root := gitDeliveryTestRepo(t)
	for _, tc := range []struct {
		name    string
		values  []string
		want    string
		wantErr bool
	}{
		{name: "missing"},
		{name: "empty", values: []string{""}},
		{name: "single", values: []string{"origin"}, want: "origin"},
		{name: "duplicate", values: []string{"origin", "origin"}, wantErr: true},
		{name: "duplicate empty", values: []string{"origin", ""}, wantErr: true},
		{name: "multiline", values: []string{"origin\nother"}, wantErr: true},
		{name: "carriage return", values: []string{"origin\r"}, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, value := range tc.values {
				runGitTest(t, root, "config", "--add", "delivery.value", value)
			}
			if len(tc.values) > 0 {
				t.Cleanup(func() { runGitTest(t, root, "config", "--unset-all", "delivery.value") })
			}
			got, err := gitDeliveryConfig(root, "delivery.value")
			if (err != nil) != tc.wantErr || got != tc.want {
				t.Fatalf("config=%q err=%v, want %q error=%v", got, err, tc.want, tc.wantErr)
			}
		})
	}
	runGitTest(t, root, "config", "delivery.value", "not-a-bool")
	if _, err := gitDeliveryConfig(root, "delivery.value", "--type=bool"); err == nil {
		t.Fatal("invalid boolean was treated as missing")
	}
	if _, err := gitDeliveryConfig(filepath.Join(root, "missing"), "delivery.value"); err == nil {
		t.Fatal("invalid workspace was treated as missing config")
	}
}

func TestGitDeliveryFetchPushUpstreamAndRejectedPush(t *testing.T) {
	seed := gitDeliveryTestRepo(t)
	origin := filepath.Join(t.TempDir(), "origin.git")
	runGitTest(t, seed, "init", "--bare", "--template=", "-b", "main", origin)
	runGitTest(t, seed, "remote", "add", "origin", origin)
	if _, err := gitDeliveryTestRun(t, seed, "Push"); err != nil {
		t.Fatal(err)
	}
	first, second := filepath.Join(t.TempDir(), "first"), filepath.Join(t.TempDir(), "second")
	runGitTest(t, seed, "clone", "--template=", origin, first)
	runGitTest(t, seed, "clone", "--template=", origin, second)
	// User push defaults and remote refspecs must not turn delivery into a force/multi-branch push.
	for _, clone := range []string{first, second} {
		runGitTest(t, clone, "config", "push.default", "matching")
		runGitTest(t, clone, "config", "remote.origin.push", "+refs/heads/*:refs/heads/*")
		runGitTest(t, clone, "config", "branch.main.pushRemote", "missing")
	}
	runGitTest(t, first, "branch", "private-local")
	gitDeliveryTestCommit(t, first, "first clone")
	if _, err := gitDeliveryTestRun(t, first, "Push"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitOutput(origin, "show-ref", "--verify", "--quiet", "refs/heads/private-local"); err == nil {
		t.Fatal("delivery pushed an unselected branch")
	}
	remoteHEAD := runGitTest(t, origin, "rev-parse", "refs/heads/main")
	gitDeliveryTestCommit(t, second, "divergent second clone")
	if _, err := gitDeliveryTestRun(t, second, "Push"); err == nil || !(strings.Contains(err.Error(), "rejected") || strings.Contains(err.Error(), "fetch first")) {
		t.Fatalf("expected rejected push with stderr, got %v", err)
	}
	if got := runGitTest(t, origin, "rev-parse", "refs/heads/main"); got != remoteHEAD {
		t.Fatal("rejected push rewrote the remote")
	}
	if _, err := gitDeliveryTestRun(t, second, "Fetch"); err != nil {
		t.Fatal(err)
	}
	if got := runGitTest(t, second, "rev-parse", "refs/remotes/origin/main"); got != remoteHEAD {
		t.Fatalf("fetch did not update remote tracking branch: %q", got)
	}
	runGitTest(t, origin, "update-ref", "refs/heads/stale", remoteHEAD)
	if _, err := gitDeliveryTestRun(t, second, "Fetch"); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, origin, "update-ref", "-d", "refs/heads/stale")
	if _, err := gitDeliveryTestRun(t, second, "Fetch"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitOutput(second, "show-ref", "--verify", "--quiet", "refs/remotes/origin/stale"); err == nil {
		t.Fatal("fetch did not prune the deleted remote branch")
	}
	a, s := gitDeliveryTestApp(first)
	if err := a.gitDeliverySwitch(s, "feature/publish", true); err != nil {
		t.Fatal(err)
	}
	if _, err := gitDeliveryTestRun(t, first, "Push"); err != nil {
		t.Fatal(err)
	}
	if got := runGitTest(t, first, "rev-parse", "--abbrev-ref", "@{upstream}"); got != "origin/feature/publish" {
		t.Fatalf("new upstream=%q", got)
	}
	// Existing upstreams are followed even with no origin and with a different branch name.
	runGitTest(t, first, "remote", "rename", "origin", "delivery")
	runGitTest(t, first, "config", "branch.feature/publish.merge", "refs/heads/review-target")
	if _, err := gitDeliveryTestRun(t, first, "Push"); err != nil {
		t.Fatal(err)
	}
	if got := runGitTest(t, origin, "rev-parse", "refs/heads/review-target"); got != remoteHEAD {
		t.Fatalf("wrong explicit upstream target: %q", got)
	}
	if _, err := gitDeliveryTestRun(t, first, "Fetch"); err != nil {
		t.Fatal(err)
	}
}

func TestGitDeliveryRefusesUnsafePushTargets(t *testing.T) {
	root := gitDeliveryTestRepo(t)
	if _, err := gitDeliveryTestRun(t, root, "Push"); err == nil {
		t.Fatal("push without origin accepted")
	}
	origin := filepath.Join(t.TempDir(), "origin.git")
	runGitTest(t, root, "init", "--bare", "--template=", origin)
	runGitTest(t, root, "remote", "add", "origin", origin)
	for _, value := range []string{"", "false", "no", "off", "0"} {
		runGitTest(t, root, "config", "remote.origin.mirror", value)
		if _, err := gitDeliveryPushTarget(root); err != nil {
			t.Fatalf("false mirror setting %q rejected: %v", value, err)
		}
	}
	for _, value := range []string{"true", "yes", "on", "1"} {
		runGitTest(t, root, "config", "remote.origin.mirror", value)
		if _, err := gitDeliveryPushTarget(root); err == nil || !strings.Contains(err.Error(), "mirror") {
			t.Fatalf("true mirror setting %q accepted: %v", value, err)
		}
	}
	runGitTest(t, root, "config", "--unset", "remote.origin.mirror")
	configPath := filepath.Join(root, ".git", "config")
	config, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, append(config, []byte("\n[remote \"origin\"]\n\tmirror\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := gitDeliveryPushTarget(root); err == nil || !strings.Contains(err.Error(), "mirror") {
		t.Fatalf("valueless (true) mirror setting accepted: %v", err)
	}
	runGitTest(t, root, "config", "remote.origin.mirror", "false")
	runGitTest(t, root, "config", "--add", "remote.origin.mirror", "false")
	if _, err := gitDeliveryPushTarget(root); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("duplicate mirror settings accepted: %v", err)
	}
	runGitTest(t, root, "config", "--unset-all", "remote.origin.mirror")
	runGitTest(t, root, "config", "--add", "remote.origin.pushurl", origin)
	runGitTest(t, root, "config", "--add", "remote.origin.pushurl", origin+"-other")
	if _, err := gitDeliveryPushTarget(root); err == nil {
		t.Fatal("multiple push URLs accepted")
	}
	runGitTest(t, root, "config", "--unset-all", "remote.origin.pushurl")
	runGitTest(t, root, "config", "branch.main.remote", ".")
	runGitTest(t, root, "config", "branch.main.merge", "refs/heads/main")
	if _, err := gitDeliveryPushTarget(root); err == nil {
		t.Fatal("local upstream accepted as delivery remote")
	}
	runGitTest(t, root, "config", "branch.main.remote", "origin")
	runGitTest(t, root, "config", "--add", "branch.main.merge", "")
	if _, err := gitDeliveryPushTarget(root); err == nil {
		t.Fatal("multiple upstream branches including an empty value accepted")
	}
	runGitTest(t, root, "switch", "--detach", "HEAD")
	if _, err := gitDeliveryTestRun(t, root, "Push"); err == nil || !strings.Contains(err.Error(), "detached") {
		t.Fatalf("detached push=%v", err)
	}
}

func TestGitDeliveryDuplicateOperationsAndTimeout(t *testing.T) {
	root := gitDeliveryTestRepo(t)
	path := filepath.Join(t.TempDir(), "linked")
	runGitTest(t, root, "worktree", "add", "-b", "linked", path)
	unlock, err := gitDeliveryLock(root)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if !gitDeliveryBusy(path) {
		t.Fatal("linked worktree does not see in-flight operation")
	}
	if runtime.GOOS == "windows" && !gitDeliveryBusy(strings.ToUpper(root)) {
		t.Fatal("repository lock is not shared across Windows path casing")
	}
	if release, err := gitDeliveryLock(path); err == nil {
		release()
		t.Fatal("duplicate worktree operation accepted")
	}
	a, s := gitDeliveryTestApp(root)
	if err := a.gitDeliverySwitch(s, "another", true); err == nil {
		t.Fatal("branch changed during network operation")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := gitDeliveryCommand(ctx, root, "git", "--version"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled command=%v", err)
	}
}

func TestGitDeliveryNativeBranchMenuAndCreationModal(t *testing.T) {
	root := gitDeliveryTestRepo(t)
	a, s := gitDeliveryTestApp(root)
	tt := ui.NewTester(func(c *ui.Context) { a.gitDeliveryControls(c, s) }, 720, 500)
	t.Cleanup(func() { delete(gitDeliveryForms, a) })
	func() {
		unlock, err := gitDeliveryLock(root)
		if err != nil {
			t.Fatal(err)
		}
		defer unlock()
		tt.Frame()
		for _, label := range []string{"Branch: main", "Fetch", "Push", "PR"} {
			if control, ok := tt.Access(label); !ok || !control.Disabled {
				t.Fatalf("busy control %q: %+v (found=%v)", label, control, ok)
			}
		}
	}()
	tt.Frame()
	for _, label := range []string{"Branch: main", "Fetch", "Push", "PR"} {
		if control, ok := tt.Access(label); !ok || control.Disabled {
			t.Fatalf("stale busy control %q: %+v (found=%v)", label, control, ok)
		}
	}
	if err := tt.Click("Branch: main"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("New branch…"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("New branch name"); err != nil {
		t.Fatal(err)
	}
	tt.Type("native/delivery")
	if err := tt.Click("Create branch"); err != nil {
		t.Fatal(err)
	}
	if s.Branch != "native/delivery" || gitDeliveryForms[a] != nil {
		t.Fatalf("native create: branch=%q form=%+v toast=%q", s.Branch, gitDeliveryForms[a], a.pendingToast)
	}
	if err := tt.Click("Branch: native/delivery"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("main"); err != nil {
		t.Fatal(err)
	}
	if s.Branch != "main" {
		t.Fatalf("menu did not switch branch: %q", s.Branch)
	}
	// An empty PATH proves the unavailable state without running any installed gh.
	t.Setenv("PATH", t.TempDir())
	if err := tt.Click("PR"); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range tt.Menu() {
		if item == "GitHub CLI (gh) unavailable" {
			found = true
		}
	}
	if !found {
		t.Fatalf("unavailable PR entry missing: %+v", tt.Menu())
	}
	if _, err := gitDeliveryPR(context.Background(), root, true); err == nil || !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("missing gh error=%v", err)
	}
}

func TestGitDeliveryGitHubRemoteValidation(t *testing.T) {
	for _, remote := range []string{"https://github.com/owner/repo.git", "git@github.com:owner/repo.git", "ssh://git@github.com/owner/repo"} {
		if repo, err := gitDeliveryGitHubRepo(remote); err != nil || repo != "owner/repo" {
			t.Errorf("%q: repo=%q err=%v", remote, repo, err)
		}
	}
	for _, remote := range []string{"https://example.test/owner/repo", "https://github.com.evil.test/owner/repo", "file:///tmp/repo", "https://github.com/owner/repo/extra", "https://github.com/owner/repo?x=y", "https://github.com/../repo", "https://github.com/-owner/repo"} {
		if _, err := gitDeliveryGitHubRepo(remote); err == nil {
			t.Errorf("accepted %q", remote)
		}
	}
}
