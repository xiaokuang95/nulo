package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/xiaokuang95/nulo/sdk"
)

func localSettingsTestApp(t *testing.T) *app {
	t.Helper()
	t.Setenv("NULO_HOME", t.TempDir())
	t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
	a := newAppWithHost(hostOptions{Workspace: t.TempDir(), AgentDir: t.TempDir(), Sync: true})
	t.Cleanup(a.closeHost)
	return a
}

func TestAgentSettingsPersistToolsReloadAndRollback(t *testing.T) {
	a := localSettingsTestApp(t)
	s := a.active()
	for _, tools := range [][]string{{"read"}, {}, nil} {
		if err := a.updateAgentSetting(s, func(manager *sdk.SettingsManager) error { return manager.SetDefaultTools(tools) }); err != nil {
			t.Fatal(err)
		}
		manager := sdk.NewSettingsManagerWithProjectTrust(s.CWD, a.host.agentDir, false)
		if got := manager.GetDefaultTools(); !reflect.DeepEqual(got, tools) {
			t.Fatalf("tools not persisted: got %#v, want %#v", got, tools)
		}
	}
	path := filepath.Join(a.host.agentDir, "settings.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("failed after writing settings")
	if err := a.updateAgentSetting(s, func(manager *sdk.SettingsManager) error {
		if err := manager.SetDefaultTools([]string{}); err != nil {
			return err
		}
		return failure
	}); !errors.Is(err, failure) {
		t.Fatalf("lost update failure: %v", err)
	}
	if after, err := os.ReadFile(path); err != nil || string(after) != string(before) {
		t.Fatalf("failed update did not restore file: %q / %v", after, err)
	}
	s.Status = "running"
	called := false
	if err := a.updateAgentSetting(s, func(manager *sdk.SettingsManager) error { called = true; return nil }); err == nil || called {
		t.Fatalf("running session allowed update: called=%v err=%v", called, err)
	}
	s.Status = "idle"
	engine := a.host.engine(s)
	a.host.mu.Lock()
	engine.sending = true
	a.host.mu.Unlock()
	if err := a.validateLocalSettingsReload(); err == nil {
		t.Fatal("sending worker allowed settings reload")
	}
	a.host.mu.Lock()
	engine.sending = false
	a.host.mu.Unlock()
}

func TestAgentSettingsEditorRejectsInvalidJSONAndSavesObject(t *testing.T) {
	a := localSettingsTestApp(t)
	s := a.active()
	path := filepath.Join(a.host.agentDir, "settings.json")
	original := "{\"defaultTools\":[\"read\"]}\n"
	writeFile(t, path, original)
	for _, invalid := range []string{"null", "[]", `{"defaultTools":"not-a-list"}`, `{"compaction":{"reserveTokens":-1}}`} {
		a.openAgentSettingsEditor(s, path)
		if !a.configOpen {
			t.Fatalf("editor refused idle session: %s", a.pendingToast)
		}
		a.configText = invalid
		a.saveConfigEditor()
		if !a.configOpen {
			t.Fatalf("invalid settings closed editor: %s", invalid)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != original {
			t.Fatalf("invalid settings changed original: %q / %v; %s", data, err, a.pendingToast)
		}
	}
	a.configText = `{"defaultTools":[],"defaultThinkingLevel":"low"}`
	a.saveConfigEditor()
	if a.configOpen || a.host.thinking != "low" {
		t.Fatalf("valid settings not applied: %s / %s", a.host.thinking, a.pendingToast)
	}
	manager := sdk.NewSettingsManagerWithProjectTrust(s.CWD, a.host.agentDir, false)
	if tools := manager.GetDefaultTools(); tools == nil || len(tools) != 0 {
		t.Fatalf("explicit empty tools were lost: %#v", tools)
	}
	a.configOpen = false
	a.openAgentSettingsEditor(s, filepath.Join(s.CWD, ".nulo", "settings.json"))
	if a.configOpen {
		t.Fatal("opened untrusted project settings")
	}
}

func TestInstructionEditorCreatesMarkdownWithoutJSONPlaceholder(t *testing.T) {
	a := localSettingsTestApp(t)
	path := filepath.Join(a.host.agentDir, "AGENTS.md")
	a.openInstructionEditor("User instructions", path)
	if !a.configOpen || a.configText != "" {
		t.Fatalf("new instructions have JSON placeholder: %q", a.configText)
	}
	a.configText = "Use the repository's existing conventions.\n"
	a.saveConfigEditor()
	if a.configOpen {
		t.Fatalf("instruction save failed: %s", a.pendingToast)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != a.configText {
		t.Fatalf("Markdown not saved: %q / %v", data, err)
	}
}

func TestSessionExportValidatesSnapshotAndDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	s := &session{ID: "export", Real: true, Path: filepath.Join(dir, "source.jsonl")}
	valid := "{\"type\":\"session\",\"version\":3,\"id\":\"export\"}\n" +
		"{\"type\":\"message\",\"text\":\"" + strings.Repeat("x", 100000) + "\"}\n"
	writeFile(t, s.Path, valid)
	destination := filepath.Join(dir, "export.jsonl")
	if err := exportSession(s, destination); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(destination); err != nil || string(data) != valid {
		t.Fatalf("export changed snapshot: size=%d / %v", len(data), err)
	}
	if err := exportSession(s, destination); err == nil {
		t.Fatal("overwrote an existing export")
	}
	if err := exportSession(s, s.Path); err == nil {
		t.Fatal("overwrote source session")
	}
	badPath := filepath.Join(dir, "invalid.jsonl")
	for _, invalid := range []string{"", " ", "{}\n", "{\"type\":\"session\"}\n{partial", "{\"type\":\"session\"}\nnull\n"} {
		writeFile(t, s.Path, invalid)
		if err := exportSession(s, badPath); err == nil {
			t.Fatalf("invalid session exported: %q", invalid)
		}
		if _, err := os.Stat(badPath); !os.IsNotExist(err) {
			t.Fatalf("failed export published destination: %v", err)
		}
	}
	if leftovers, err := filepath.Glob(filepath.Join(dir, ".nulo-session-export-*")); err != nil || len(leftovers) != 0 {
		t.Fatalf("failed export left temporary files: %v / %v", leftovers, err)
	}
}

func TestSessionExportRejectsActiveWriter(t *testing.T) {
	a := localSettingsTestApp(t)
	s := a.active()
	writeFile(t, s.Path, "{\"type\":\"session\"}\n")
	s.Welcome = false
	engine := a.host.engine(s)
	a.host.mu.Lock()
	engine.sending = true
	a.host.mu.Unlock()
	if err := a.validateSessionExport(s); err == nil {
		t.Fatal("export raced active writer")
	}
	a.host.mu.Lock()
	engine.sending = false
	a.host.mu.Unlock()
	if err := a.validateSessionExport(s); err != nil {
		t.Fatal(err)
	}
}

func TestHooksSettingsShowsRegisteredSDKCallbacks(t *testing.T) {
	a := localSettingsTestApp(t)
	s := a.active()
	engine := a.host.engine(s)
	if engine == nil || engine.sess == nil {
		t.Fatal("local session has no SDK engine")
	}
	beforeSend := func(_ context.Context, _ *sdk.Session, _ *sdk.PromptInput) error { return nil }
	engine.sess.Plugins().AddHooks(sdk.Hooks{BeforeSend: beforeSend})
	engine.sess.Plugins().AddHooks(sdk.Hooks{BeforeSend: beforeSend, MessageEnd: func(context.Context, *sdk.Session, sdk.Message) error { return nil }})

	a.openPage("settings")
	a.settingsTab = 10
	tester := ui.NewTester(a.view, 1200, 800)
	tester.Frame()
	for _, text := range []string{"REGISTERED HOOKS", "before send", "SDK registry · 2 registrations", "message end", "SDK registry · 1 registration"} {
		if !tester.HasText(text) {
			t.Fatalf("Hooks settings missing %q: %q", text, tester.Texts())
		}
	}
}

func TestLocalSettingsDestinationsAreReachable(t *testing.T) {
	a := localSettingsTestApp(t)
	a.openPage("settings")
	tt := ui.NewTester(a.view, 1200, 1000)
	for _, label := range []string{"Configuration", "Personalization", "Git", "Worktrees", "Hooks", "Notifications", "Archived chats", "Device storage", "Browser", "General"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("settings %s: %v", label, err)
		}
		if !tt.HasText(label) {
			t.Fatalf("settings destination missing: %s / %q", label, tt.Texts())
		}
	}
	for _, label := range []string{"Providers & models", "Usage", "About"} {
		if err := tt.Click("Configuration"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click(label); err != nil || !tt.HasText(label) {
			t.Fatalf("Configuration destination %s: %v / %q", label, err, tt.Texts())
		}
	}
}
