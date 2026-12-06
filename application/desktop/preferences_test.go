package main

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestDesktopPreferencesRoundTrip(t *testing.T) {
	dir := t.TempDir()
	prefs := desktopPreferences{
		DefaultApproval:  "manual",
		ShowTimestamps:   false,
		CollapseThinking: false,
		CompactDensity:   true,
		Notifications:    false,
		TrustedProjects:  []string{"/a", "/b"},
		DisabledSkills:   []string{"vision"},
	}
	if err := saveDesktopPreferences(dir, prefs); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(desktopPreferencesPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 600", info.Mode().Perm())
	}
	got, err := loadDesktopPreferences(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, prefs) {
		t.Fatalf("loaded = %+v, want %+v", got, prefs)
	}
}

func TestHostLoadsDesktopDefaults(t *testing.T) {
	workspace := t.TempDir()
	agentDir := t.TempDir()
	t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
	writeFile(t, filepath.Join(agentDir, "desktop-settings.json"), `{
		"defaultApproval":"manual","showTimestamps":false,"collapseThinking":false,
		"compactDensity":true,"notifications":false,"disabledSkills":["one"]
	}`)
	a := newAppWithHost(hostOptions{Workspace: workspace, AgentDir: agentDir, Trusted: true, Sync: true})
	defer a.closeHost()
	s := a.active()
	if s == nil {
		t.Fatal("no active session")
	}
	if s.Approval != "manual" {
		t.Fatalf("approval = %q, want manual", s.Approval)
	}
	if a.showTimestamps || a.collapseThinking || !a.compactDensity || a.notifyDone {
		t.Fatalf("appearance defaults = timestamps:%v collapse:%v compact:%v notify:%v", a.showTimestamps, a.collapseThinking, a.compactDensity, a.notifyDone)
	}
	if a.host.disabledSkills["one"] != true {
		t.Fatalf("disabled skills = %v", a.host.disabledSkills)
	}
}

func TestDesktopPreferenceChangesRollbackAndRetry(t *testing.T) {
	cases := []struct {
		name   string
		value  func(*app) bool
		change func(*app)
	}{
		{"theme", func(a *app) bool { return a.paper }, func(a *app) { a.setTheme(!a.paper) }},
		{"timestamps", func(a *app) bool { return a.showTimestamps }, (*app).toggleShowTimestamps},
		{"thinking", func(a *app) bool { return a.collapseThinking }, (*app).toggleCollapseThinking},
		{"density", func(a *app) bool { return a.compactDensity }, (*app).toggleCompactDensity},
		{"notifications", func(a *app) bool { return a.notifyDone }, (*app).toggleNotifications},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			a := newFixtureApp()
			a.host = &desktopHost{agentDir: dir}
			if err := a.host.savePreferences(a); err != nil {
				t.Fatal(err)
			}
			path := desktopPreferencesPath(dir)
			original, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			blocked := filepath.Join(dir, "not-a-directory")
			writeFile(t, blocked, "block settings writes")
			a.host.agentDir = blocked
			previous := tc.value(a)
			tc.change(a)
			if tc.value(a) != previous || !strings.HasPrefix(a.pendingToast, "Desktop settings: ") {
				t.Fatalf("failed save changed value: previous=%v current=%v error=%q", previous, tc.value(a), a.pendingToast)
			}
			if saved, err := os.ReadFile(path); err != nil || string(saved) != string(original) {
				t.Fatalf("failed save changed original settings: %q / %v", saved, err)
			}
			a.host.agentDir = dir
			a.pendingToast = ""
			tc.change(a)
			if tc.value(a) == previous || a.pendingToast != "" {
				t.Fatalf("retry failed: current=%v error=%q", tc.value(a), a.pendingToast)
			}
			reopened := newFixtureApp()
			if err := a.host.loadPreferences(reopened); err != nil {
				t.Fatal(err)
			}
			if tc.value(reopened) != tc.value(a) {
				t.Fatal("retried preference was not restored from disk")
			}
		})
	}
}

func TestProjectTrustPersistsAndReloadsServices(t *testing.T) {
	workspace := gitTestRepo(t)
	agentDir := t.TempDir()
	t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
	a := newAppWithHost(hostOptions{Workspace: workspace, AgentDir: agentDir, Trusted: false, Sync: true})
	defer a.closeHost()
	s := a.active()
	if s == nil {
		t.Fatal("no active session")
	}
	if a.host.projectTrusted(workspace) {
		t.Fatal("project trusted by default")
	}
	if s.TrustRoot != workspace {
		t.Fatalf("trust root = %q, want %q", s.TrustRoot, workspace)
	}
	welcome, path := s.Welcome, s.Path
	s.Welcome, s.Path = false, ""
	a.setProjectTrusted(s, true)
	if a.host.projectTrusted(workspace) {
		t.Fatal("trust changed with unsaved session history")
	}
	s.Welcome, s.Path = welcome, path
	id := s.ID
	a.setProjectTrusted(s, true)
	if !a.host.projectTrusted(workspace) || !a.host.sessionTrusted(s) {
		t.Fatal("project was not trusted")
	}
	if s.ID != id {
		t.Fatalf("session id changed from %q to %q", id, s.ID)
	}
	if a.host.engine(s) == nil {
		t.Fatal("active session lost its engine after trust change")
	}
	svcs, err := a.host.servicesFor(workspace)
	if err != nil {
		t.Fatal(err)
	}
	if !svcs.ProjectTrusted {
		t.Fatal("project services were not rebuilt with trust")
	}
	prefs, err := loadDesktopPreferences(agentDir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(prefs.TrustedProjects, []string{workspace}) {
		t.Fatalf("trusted projects = %v", prefs.TrustedProjects)
	}
	a.setProjectTrusted(s, false)
	if a.host.projectTrusted(workspace) {
		t.Fatal("project trust was not revoked")
	}
}
