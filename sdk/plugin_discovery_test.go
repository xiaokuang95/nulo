package sdk

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/xiaokuang95/nulo/sdk/internal/plugin"
)

func writePluginDiscoveryFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestListPluginsDoesNotExecute(t *testing.T) {
	cwd, agentDir := t.TempDir(), t.TempDir()
	root := filepath.Join(agentDir, "plugins")
	library := filepath.Join(root, "bundle", "invalid.dll")
	writePluginDiscoveryFile(t, library, "not executable code")
	manifest, err := json.Marshal(plugin.Manifest{
		Name: "library", Version: "1", Description: "from manifest", Library: "missing.dll",
		Platforms: map[string]string{runtime.GOOS: "invalid.dll"},
	})
	if err != nil {
		t.Fatal(err)
	}
	writePluginDiscoveryFile(t, filepath.Join(filepath.Dir(library), "plugin.json"), string(manifest))
	protocol := filepath.Join(root, "protocol", "plugin.json")
	writePluginDiscoveryFile(t, protocol, `{"name":"protocol","protocol":"stdio","command":"this-command-must-never-be-started"}`)
	opt := CreateAgentSessionServicesOptions{
		CWD: cwd, AgentDir: agentDir, DisabledPluginPaths: []string{filepath.Dir(library)},
		Plugins: []Plugin{PluginFunc{PluginName: "must-not-register", Func: func(*Registry) error {
			t.Fatal("inventory created a Registry and registered a plugin")
			return nil
		}}},
	}
	for _, noPlugins := range []bool{false, true} {
		opt.NoPlugins = noPlugins
		infos, diags := ListPlugins(opt)
		if len(diags) != 0 || len(infos) != 2 {
			t.Fatalf("NoPlugins=%v: infos=%+v diagnostics=%v", noPlugins, infos, diags)
		}
		want := PluginInfo{Path: canonicalPluginPath(cwd, library), Name: "library", Version: "1", Description: "from manifest", Kind: "library", Scope: "user", Disabled: true}
		if infos[0] != want || infos[1].Path != canonicalPluginPath(cwd, protocol) || infos[1].Kind != "protocol" || infos[1].Disabled {
			t.Fatalf("inventory = %+v, first want %+v", infos, want)
		}
	}
	opt.Plugins = nil
	svcs, err := CreateAgentSessionServices(opt)
	if err != nil {
		t.Fatal(err)
	}
	defer svcs.Close()
	if len(svcs.LoadedPlugins()) != 0 || len(svcs.PluginDiagnostics()) != 0 {
		t.Fatal("NoPlugins allowed execution")
	}
}

func TestDisabledPluginPathsFilterBeforeLoading(t *testing.T) {
	cwd, agentDir := t.TempDir(), t.TempDir()
	library := filepath.Join(cwd, "bundle", "invalid.dll")
	writePluginDiscoveryFile(t, library, "not a shared library")
	cases := []struct {
		name, disabled string
		wantDisabled   bool
	}{
		{"file", library, true},
		{"directory", filepath.Dir(library), true},
		{"relative directory", "bundle", true},
		{"relative file", filepath.Join("bundle", "invalid.dll"), true},
		{"sibling prefix", filepath.Join(cwd, "bund"), false},
	}
	if runtime.GOOS == "windows" {
		cases = append(cases, struct {
			name, disabled string
			wantDisabled   bool
		}{"case insensitive", strings.ToUpper(filepath.Dir(library)), true})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			disabled := []string{tc.disabled}
			opt := CreateAgentSessionServicesOptions{CWD: cwd, AgentDir: agentDir, PluginPaths: []string{library}, DisabledPluginPaths: disabled}
			infos, diags := ListPlugins(opt)
			if len(diags) != 0 || len(infos) != 1 || infos[0].Disabled != tc.wantDisabled {
				t.Fatalf("infos=%+v diagnostics=%v", infos, diags)
			}
			svcs, err := CreateAgentSessionServices(opt)
			if err != nil {
				t.Fatal(err)
			}
			defer svcs.Close()
			disabled[0] = "changed by caller"
			if svcs.DisabledPluginPaths[0] != canonicalPluginPath(cwd, tc.disabled) {
				t.Fatalf("disabled options not copied: %v", svcs.DisabledPluginPaths)
			}
			diags = svcs.PluginDiagnostics()
			if tc.wantDisabled && len(diags) != 0 || !tc.wantDisabled && len(diags) != 1 {
				t.Fatalf("disabled=%v diagnostics=%v", tc.wantDisabled, diags)
			}
			if len(svcs.LoadedPlugins()) != 0 {
				t.Fatal("invalid library was loaded")
			}
		})
	}
}

func TestDisabledPluginPathsSymlinksAndOverlappingRoots(t *testing.T) {
	cwd, agentDir := t.TempDir(), t.TempDir()
	root := filepath.Join(cwd, "real")
	library := filepath.Join(root, "invalid.dll")
	writePluginDiscoveryFile(t, library, "invalid")
	alias := filepath.Join(cwd, "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Skipf("directory symlinks unavailable: %v", err)
	}
	fileAlias := filepath.Join(cwd, "alias.dll")
	if err := os.Symlink(library, fileAlias); err != nil {
		t.Skipf("file symlinks unavailable: %v", err)
	}
	for _, disabled := range []string{root, alias, fileAlias} {
		opt := CreateAgentSessionServicesOptions{
			CWD: cwd, AgentDir: agentDir,
			PluginPaths: []string{root, alias, library, fileAlias}, DisabledPluginPaths: []string{disabled},
		}
		infos, diags := ListPlugins(opt)
		if len(diags) != 0 || len(infos) != 1 || !infos[0].Disabled || infos[0].Path != canonicalPluginPath(cwd, library) {
			t.Fatalf("disabled=%s infos=%+v diagnostics=%v", disabled, infos, diags)
		}
		svcs, err := CreateAgentSessionServices(opt)
		if err != nil {
			t.Fatal(err)
		}
		if diags := svcs.PluginDiagnostics(); len(diags) != 0 {
			t.Fatalf("disabled symlink loaded: %v", diags)
		}
		svcs.Close()
	}
}

func TestListPluginsTrustOrderingAndDedup(t *testing.T) {
	root := t.TempDir()
	agentDir, cwd := filepath.Join(root, "a-user"), filepath.Join(root, "b-work")
	userExtension := filepath.Join(agentDir, "extensions", "invalid.dll")
	userPlugin := filepath.Join(agentDir, "plugins", "nested", "invalid.dll")
	projectExtension := filepath.Join(cwd, ".nulo", "extensions", "invalid.dll")
	projectPlugin := filepath.Join(cwd, ".nulo", "plugins", "invalid.dll")
	globalExtra := filepath.Join(root, "c-global", "invalid.dll")
	projectExtra := filepath.Join(root, "d-project", "invalid.dll")
	for _, path := range []string{userExtension, userPlugin, projectExtension, projectPlugin, globalExtra, projectExtra} {
		writePluginDiscoveryFile(t, path, "invalid")
	}
	for path, extra := range map[string]string{
		filepath.Join(agentDir, "settings.json"):     globalExtra,
		filepath.Join(cwd, ".nulo", "settings.json"): projectExtra,
	} {
		data, err := json.Marshal(map[string]any{"extensions": []string{extra}})
		if err != nil {
			t.Fatal(err)
		}
		writePluginDiscoveryFile(t, path, string(data))
	}
	opt := CreateAgentSessionServicesOptions{
		CWD: cwd, AgentDir: agentDir,
		PluginPaths: []string{userPlugin, filepath.Join(agentDir, "plugins"), filepath.Dir(userPlugin)},
	}
	for _, trusted := range []bool{false, true} {
		opt.ProjectTrusted = trusted
		infos, diags := ListPlugins(opt)
		wantPaths := []string{userExtension, userPlugin, globalExtra}
		wantScopes := []string{"user", "user", "external"}
		if trusted {
			wantPaths = []string{userExtension, userPlugin, projectExtension, projectPlugin, projectExtra}
			wantScopes = []string{"user", "user", "project", "project", "external"}
		}
		if len(diags) != 0 || len(infos) != len(wantPaths) {
			t.Fatalf("trusted=%v infos=%+v diagnostics=%v", trusted, infos, diags)
		}
		for i, info := range infos {
			if info.Path != canonicalPluginPath(cwd, wantPaths[i]) || info.Scope != wantScopes[i] {
				t.Fatalf("trusted=%v entry %d=%+v want %s (%s)", trusted, i, info, wantPaths[i], wantScopes[i])
			}
		}
	}
	// Explicit host paths remain usable independently of automatic project trust.
	opt.ProjectTrusted = false
	opt.PluginPaths = []string{projectPlugin}
	infos, diags := ListPlugins(opt)
	if len(diags) != 0 || len(infos) != 4 || infos[2].Scope != "project" {
		t.Fatalf("explicit project source: %+v diagnostics=%v", infos, diags)
	}
}

func TestPluginDiscoveryDiagnosticsOrder(t *testing.T) {
	cwd, agentDir := t.TempDir(), t.TempDir()
	library, missing := filepath.Join(cwd, "a-invalid.dll"), filepath.Join(cwd, "z-missing")
	writePluginDiscoveryFile(t, library, "invalid")
	opt := CreateAgentSessionServicesOptions{CWD: cwd, AgentDir: agentDir, PluginPaths: []string{missing, library, library}}
	infos, diags := ListPlugins(opt)
	if len(infos) != 1 || len(diags) != 1 || diags[0].Path != missing {
		t.Fatalf("inventory=%+v diagnostics=%v", infos, diags)
	}
	svcs, err := CreateAgentSessionServices(opt)
	if err != nil {
		t.Fatal(err)
	}
	defer svcs.Close()
	diags = svcs.PluginDiagnostics()
	if len(diags) != 2 || diags[0].Path != library || diags[1].Path != missing {
		t.Fatalf("load/discovery diagnostics out of order: %v", diags)
	}
}

func TestDisabledPluginPathsPropagateToChild(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
	cwd := t.TempDir()
	library := filepath.Join(cwd, "invalid.dll")
	writePluginDiscoveryFile(t, library, "invalid")
	svcs, err := CreateAgentSessionServices(CreateAgentSessionServicesOptions{
		CWD: cwd, AgentDir: t.TempDir(), InMemory: true, NoContextFiles: true,
		NoPlugins: true, PluginPaths: []string{library}, DisabledPluginPaths: []string{"invalid.dll"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer svcs.Close()
	rt, err := NewRuntime(RuntimeOptions{Services: svcs})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.New(SessionStartOptions{Model: DefaultFauxModel(), InMemory: true}); err != nil {
		t.Fatal(err)
	}
	created := pluginHostCallForTest(t, svcs, "session.create", map[string]any{"cwd": t.TempDir(), "plugins": true, "noTools": true}).(map[string]any)
	child, err := svcs.pluginChild(context.Background(), created["id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	childServices := child.runtime.Services
	if childServices.NoPlugins || !reflect.DeepEqual(childServices.DisabledPluginPaths, svcs.DisabledPluginPaths) {
		t.Fatalf("child options: NoPlugins=%v disabled=%v", childServices.NoPlugins, childServices.DisabledPluginPaths)
	}
	if diags := childServices.PluginDiagnostics(); len(diags) != 0 {
		t.Fatalf("child loaded disabled library: %v", diags)
	}
	svcs.DisabledPluginPaths[0] = "changed"
	if childServices.DisabledPluginPaths[0] != canonicalPluginPath(cwd, library) {
		t.Fatal("child shares parent's option backing slice")
	}
}

func TestLoadedPluginsUsesRegistration(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cwd, agentDir := t.TempDir(), t.TempDir()
	path := filepath.Join(agentDir, "plugins", "fixture", "plugin.json")
	manifest, err := json.Marshal(plugin.Manifest{
		Name: "manifest-name", Version: "manifest-version", Description: "manifest-description",
		Protocol: "stdio", Command: exe, Args: []string{"-test.run=^TestPluginInventoryProtocolProcess$"},
		Env: map[string]string{"NULO_TEST_PLUGIN_INVENTORY_PROCESS": "1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	writePluginDiscoveryFile(t, path, string(manifest))
	svcs, err := CreateAgentSessionServices(CreateAgentSessionServicesOptions{CWD: cwd, AgentDir: agentDir, NoBuiltinPlugins: true})
	if err != nil {
		t.Fatal(err)
	}
	defer svcs.Close()
	want := PluginInfo{Path: canonicalPluginPath(cwd, path), Name: "registered-name", Version: "registered-version", Description: "registered-description", Kind: "protocol", Scope: "user"}
	infos := svcs.LoadedPlugins()
	if len(infos) != 1 || infos[0] != want {
		t.Fatalf("loaded=%+v want=%+v diagnostics=%v", infos, want, svcs.PluginDiagnostics())
	}
	infos[0].Name = "changed"
	if svcs.LoadedPlugins()[0] != want {
		t.Fatal("caller mutated loaded metadata")
	}
	if err := svcs.Close(); err != nil || len(svcs.LoadedPlugins()) != 0 {
		t.Fatalf("closed services still expose loaded plugins: %v", err)
	}
}

func TestPluginInventoryProtocolProcess(t *testing.T) {
	if os.Getenv("NULO_TEST_PLUGIN_INVENTORY_PROCESS") != "1" {
		return
	}
	decoder, encoder := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	for {
		var msg plugin.ProtocolMessage
		if err := decoder.Decode(&msg); err != nil {
			return
		}
		switch msg.Type {
		case "init":
			if err := encoder.Encode(plugin.ProtocolMessage{Type: "registration", Registration: &plugin.Registration{
				APIVersion: plugin.APIVersion, Name: "registered-name", Version: "registered-version", Description: "registered-description",
			}}); err != nil {
				t.Fatal(err)
			}
		case "shutdown":
			return
		}
	}
}
