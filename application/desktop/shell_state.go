package main

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"strings"
	"time"

	"github.com/xiaokuang95/nulo/sdk"
)

type savedTranscriptCache struct {
	Modified time.Time
	Size     int64
	Text     string
}

// Search persisted text without starting a runtime or loading project plugins.
func (a *app) savedTranscriptText(s *session) string {
	if s == nil || !s.Real || s.Path == "" || len(s.Messages) > 0 {
		return ""
	}
	info, err := os.Stat(s.Path)
	if err != nil {
		return ""
	}
	if cached, ok := a.sessionSearchCache[s.Path]; ok && cached.Size == info.Size() && cached.Modified.Equal(info.ModTime()) {
		return cached.Text
	}
	file, err := os.Open(s.Path)
	if err != nil {
		return ""
	}
	defer file.Close()
	type searchEntry struct{ parent, text string }
	entries := make(map[string]searchEntry)
	leaf := ""
	reader := bufio.NewReader(file)
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 {
			var entry sdk.SessionEntry
			if json.Unmarshal(line, &entry) == nil && entry.ID != "" && entry.Type != "session" {
				item := searchEntry{}
				if entry.ParentID != nil {
					item.parent = *entry.ParentID
				}
				if entry.Message != nil {
					item.text = entry.Message.ContentString()
				}
				entries[entry.ID] = item
				leaf = entry.ID
			}
		}
		if readErr != nil {
			if readErr != io.EOF {
				return ""
			}
			break
		}
	}
	var parts []string
	seen := make(map[string]bool)
	for leaf != "" && !seen[leaf] {
		seen[leaf] = true
		entry, ok := entries[leaf]
		if !ok {
			break
		}
		if entry.text != "" {
			parts = append(parts, entry.text)
		}
		leaf = entry.parent
	}
	for left, right := 0, len(parts)-1; left < right; left, right = left+1, right-1 {
		parts[left], parts[right] = parts[right], parts[left]
	}
	text := strings.Join(parts, "\n")
	if a.sessionSearchCache == nil {
		a.sessionSearchCache = make(map[string]savedTranscriptCache)
	}
	a.sessionSearchCache[s.Path] = savedTranscriptCache{Modified: info.ModTime(), Size: info.Size(), Text: text}
	return text
}

func (a *app) remapSessionState(oldID, newID string) {
	if oldID == newID {
		return
	}
	if state, ok := a.shellStates[oldID]; ok {
		a.shellStates[newID] = state
		delete(a.shellStates, oldID)
	}
	for index := range a.navigation.entries {
		if a.navigation.entries[index].Session == oldID {
			a.navigation.entries[index].Session = newID
		}
	}
	if a.activeID == oldID {
		a.activeID = newID
	}
}

func (a *app) followSession(s *session) {
	if s != nil && s.ID == a.activeID && a.threadScroll.MaxY-a.threadScroll.Y <= 64 {
		a.scrollToEnd = true
	}
}

func (a *app) savePanelPreferences() {
	if a.host != nil {
		if err := a.host.savePreferences(a); err != nil {
			a.pendingToast = "Desktop settings: " + err.Error()
		}
	}
}
