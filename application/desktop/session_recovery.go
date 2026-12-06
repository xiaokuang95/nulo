package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type desktopSessionRecovery struct {
	Version  int                             `json:"version"`
	ActiveID string                          `json:"activeId,omitempty"`
	Sessions map[string]desktopRecoveredChat `json:"sessions"`
}

type desktopRecoveredChat struct {
	Path      string            `json:"path"`
	CWD       string            `json:"cwd"`
	BaseCWD   string            `json:"baseCwd,omitempty"`
	OriginCWD string            `json:"originCwd,omitempty"`
	Title     string            `json:"title,omitempty"`
	Model     string            `json:"model,omitempty"`
	Thinking  string            `json:"thinking,omitempty"`
	Approval  string            `json:"approval,omitempty"`
	ForkOf    string            `json:"forkOf,omitempty"`
	Modified  int64             `json:"modified,omitempty"`
	Unsaved   bool              `json:"unsaved,omitempty"`
	Shell     sessionShellState `json:"shell"`
	Review    *savedChangeReview `json:"review,omitempty"`
	Prompts   []desktopPrompt   `json:"prompts,omitempty"`
	InFlight  *desktopPrompt    `json:"inFlight,omitempty"`
}

func desktopSessionRecoveryPath(agentDir string) string {
	return filepath.Join(agentDir, "desktop-session-state.json")
}

func (h *desktopHost) loadSessionRecovery(a *app) (string, error) {
	data, err := os.ReadFile(desktopSessionRecoveryPath(h.agentDir))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		h.recoveryErr = err
		return "", err
	}
	var saved desktopSessionRecovery
	if err = json.Unmarshal(data, &saved); err == nil && saved.Version != 1 {
		err = fmt.Errorf("unsupported desktop session state version %d", saved.Version)
	}
	if err != nil {
		h.recoveryErr = err
		return "", fmt.Errorf("%s: %w (original file retained)", desktopSessionRecoveryPath(h.agentDir), err)
	}
	if a.shellStates == nil {
		a.shellStates = make(map[string]sessionShellState)
	}
	h.recoveredPrompts = make(map[string][]desktopPrompt)
	h.recoveredInFlight = make(map[string]*desktopPrompt)
	for id, record := range saved.Sessions {
		s := a.sessionByID(id)
		if s == nil && record.Unsaved {
			// Only recreate an unsent SDK chat, never a deleted history file.
			if len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' || !filepath.IsAbs(record.Path) || !filepath.IsAbs(record.CWD) || !strings.HasSuffix(filepath.Base(record.Path), "_"+id+".jsonl") {
				continue
			}
			if _, err := os.Stat(record.Path); !errors.Is(err, os.ErrNotExist) {
				continue
			}
			cwd := record.BaseCWD
			if cwd == "" {
				cwd = record.CWD
			}
			g := h.ensureProject(a, cwd, false)
			s = &session{
				ID: id, Path: record.Path, CWD: record.CWD, BaseCWD: cwd, OriginCWD: record.OriginCWD,
				Project: g.Key, TrustRoot: projectTrustRoot(cwd), Title: record.Title,
				Model: record.Model, Thinking: record.Thinking, Approval: record.Approval,
				ForkOf: record.ForkOf, Modified: record.Modified, Branch: gitBranch(record.CWD), Env: "Local",
				Status: "idle", Started: "now", Updated: "now", Welcome: true, Real: true, Unpersisted: true,
			}
			if worktree, ok := h.worktreeFor(id); ok && worktree.Active {
				if info, err := os.Stat(worktree.Path); err == nil && info.IsDir() {
					s.CWD, s.Branch, s.Env, s.Worktree = worktree.Path, worktree.Branch, "Worktree", filepath.Base(worktree.Path)
				}
			}
			a.applyModelFields(s)
			a.sessions = append(a.sessions, s)
		}
		if s == nil {
			continue
		}
		// A removed worktree leaves the SDK header at its original directory.
		if _, tracked := h.worktreeFor(id); !tracked && record.Path == s.Path && filepath.IsAbs(record.BaseCWD) {
			s.BaseCWD, s.CWD = record.BaseCWD, record.BaseCWD
			s.TrustRoot = projectTrustRoot(s.BaseCWD)
			s.Branch, s.Env, s.Worktree = gitBranch(s.CWD), "Local", ""
		}
		if record.Approval != "" {
			s.Approval = record.Approval
		}
		a.shellStates[id] = record.Shell
		restoreChangeReview(s, record.Review)
		if len(record.Prompts) > 0 {
			h.recoveredPrompts[id] = record.Prompts
			s.Status = "paused"
		}
		if record.InFlight != nil {
			prompt := *record.InFlight
			h.recoveredInFlight[id] = &prompt
			s.Status = "paused"
		}
	}
	return saved.ActiveID, nil
}

// Capture UI state on the window thread; prompt workers dispatch here too.
func (h *desktopHost) saveSessionRecovery(a *app) error {
	if h.agentDir == "" {
		return nil
	}
	h.recoveryMu.Lock()
	defer h.recoveryMu.Unlock()
	h.mu.Lock()
	closed := h.closed
	h.mu.Unlock()
	if closed {
		return nil
	}
	if h.recoveryErr != nil {
		return fmt.Errorf("recovery file needs attention; original retained: %w", h.recoveryErr)
	}
	saved := desktopSessionRecovery{Version: 1, ActiveID: a.activeID, Sessions: make(map[string]desktopRecoveredChat)}
	for _, s := range a.sessions {
		if !s.Real || s.Path == "" {
			continue
		}
		shell := a.shellStates[s.ID]
		if s.ID == a.activeID {
			shell = a.currentShellState()
		}
		_, statErr := os.Stat(s.Path)
		if statErr == nil {
			s.Unpersisted = false
		}
		queued, inFlight := h.promptState(s)
		saved.Sessions[s.ID] = desktopRecoveredChat{
			Path: s.Path, CWD: s.CWD, BaseCWD: s.BaseCWD, OriginCWD: s.OriginCWD,
			Title: s.Title, Model: s.Model, Thinking: s.Thinking, Approval: s.Approval,
			ForkOf: s.ForkOf, Modified: s.Modified, Unsaved: s.Unpersisted && errors.Is(statErr, os.ErrNotExist),
			Shell: shell, Review: captureChangeReview(s), Prompts: queued, InFlight: inFlight,
		}
	}
	if err := os.MkdirAll(h.agentDir, 0o755); err != nil {
		return err
	}
	file, err := os.CreateTemp(h.agentDir, ".desktop-session-state-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := file.Chmod(0o600); err != nil {
		return err
	}
	if err := json.NewEncoder(file).Encode(saved); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), desktopSessionRecoveryPath(h.agentDir))
}

func (a *app) currentShellState() sessionShellState {
	return sessionShellState{
		Draft: a.draft, Attachments: append([]string(nil), a.attachments...),
		ThreadScroll: a.threadScroll, DockTab: a.dockTab,
	}
}

func (a *app) saveSessionRecovery() {
	if a.host != nil {
		if err := a.host.saveSessionRecovery(a); err != nil {
			a.pendingToast = "Draft recovery: " + err.Error()
		}
	}
}

func (a *app) scheduleSessionRecovery() {
	if a.host == nil || a.shuttingDown {
		return
	}
	if a.recoveryTimer != nil {
		a.recoveryTimer.Stop()
	}
	if a.win == nil {
		a.saveSessionRecovery()
		return
	}
	host := a.host
	a.recoveryTimer = time.AfterFunc(300*time.Millisecond, func() {
		host.onMain(func() {
			if !a.shuttingDown && a.host == host {
				a.saveSessionRecovery()
			}
		})
	})
}
