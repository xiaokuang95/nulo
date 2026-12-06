package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Locks cover the common Git directory, including linked worktrees and other windows.
var gitDeliveryOperations sync.Map

// Only open forms are retained; all access is on the window thread.
var gitDeliveryForms = map[*app]*gitDeliveryForm{}

type gitDeliveryForm struct {
	open      bool
	sessionID string
	cwd, name string
}

// gitDeliveryControls is the entry point for the Changes dock, including clean repos.
func (a *app) gitDeliveryControls(c *ui.Context, s *session) {
	if s == nil || !s.Real || s.CWD == "" || a.host == nil {
		return
	}
	busy := gitDeliveryBusy(s.CWD)
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		b := a.smallButton(c, "Branch: "+s.Branch).MaxWidth(180).Clip().Tooltip(s.Branch).Disabled(busy)
		b.Menu(func(m *ui.Menu) {
			branches, err := gitDeliveryBranches(s.CWD)
			if err != nil {
				m.Item("Branches unavailable").Disabled(true)
				a.pendingToast = "Branches: " + err.Error()
				return
			}
			current, _ := gitDeliveryCurrentBranch(s.CWD)
			for _, branch := range branches {
				if m.Item(branch).Checked(branch == current).Disabled(busy).Chosen() {
					if err := a.gitDeliverySwitch(s, branch, false); err != nil {
						a.pendingToast = "Switch branch: " + err.Error()
					}
				}
			}
			m.Separator()
			if m.Item("New branch…").Disabled(busy).Chosen() {
				gitDeliveryForms[a] = &gitDeliveryForm{open: true, sessionID: s.ID, cwd: s.CWD}
			}
		})
		if a.smallButton(c, "Fetch").Disabled(busy).Clicked() {
			a.startGitDelivery(s, "Fetch")
		}
		if a.smallButton(c, "Push").Disabled(busy).Clicked() {
			a.startGitDelivery(s, "Push")
		}
		pr := a.smallButton(c, "PR").Disabled(busy)
		pr.Menu(func(m *ui.Menu) {
			if _, err := exec.LookPath("gh"); err != nil {
				m.Item("GitHub CLI (gh) unavailable").Disabled(true)
				return
			}
			if m.Item("View pull request").Disabled(busy).Chosen() {
				a.startGitDelivery(s, "View PR")
			}
			if m.Item("Create draft pull request…").Disabled(busy).Chosen() {
				a.startGitDelivery(s, "Create PR")
			}
		})
	})
	if form := gitDeliveryForms[a]; form != nil {
		p := a.pal()
		ui.Modal(c, &form.open, func() {
			ui.Text(c, "Create and switch branch").FontSize(17).TextColor(p.text)
			ui.TextInputBase(c, &form.name).FillWidth().Height(34).Padding(0, 10).
				Border(1, p.lineStrong).Background(p.surface2).TextColor(p.text).
				Label("New branch name").AutoFocus()
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if a.button(c, "Cancel").Clicked() {
					form.open = false
				}
				if a.primaryButton(c, "Create branch", "").Clicked() {
					target := a.sessionByID(form.sessionID)
					if target == nil || target.CWD != form.cwd {
						a.pendingToast = "Create branch: session workspace changed"
					} else if err := a.gitDeliverySwitch(target, form.name, true); err != nil {
						a.pendingToast = "Create branch: " + err.Error()
					} else {
						form.open = false
					}
				}
			})
		})
		if !form.open {
			delete(gitDeliveryForms, a)
		}
	}
}

func gitDeliveryRepoKey(cwd string) (string, error) {
	if cwd == "" {
		return "", errors.New("workspace is required")
	}
	out, err := gitOutput(cwd, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", err
	}
	return projectPathKey(strings.TrimSpace(string(out))), nil
}

func gitDeliveryBusy(cwd string) bool {
	busy := false
	gitDeliveryOperations.Range(func(_, _ any) bool { busy = true; return false })
	if !busy {
		return false
	}
	key, err := gitDeliveryRepoKey(cwd)
	if err != nil {
		return false
	}
	_, busy = gitDeliveryOperations.Load(key)
	return busy
}

func gitDeliveryLock(cwd string) (func(), error) {
	key, err := gitDeliveryRepoKey(cwd)
	if err != nil {
		return nil, err
	}
	if _, loaded := gitDeliveryOperations.LoadOrStore(key, true); loaded {
		return nil, errors.New("a Git delivery operation is already in progress for this repository")
	}
	return func() { gitDeliveryOperations.Delete(key) }, nil
}

func gitDeliveryBranches(cwd string) ([]string, error) {
	out, err := gitOutput(cwd, "for-each-ref", "--sort=refname", "--format=%(refname:strip=2)", "refs/heads/")
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(string(out))
	if text == "" {
		return nil, nil
	}
	return strings.Split(text, "\n"), nil
}

func gitDeliveryCurrentBranch(cwd string) (string, error) {
	out, err := gitOutput(cwd, "symbolic-ref", "--quiet", "HEAD")
	if err != nil {
		return "", errors.New("select a local branch first (HEAD is detached or unavailable)")
	}
	ref := strings.TrimSpace(string(out))
	if !strings.HasPrefix(ref, "refs/heads/") {
		return "", errors.New("HEAD does not name a local branch")
	}
	branch := strings.TrimPrefix(ref, "refs/heads/")
	return branch, gitDeliveryValidateBranch(cwd, branch)
}

func gitDeliveryValidateBranch(cwd, branch string) error {
	if branch == "" || branch == "HEAD" || strings.HasPrefix(branch, "-") {
		return errors.New("invalid branch name")
	}
	_, err := gitOutput(cwd, "check-ref-format", "refs/heads/"+branch)
	if err != nil {
		return fmt.Errorf("invalid branch name %q", branch)
	}
	return nil
}

func (a *app) gitDeliverySessionBusy(s *session) bool {
	if s.Status == "running" || s.Status == "awaiting" || s.pendingApproval() != nil {
		return true
	}
	if a.host == nil {
		return false
	}
	if len(a.host.queuedPrompts(s)) > 0 {
		return true
	}
	if e := a.host.engine(s); e != nil {
		a.host.mu.Lock()
		sending := e.sending
		a.host.mu.Unlock()
		return sending
	}
	return false
}

// gitDeliverySwitch creates only on explicit request, never guesses remote branches.
func (a *app) gitDeliverySwitch(s *session, branch string, create bool) error {
	if s == nil || !s.Real || a.host == nil {
		return errors.New("branch changes require a live session")
	}
	unlock, err := gitDeliveryLock(s.CWD)
	if err != nil {
		return err
	}
	defer unlock()
	if err := gitDeliveryValidateBranch(s.CWD, branch); err != nil {
		return err
	}
	key, _ := gitDeliveryRepoKey(s.CWD)
	for _, other := range append([]*session{s}, a.sessions...) {
		if other == nil || !other.Real || !a.gitDeliverySessionBusy(other) {
			continue
		}
		otherKey, err := gitDeliveryRepoKey(other.CWD)
		if (err == nil && otherKey == key) || projectPathKey(other.CWD) == projectPathKey(s.CWD) {
			return errors.New("stop running/awaiting sessions and drain queued prompts in this repository before changing branch")
		}
	}
	root := gitRoot(s.CWD)
	// Existing cleanup owns and force-deletes record.Branch; never retarget that ownership.
	for _, record := range a.host.worktrees {
		if record.Path != "" && projectPathKey(record.Path) == projectPathKey(root) {
			return errors.New("switch this session to Local before changing branch; managed worktrees keep their owned branch")
		}
	}
	out, err := gitOutput(s.CWD, "status", "--porcelain=v1", "--untracked-files=all", "--ignore-submodules=none", "-z")
	if err != nil {
		return err
	}
	if len(out) != 0 {
		return errors.New("commit or discard uncommitted changes before changing branch")
	}
	if create {
		_, err = gitOutput(s.CWD, "switch", "--no-overwrite-ignore", "--no-track", "-c", branch, "--")
	} else {
		if _, err := gitOutput(s.CWD, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err != nil {
			return fmt.Errorf("local branch %q does not exist", branch)
		}
		_, err = gitOutput(s.CWD, "switch", "--no-overwrite-ignore", "--no-guess", "--", branch)
	}
	if err != nil {
		return err
	}
	a.refreshGitDelivery(s.CWD)
	a.pendingToast = "Switched to " + branch
	return nil
}

func (a *app) refreshGitDelivery(cwd string) {
	root := gitRoot(cwd)
	if root == "" {
		return
	}
	branch, err := gitDeliveryCurrentBranch(cwd)
	if err != nil {
		branch = "Detached HEAD"
	}
	for _, other := range a.sessions {
		if other.Real && projectPathKey(gitRoot(other.CWD)) == projectPathKey(root) {
			other.Branch = branch
			a.invalidateFileIndex(other.CWD)
			a.requestChanges(other)
		}
	}
	for i := range a.projects {
		if projectPathKey(gitRoot(a.projects[i].CWD)) == projectPathKey(root) {
			a.projects[i].Branch = branch
		}
	}
}

// Network commands always run on a worker, even with a synchronous SDK test host.
func (a *app) startGitDelivery(s *session, operation string) {
	if s == nil || !s.Real || a.host == nil || a.win == nil || a.shuttingDown {
		a.pendingToast = operation + ": a live desktop window is required"
		return
	}
	unlock, err := gitDeliveryLock(s.CWD)
	if err != nil {
		a.pendingToast = operation + ": " + err.Error()
		return
	}
	cwd, id, host, win := s.CWD, s.ID, a.host, a.win
	a.pendingToast = operation + "…"
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		result, err := gitDeliveryRun(ctx, cwd, operation)
		// Completion must redraw with the lock already released, even if Update runs immediately.
		unlock()
		win.Update(func() {
			if a.shuttingDown || a.host != host {
				return
			}
			if err != nil {
				a.pendingToast = operation + ": " + err.Error()
				return
			}
			a.pendingToast = result
			if cur := a.sessionByID(id); cur != nil && cur.CWD == cwd {
				a.refreshGitDelivery(cwd)
			}
			if operation == "View PR" || operation == "Create PR" {
				if err := mygo.Shell.OpenExternal(result); err != nil {
					a.pendingToast = "Open PR: " + err.Error() + " · " + result
				}
			}
		})
	}()
}

func gitDeliveryCommand(ctx context.Context, cwd, executable string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=Never", "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1")
	cmd.WaitDelay = time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

func gitDeliveryConfig(cwd, key string, flags ...string) (string, error) {
	args := append([]string{"config", "--null", "--get-all"}, flags...)
	out, err := gitDeliveryCommand(context.Background(), cwd, "git", append(args, key)...)
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return "", nil // --get-all reports a missing key with status 1.
		}
		return "", err
	}
	values := bytes.Split(out, []byte{0})
	if len(values) != 2 || len(values[1]) != 0 || bytes.ContainsAny(values[0], "\r\n") {
		return "", fmt.Errorf("ambiguous Git config for %s", key)
	}
	return string(values[0]), nil
}

func gitDeliveryRemoteURL(cwd, remote string, push bool) (string, error) {
	if remote == "" || remote == "." || strings.HasPrefix(remote, "-") {
		return "", errors.New("a named remote is required (origin for a branch without upstream)")
	}
	if _, err := gitOutput(cwd, "check-ref-format", "refs/remotes/"+remote+"/delivery"); err != nil {
		return "", errors.New("invalid remote name")
	}
	args := []string{"remote", "get-url", "--all"}
	if push {
		args = append(args, "--push")
	}
	out, err := gitOutput(cwd, append(args, "--", remote)...)
	if err != nil {
		return "", fmt.Errorf("remote %q is unavailable: %w", remote, err)
	}
	value := strings.TrimSuffix(string(out), "\n")
	if value == "" || strings.ContainsAny(value, "\r\n") {
		return "", fmt.Errorf("remote %q must have exactly one URL", remote)
	}
	return value, nil
}

type gitDeliveryTarget struct {
	branch, remote, merge string
	newUpstream           bool
}

func gitDeliveryPushTarget(cwd string) (gitDeliveryTarget, error) {
	branch, err := gitDeliveryCurrentBranch(cwd)
	if err != nil {
		return gitDeliveryTarget{}, err
	}
	remote, err := gitDeliveryConfig(cwd, "branch."+branch+".remote")
	if err != nil {
		return gitDeliveryTarget{}, err
	}
	merge, err := gitDeliveryConfig(cwd, "branch."+branch+".merge")
	if err != nil {
		return gitDeliveryTarget{}, err
	}
	target := gitDeliveryTarget{branch: branch, remote: remote, merge: merge}
	if remote == "" && merge == "" {
		target.remote, target.merge, target.newUpstream = "origin", "refs/heads/"+branch, true
	} else if remote == "" || !strings.HasPrefix(merge, "refs/heads/") {
		return target, errors.New("branch upstream is incomplete or is not a remote branch")
	}
	if err := gitDeliveryValidateBranch(cwd, strings.TrimPrefix(target.merge, "refs/heads/")); err != nil {
		return target, err
	}
	if _, err := gitDeliveryRemoteURL(cwd, target.remote, true); err != nil {
		return target, err
	}
	mirror, err := gitDeliveryConfig(cwd, "remote."+target.remote+".mirror", "--type=bool")
	if err != nil {
		return target, err
	}
	if mirror != "" && mirror != "false" {
		return target, errors.New("mirror remotes are not supported for delivery")
	}
	return target, nil
}

func gitDeliveryRun(ctx context.Context, cwd, operation string) (string, error) {
	switch operation {
	case "Fetch":
		remote := "origin"
		if branch, err := gitDeliveryCurrentBranch(cwd); err == nil {
			configured, err := gitDeliveryConfig(cwd, "branch."+branch+".remote")
			if err != nil {
				return "", err
			}
			if configured != "" {
				remote = configured
			}
		}
		if _, err := gitDeliveryRemoteURL(cwd, remote, false); err != nil {
			return "", err
		}
		_, err := gitDeliveryCommand(ctx, cwd, "git", "fetch", "--prune", "--", remote)
		return "Fetched " + remote, err
	case "Push":
		target, err := gitDeliveryPushTarget(cwd)
		if err != nil {
			return "", err
		}
		// An explicit refspec bypasses push.default, pushRemote and configured wildcard/force refspecs.
		args := []string{"push", "--no-follow-tags", "--recurse-submodules=no"}
		if target.newUpstream {
			args = append(args, "--set-upstream")
		}
		args = append(args, "--", target.remote, "refs/heads/"+target.branch+":"+target.merge)
		_, err = gitDeliveryCommand(ctx, cwd, "git", args...)
		return "Pushed " + target.branch + " to " + target.remote, err
	case "View PR", "Create PR":
		return gitDeliveryPR(ctx, cwd, operation == "Create PR")
	default:
		return "", errors.New("unknown Git delivery operation")
	}
}

func gitDeliveryGitHubRepo(remoteURL string) (string, error) {
	if strings.HasPrefix(remoteURL, "git@github.com:") {
		remoteURL = "ssh://git@github.com/" + strings.TrimPrefix(remoteURL, "git@github.com:")
	}
	u, err := url.Parse(remoteURL)
	if err != nil || u.Host != "github.com" || (u.Scheme != "https" && u.Scheme != "ssh") || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("PR delivery requires an HTTPS or SSH github.com remote")
	}
	repo := strings.TrimSuffix(strings.TrimPrefix(u.Path, "/"), ".git")
	parts := strings.Split(repo, "/")
	if len(parts) != 2 {
		return "", errors.New("invalid GitHub repository URL")
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.HasPrefix(part, "-") {
			return "", errors.New("invalid GitHub repository name")
		}
		for _, r := range part {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._-", r)) {
				return "", errors.New("invalid GitHub repository name")
			}
		}
	}
	return repo, nil
}

func gitDeliveryPR(ctx context.Context, cwd string, create bool) (string, error) {
	gh, err := exec.LookPath("gh")
	if err != nil {
		return "", errors.New("GitHub CLI (gh) is unavailable; install and authenticate it separately to use PR delivery")
	}
	target, err := gitDeliveryPushTarget(cwd)
	if err != nil {
		return "", err
	}
	if target.newUpstream {
		return "", errors.New("push this branch and establish its upstream before using PR delivery")
	}
	remoteURL, err := gitDeliveryRemoteURL(cwd, target.remote, true)
	if err != nil {
		return "", err
	}
	repo, err := gitDeliveryGitHubRepo(remoteURL)
	if err != nil {
		return "", err
	}
	head := strings.SplitN(repo, "/", 2)[0] + ":" + strings.TrimPrefix(target.merge, "refs/heads/")
	args := []string{"pr", "view", head, "--repo", "github.com/" + repo, "--json", "url"}
	if create {
		local, err := gitOutput(cwd, "rev-parse", "--verify", "HEAD")
		if err != nil {
			return "", err
		}
		upstream, err := gitOutput(cwd, "rev-parse", "--verify", "@{upstream}")
		if err != nil || !bytes.Equal(local, upstream) {
			return "", errors.New("push and synchronize this branch with its upstream before creating a PR")
		}
		// --head prevents gh from offering to push or fork the repository.
		args = []string{"pr", "create", "--fill", "--draft", "--repo", "github.com/" + repo, "--head", head}
	}
	out, err := gitDeliveryCommand(ctx, cwd, gh, args...)
	if err != nil {
		return "", err
	}
	link := strings.TrimSpace(string(out))
	if !create {
		var result struct {
			URL string `json:"url"`
		}
		if err := json.Unmarshal(out, &result); err != nil {
			return "", fmt.Errorf("invalid gh PR response: %w", err)
		}
		link = result.URL
	}
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Host != "github.com" || !strings.HasPrefix(u.Path, "/"+repo+"/pull/") || u.User != nil {
		return "", errors.New("gh did not return a GitHub pull request URL for the selected repository")
	}
	return link, nil
}
