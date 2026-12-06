package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProjectRegistryRetainsEmptyAndRemovedProjects(t *testing.T) {
	t.Setenv("NULO_HOME", t.TempDir())
	t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
	workspace, agentDir, empty := t.TempDir(), t.TempDir(), t.TempDir()
	a := newAppWithHost(hostOptions{Workspace: workspace, AgentDir: agentDir, Sync: true})
	g, err := a.registerWorkspace(empty)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.projectChats(g.Key)) != 0 {
		t.Fatal("registering an empty project created a chat")
	}
	a.closeHost()
	a = newAppWithHost(hostOptions{Workspace: workspace, AgentDir: agentDir, Sync: true})
	defer func() { a.closeHost() }()
	g = a.host.ensureProject(a, empty, false)
	if a.projectHidden(g) || len(a.projectRegistrations()) < 2 {
		t.Fatal("empty project was not restored")
	}
	count := len(a.sessions)
	writeFile(t, filepath.Join(empty, "keep.txt"), "retained")
	if err := a.removeWorkspace(g); err != nil {
		t.Fatal(err)
	}
	if !a.projectHidden(g) || len(a.sessions) != count {
		t.Fatal("removing a project must hide navigation without deleting chats")
	}
	if _, err := os.Stat(filepath.Join(empty, "keep.txt")); err != nil {
		t.Fatal(err)
	}
	a.closeHost()
	a = newAppWithHost(hostOptions{Workspace: workspace, AgentDir: agentDir, Sync: true})
	g = a.host.ensureProject(a, empty, false)
	if !a.projectHidden(g) {
		t.Fatal("removed project reappeared after restart")
	}
	if _, err := a.registerWorkspace(empty); err != nil {
		t.Fatal(err)
	}
	if a.projectHidden(g) {
		t.Fatal("reopening the folder did not restore it")
	}
}

func TestProjectRegistryRejectsInvalidFoldersAndRollsBack(t *testing.T) {
	t.Setenv("NULO_HOME", t.TempDir())
	t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
	a := newAppWithHost(hostOptions{Workspace: t.TempDir(), AgentDir: t.TempDir(), Sync: true})
	defer a.closeHost()
	file := filepath.Join(t.TempDir(), "file.txt")
	writeFile(t, file, "file")
	for _, path := range []string{file, filepath.Join(t.TempDir(), "missing")} {
		if _, err := a.registerWorkspace(path); err == nil {
			t.Fatalf("accepted invalid project %q", path)
		}
	}
	before := len(a.projects)
	blocked := desktopPreferencesPath(a.host.agentDir)
	if err := os.MkdirAll(blocked, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(blocked, "keep"), "keep")
	folder := t.TempDir()
	if _, err := a.registerWorkspace(folder); err == nil {
		t.Fatal("hidden preferences error")
	}
	if len(a.projects) != before {
		t.Fatal("failed save left a project registered")
	}
	if _, exists := a.projectRegistry[projectPathKey(folder)]; exists {
		t.Fatal("failed save left a registry record")
	}
	g := a.projectByKey(a.active().Project)
	if err := a.removeWorkspace(g); err == nil || a.projectHidden(g) {
		t.Fatal("failed removal was not rolled back")
	}
}
