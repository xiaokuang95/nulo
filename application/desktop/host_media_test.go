package main

import (
	"encoding/json"
	"testing"

	"github.com/xiaokuang95/nulo/sdk"
)

func TestUserMessagePresentationUsesOnlyExplicitHostMetadata(t *testing.T) {
	literal := "keep this text\n\nAttached files:\n- C:\\notes.txt"
	content, err := json.Marshal(literal)
	if err != nil {
		t.Fatal(err)
	}
	for _, details := range []json.RawMessage{nil, json.RawMessage(`{`), json.RawMessage(`{"type":"another-host","text":"hidden"}`)} {
		text, paths := userMessagePresentation(sdk.Message{Content: content, Details: details})
		if text != literal || len(paths) != 0 {
			t.Fatalf("ordinary user content was reinterpreted: text=%q paths=%v", text, paths)
		}
	}
	for _, original := range []string{"describe this image", ""} {
		details, err := json.Marshal(desktopUserInput{Type: "desktop-input", Text: original, Attachments: []string{"pixel.png"}})
		if err != nil {
			t.Fatal(err)
		}
		text, paths := userMessagePresentation(sdk.Message{Content: content, Details: details})
		if text != original || len(paths) != 1 || paths[0] != "pixel.png" {
			t.Fatalf("attachment presentation was lost: text=%q paths=%v", text, paths)
		}
	}
}
