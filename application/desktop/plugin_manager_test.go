package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func nativePluginTestApp(t *testing.T, workspace, agentDir string) *app {
	t.Helper()
	t.Setenv("NULO_HOME", t.TempDir())
	t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
	a := newAppWithHost(hostOptions{Workspace: workspace, AgentDir: agentDir, Sync: true})
	t.Cleanup(func() { a.closeHost() })
	return a
}

func TestNativePluginImportEnableDisableUninstallAndRestart(t *testing.T) {
	workspace, agentDir := t.TempDir(), t.TempDir()
	a := nativePluginTestApp(t, workspace, agentDir)
	source := filepath.Join(t.TempDir(), "protocol-fixture")
	marker := filepath.Join(t.TempDir(), "started")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name := "helper"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	in, err := os.Open(executable)
	if err != nil {
		t.Fatal(err)
	}
	out, err := os.OpenFile(filepath.Join(source, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700)
	if err != nil {
		in.Close()
		t.Fatal(err)
	}
	_, copyErr := io.Copy(out, in)
	in.Close()
	if err := out.Close(); err != nil || copyErr != nil {
		t.Fatalf("copy fixture: %v / %v", copyErr, err)
	}
	manifest, err := json.Marshal(map[string]any{
		"name": "manifest-name", "protocol": "stdio", "command": "./" + name,
		"args": []string{"-test.run=^TestDesktopManagedPluginProcess$"},
		"env":  map[string]string{"NULO_DESKTOP_PLUGIN_PROCESS": "1", "NULO_DESKTOP_PLUGIN_MARKER": marker},
	})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(source, "plugin.json"), string(manifest))
	if err := a.importNativePlugin(a.active(), source, "user"); err != nil {
		t.Fatal(err)
	}
	managed, _ := a.host.nativePluginSnapshot()
	if len(managed) != 1 || managed[0].Enabled || managed[0].PendingRemoval {
		t.Fatalf("import must start disabled: %+v", managed)
	}
	bundle := managed[0].Path
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("import executed plugin: %v", err)
	}
	a.closeHost()
	a = newAppWithHost(hostOptions{Workspace: workspace, AgentDir: agentDir, Sync: true})
	defer func() { a.closeHost() }()
	a.refreshNativePlugins(a.active())
	if items := a.active().NativePlugins; len(items) != 1 || !items[0].Disabled || !items[0].Managed {
		t.Fatalf("disabled import did not survive restart: %+v", items)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("disabled plugin ran at restart: %v", err)
	}
	if err := a.setNativePluginEnabled(a.active(), bundle, true); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(marker); err != nil || string(data) != "started" {
		t.Fatalf("protocol init was not called: %q / %v", data, err)
	}
	if items := a.active().NativePlugins; len(items) != 1 || !items[0].Loaded || items[0].Disabled || items[0].Name != "registered-fixture" {
		t.Fatalf("loaded registration not shown: %+v", items)
	}
	if err := a.setNativePluginEnabled(a.active(), bundle, false); err != nil {
		t.Fatal(err)
	}
	if items := a.active().NativePlugins; len(items) != 1 || items[0].Loaded || !items[0].Disabled {
		t.Fatalf("disabled plugin remained loaded: %+v", items)
	}
	pending, err := a.uninstallNativePlugin(a.active(), bundle)
	if err != nil || pending {
		t.Fatalf("uninstall: pending=%v / %v", pending, err)
	}
	if _, err := os.Stat(bundle); !os.IsNotExist(err) {
		t.Fatalf("imported copy still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(source, "plugin.json")); err != nil {
		t.Fatalf("uninstall changed original: %v", err)
	}
	a.closeHost()
	a = newAppWithHost(hostOptions{Workspace: workspace, AgentDir: agentDir, Sync: true})
	if managed, _ := a.host.nativePluginSnapshot(); len(managed) != 0 {
		t.Fatalf("uninstalled record survived restart: %+v", managed)
	}
}

func TestDesktopManagedPluginProcess(t *testing.T) {
	if os.Getenv("NULO_DESKTOP_PLUGIN_PROCESS") != "1" {
		return
	}
	decoder, encoder := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	for {
		var request struct {
			Type string `json:"type"`
		}
		if err := decoder.Decode(&request); err != nil {
			return
		}
		switch request.Type {
		case "init":
			if err := os.WriteFile(os.Getenv("NULO_DESKTOP_PLUGIN_MARKER"), []byte("started"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := encoder.Encode(map[string]any{"type": "registration", "registration": map[string]any{"apiVersion": 1, "name": "registered-fixture", "version": "1"}}); err != nil {
				t.Fatal(err)
			}
		case "shutdown":
			return
		}
	}
}

func TestNativePluginFailuresKeepPreferencesAndOriginals(t *testing.T) {
	a := nativePluginTestApp(t, t.TempDir(), t.TempDir())
	source := filepath.Join(t.TempDir(), "broken.dll")
	writeFile(t, source, "invalid library")
	if err := a.importNativePlugin(a.active(), source, "project"); err == nil {
		t.Fatal("untrusted project import accepted")
	}
	if err := a.importNativePlugin(a.active(), source, "user"); err != nil {
		t.Fatal(err)
	}
	managed, _ := a.host.nativePluginSnapshot()
	bundle := managed[0].Path
	if err := a.setNativePluginEnabled(a.active(), bundle, true); err == nil {
		t.Fatal("invalid library reported enabled")
	}
	if current, _ := a.host.nativePluginSnapshot(); current[0].Enabled {
		t.Fatal("failed load did not restore disabled state")
	}
	prefs, err := loadDesktopPreferences(a.host.agentDir)
	if err != nil || len(prefs.ManagedPlugins) != 1 || prefs.ManagedPlugins[0].Enabled {
		t.Fatalf("failed enable persisted incorrect state: %+v / %v", prefs.ManagedPlugins, err)
	}
	a.active().Status = "running"
	if err := a.setNativePluginEnabled(a.active(), bundle, true); err == nil {
		t.Fatal("changed plugin configuration during a running turn")
	}
	a.active().Status = "ready"
	if _, err := a.uninstallNativePlugin(a.active(), source); err == nil {
		t.Fatal("uninstalled an unmanaged source")
	}
	if _, err := os.Stat(source); err != nil {
		t.Fatal(err)
	}
	blocked := desktopPreferencesPath(a.host.agentDir)
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(blocked, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(blocked, "keep"), "keep")
	other := filepath.Join(t.TempDir(), "other.dll")
	writeFile(t, other, "invalid library")
	if err := a.importNativePlugin(a.active(), other, "user"); err == nil {
		t.Fatal("preferences failure was hidden")
	}
	if current, _ := a.host.nativePluginSnapshot(); len(current) != 1 {
		t.Fatalf("failed import changed records: %+v", current)
	}
	if _, err := os.Stat(filepath.Join(nativeManagedRoot(a.host.agentDir, "", "user"), "other")); !os.IsNotExist(err) {
		t.Fatalf("failed import left an unrecorded copy: %v", err)
	}
}

func TestNativePluginPendingCleanupDoesNotExecuteOrEscape(t *testing.T) {
	a := nativePluginTestApp(t, t.TempDir(), t.TempDir())
	source := filepath.Join(t.TempDir(), "pending.dll")
	writeFile(t, source, "not executable")
	if err := a.importNativePlugin(a.active(), source, "user"); err != nil {
		t.Fatal(err)
	}
	managed, disabled := a.host.nativePluginSnapshot()
	bundle := managed[0].Path
	managed[0].PendingRemoval = true
	managed[0].Enabled = true
	outside := filepath.Join(t.TempDir(), "preserve")
	writeFile(t, filepath.Join(outside, "keep"), "keep")
	managed = append(managed, managedNativePlugin{Path: outside, Scope: "user", PendingRemoval: true})
	a.host.setNativePluginState(managed, disabled)
	if options := a.host.nativePluginOptions(a.active().CWD); len(options.PluginPaths) != 0 {
		t.Fatalf("pending plugin would load: %+v", options.PluginPaths)
	}
	if err := a.host.cleanupPendingPlugins(a); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Fatalf("invalid removal record was not reported: %v", err)
	}
	if _, err := os.Stat(bundle); !os.IsNotExist(err) {
		t.Fatalf("pending removal not completed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "keep")); err != nil {
		t.Fatalf("cleanup escaped managed root: %v", err)
	}
	if remaining, _ := a.host.nativePluginSnapshot(); len(remaining) != 1 || remaining[0].Path != outside {
		t.Fatalf("failed removal record not retained: %+v", remaining)
	}
}
