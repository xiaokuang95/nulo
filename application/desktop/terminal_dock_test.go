package main

import "testing"

func TestCloseTerminalClearsCachedStartupErrorWithoutTerminal(t *testing.T) {
	a := &app{
		terminals:    make(map[string]*desktopTerminal),
		terminalErrs: map[string]string{"s1": "shell failed", "s2": "another session failed"},
	}

	a.closeTerminal("s1")

	if _, exists := a.terminalErrs["s1"]; exists {
		t.Fatal("cached startup error survived terminal restart cleanup")
	}
	if got := a.terminalErrs["s2"]; got != "another session failed" {
		t.Fatalf("cleanup changed another session's startup error: %q", got)
	}
}
