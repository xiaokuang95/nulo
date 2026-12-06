package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/egoist/mygo"
	ui "github.com/egoist/mygo/ui"
)

type projectRegistration struct {
	Path   string `json:"path"`
	Hidden bool   `json:"hidden,omitempty"`
}

func projectPathKey(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	return path
}

func (a *app) projectRegistrations() []projectRegistration {
	var projects []projectRegistration
	for _, project := range a.projectRegistry {
		projects = append(projects, project)
	}
	sort.Slice(projects, func(i, j int) bool {
		return projects[i].Path < projects[j].Path
	})
	return projects
}

func (a *app) projectHidden(g projectGroup) bool {
	return g.CWD != "" && a.projectRegistry[projectPathKey(g.CWD)].Hidden
}

func (a *app) registerWorkspace(path string) (projectGroup, error) {
	if a.host == nil {
		return projectGroup{}, fmt.Errorf("SDK host is unavailable")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return projectGroup{}, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return projectGroup{}, err
	}
	if !info.IsDir() {
		return projectGroup{}, fmt.Errorf("choose a project folder")
	}
	key := projectPathKey(abs)
	previous, existed := a.projectRegistry[key]
	groups := append([]projectGroup(nil), a.projects...)
	g := a.host.ensureProject(a, abs, false)
	a.projectRegistry[key] = projectRegistration{Path: abs}
	if err := a.host.savePreferences(a); err != nil {
		if existed {
			a.projectRegistry[key] = previous
		} else {
			delete(a.projectRegistry, key)
		}
		a.projects = groups
		return projectGroup{}, err
	}
	return g, nil
}

func (a *app) startProject() {
	if a.win == nil || a.host == nil {
		return
	}
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent: a.win, Title: "Start from scratch", ButtonLabel: "Create project",
		DefaultPath: filepath.Join(filepath.Dir(a.defaultProject().CWD), "untitled"),
	})
	if err != nil {
		a.pendingToast = "Create project: " + err.Error()
		return
	}
	if path == "" {
		return
	}
	g, err := a.createWorkspace(path)
	if err != nil {
		a.pendingToast = "Create project: " + err.Error()
		return
	}
	saveWorkspace(g.CWD)
	a.newSessionFor(g)
}

func (a *app) createWorkspace(path string) (projectGroup, error) {
	if a.host == nil || strings.TrimSpace(path) == "" {
		return projectGroup{}, fmt.Errorf("choose a new project folder")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return projectGroup{}, err
	}
	// Mkdir rejects existing files and folders, including a picker overwrite confirmation.
	if err := os.Mkdir(abs, 0755); err != nil {
		return projectGroup{}, err
	}
	g, err := a.registerWorkspace(abs)
	if err != nil {
		// Remove only our still-empty folder; never recursively remove user files.
		if cleanupErr := os.Remove(abs); cleanupErr != nil {
			return projectGroup{}, fmt.Errorf("%w; remove new folder: %v", err, cleanupErr)
		}
		return projectGroup{}, err
	}
	return g, nil
}

func (a *app) removeWorkspace(g projectGroup) error {
	if a.host == nil || g.CWD == "" {
		return fmt.Errorf("SDK project is unavailable")
	}
	for _, s := range a.sessions {
		if s.Project == g.Key && (s.Status == "running" || s.Status == "awaiting" || len(a.host.queuedPrompts(s)) > 0) {
			return fmt.Errorf("stop this project's sessions and clear queued messages first")
		}
	}
	key := projectPathKey(g.CWD)
	previous, existed := a.projectRegistry[key]
	if a.projectRegistry == nil {
		a.projectRegistry = make(map[string]projectRegistration)
	}
	a.projectRegistry[key] = projectRegistration{Path: g.CWD, Hidden: true}
	if err := a.host.savePreferences(a); err != nil {
		if existed {
			a.projectRegistry[key] = previous
		} else {
			delete(a.projectRegistry, key)
		}
		return err
	}
	return nil
}

func (a *app) beginRemoveWorkspace(g projectGroup) {
	a.confirmDestructive("Remove project?", "Remove "+g.Name+" from navigation. Chats and files stay on disk. Reopen its folder to add it again.", "Remove project", func() {
		if err := a.removeWorkspace(g); err != nil {
			a.pendingToast = "Project: " + err.Error()
			return
		}
		a.pendingToast = "Project removed · chats and files retained"
	})
}

func (a *app) projectMenu(m *ui.Menu, g projectGroup) {
	if m.Item("New chat").Chosen() {
		a.newSessionFor(g)
	}
	if g.CWD != "" {
		if m.Item("Open folder").Chosen() {
			if err := mygo.Shell.OpenPath(g.CWD); err != nil {
				a.pendingToast = "Open folder: " + err.Error()
			}
		}
		if m.Item("Remove project…").Chosen() {
			a.beginRemoveWorkspace(g)
		}
	}
}
