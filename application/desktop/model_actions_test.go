package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInvalidModelDoesNotChangeSessionOrDefault(t *testing.T) {
	t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
	a := newAppWithHost(hostOptions{Workspace: t.TempDir(), AgentDir: t.TempDir(), Sync: true})
	defer a.closeHost()
	s := a.active()
	before, defaultBefore := s.Model, a.host.defaultMdl
	if err := a.setDefaultModel(s, "no-such-provider/no-such-model"); err == nil {
		t.Fatal("invalid model reported success")
	}
	if s.Model != before || a.host.defaultMdl != defaultBefore {
		t.Fatalf("invalid model changed state: session=%s default=%s", s.Model, a.host.defaultMdl)
	}
}

func TestDefaultModelSaveFailureIsReported(t *testing.T) {
	t.Setenv("NULO_CODING_AGENT_SESSION_DIR", t.TempDir())
	agentDir := t.TempDir()
	a := newAppWithHost(hostOptions{Workspace: t.TempDir(), AgentDir: agentDir, Sync: true})
	defer a.closeHost()
	defaultBefore := a.host.defaultMdl
	blocked := filepath.Join(agentDir, "settings.json")
	if err := os.MkdirAll(blocked, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(blocked, "keep.txt"), "keep the failure in place")
	err := a.setDefaultModel(a.active(), "faux/faux-1")
	if err == nil || !strings.Contains(err.Error(), "saving the default failed") {
		t.Fatalf("save failure was hidden: %v", err)
	}
	if a.host.defaultMdl != defaultBefore {
		t.Fatal("unsaved default was advertised as saved")
	}
}
