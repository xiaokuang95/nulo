package main

import (
	"bytes"
	"os"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestMCPFormPreservesExactArguments(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
	a := newAppWithHost(hostOptions{Workspace: t.TempDir(), AgentDir: t.TempDir(), Trusted: true, Sync: true})
	defer a.closeHost()
	s := a.active()
	path := a.mcpPath(s, "global")
	args := []string{`C:\Program Files\MCP\server.js`, "", `say "hello"`, "--name=two words", `\d+`, "日本語 文件"}
	if err := writeJSONObject(path, map[string]any{"mcpServers": map[string]any{"demo": map[string]any{
		"command": "false", "args": args, "enabled": false,
	}}}); err != nil {
		t.Fatal(err)
	}
	a.openMCPForm(s, "demo")
	a.mcpFormDescription = "Only the description changed"
	a.finishMCPForm()
	if a.mcpFormError != "" {
		t.Fatal(a.mcpFormError)
	}
	_, servers, _, _, err := mcpServersFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	entry := servers["demo"].(map[string]any)
	if got := jsonStringList(entry["args"]); !reflect.DeepEqual(got, args) {
		t.Fatalf("editing description changed exact argv: got %#v, want %#v", got, args)
	}
	previous, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{`["unterminated`, `[1]`, `["ok", null]`} {
		a.openMCPForm(s, "demo")
		a.mcpFormArgs = invalid
		a.finishMCPForm()
		if !a.mcpFormOpen || !strings.HasPrefix(a.mcpFormError, "Arguments:") {
			t.Fatalf("invalid arguments accepted: %q, %s", invalid, a.mcpFormError)
		}
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, previous) {
			t.Fatalf("invalid arguments changed config: %q, %v", got, err)
		}
	}
}

func TestMCPDeleteFailurePreservesAllScopes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
	a := newAppWithHost(hostOptions{Workspace: t.TempDir(), AgentDir: t.TempDir(), Trusted: true, Sync: true})
	defer a.closeHost()
	s := a.active()
	globalPath := a.mcpPath(s, "global")
	projectPath := a.mcpPath(s, "project")
	global := []byte(`{"mcpServers":{"demo":{"command":"false","enabled":false},"keep":{"command":"false","enabled":false}}}`)
	writeFile(t, globalPath, string(global))
	writeFile(t, projectPath, "{invalid project configuration")
	if err := a.deleteMCPServer(s, "demo"); err == nil {
		t.Fatal("deletion accepted invalid project configuration")
	}
	got, err := os.ReadFile(globalPath)
	if err != nil || !bytes.Equal(got, global) {
		t.Fatalf("failed deletion changed global config: %q, %v", got, err)
	}
	project := `{"mcpServers":{"demo":{"enabled":false},"keep":{"enabled":false}}}`
	writeFile(t, projectPath, project)
	if runtime.GOOS == "windows" {
		file, err := os.Open(projectPath)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		if err := a.deleteMCPServer(s, "demo"); err == nil {
			t.Fatal("deletion succeeded with a locked project configuration")
		}
		for path, want := range map[string]string{globalPath: string(global), projectPath: project} {
			if got, err := os.ReadFile(path); err != nil || string(got) != want {
				t.Fatalf("failed deletion changed %s: %q, %v", path, got, err)
			}
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.deleteMCPServer(s, "demo"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{globalPath, projectPath} {
		_, servers, _, _, err := mcpServersFromFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, exists := servers["demo"]; exists {
			t.Fatalf("deleted server remains in %s", path)
		}
		if _, exists := servers["keep"]; !exists {
			t.Fatalf("unrelated server disappeared from %s", path)
		}
	}
}

func TestMCPFormAddEditDelete(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
	agentDir := t.TempDir()
	a := newAppWithHost(hostOptions{Workspace: t.TempDir(), AgentDir: agentDir, Trusted: true, Sync: true})
	defer a.closeHost()
	s := a.active()
	if s == nil {
		t.Fatal("no active session")
	}
	a.openMCPForm(s, "")
	a.mcpFormTarget = "global"
	a.mcpFormName = "demo"
	a.mcpFormDescription = "Demo server"
	a.mcpFormCommand = "false"
	a.mcpFormArgs = "--one two"
	a.mcpFormEnv = "A=1\nB = two"
	a.mcpFormAdvanced = `{"exposure":"on-demand","timeout":30}`
	a.mcpFormEnabled = false
	a.finishMCPForm()
	if a.mcpFormError != "" {
		t.Fatalf("add form error = %s", a.mcpFormError)
	}
	root, servers, _, _, err := mcpServersFromFile(a.mcpPath(s, "global"))
	if err != nil {
		t.Fatal(err)
	}
	_ = root
	entry, _ := servers["demo"].(map[string]any)
	if entry == nil || entry["command"] != "false" || entry["description"] != "Demo server" {
		t.Fatalf("entry = %#v", entry)
	}
	args, _ := entry["args"].([]any)
	if len(args) != 2 || args[0] != "--one" || args[1] != "two" {
		t.Fatalf("args = %#v", entry["args"])
	}
	env, _ := entry["env"].(map[string]any)
	if env["A"] != "1" || env["B"] != "two" {
		t.Fatalf("env = %#v", env)
	}
	if entry["exposure"] != "on-demand" || entry["timeout"] != float64(30) {
		t.Fatalf("advanced entry = %#v", entry)
	}
	a.openMCPForm(s, "demo")
	if !strings.Contains(a.mcpFormAdvanced, "on-demand") {
		t.Fatalf("advanced not loaded: %q", a.mcpFormAdvanced)
	}
	a.mcpFormDescription = "Updated"
	a.mcpFormAdvanced = `{"timeout":45}`
	a.mcpFormEnabled = false
	a.finishMCPForm()
	if a.mcpFormError != "" {
		t.Fatalf("edit form error = %s", a.mcpFormError)
	}
	_, servers, _, _, err = mcpServersFromFile(a.mcpPath(s, "global"))
	if err != nil {
		t.Fatal(err)
	}
	entry, _ = servers["demo"].(map[string]any)
	if entry["description"] != "Updated" || entry["enabled"] != false {
		t.Fatalf("edited entry = %#v", entry)
	}
	if entry["timeout"] != float64(45) {
		t.Fatalf("edited advanced entry = %#v", entry)
	}
	if _, ok := entry["exposure"]; ok {
		t.Fatalf("removed advanced key still present: %#v", entry)
	}
	if err := a.deleteMCPServer(s, "demo"); err != nil {
		t.Fatal(err)
	}
	_, servers, _, _, err = mcpServersFromFile(a.mcpPath(s, "global"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := servers["demo"]; ok {
		t.Fatalf("demo still present: %#v", servers)
	}
	if _, err := os.Stat(a.mcpPath(s, "global")); err != nil {
		t.Fatal(err)
	}
}
