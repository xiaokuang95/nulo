package main

import (
	"image/color"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBrowserFullViewCanvasAndDrawers(t *testing.T) {
	for _, size := range [][2]int{{1280, 820}, {880, 620}} {
		a := newFixtureApp()
		a.newSession()
		a.dockOpen = false
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.SetTitleBar(ui.TitleBar{})
		tt.Frame()
		if err := tt.Click("Expand browser"); err != nil {
			t.Fatal(err)
		}
		a.dockDrawer, a.sidebarDrawer = true, true
		tt.Frame()
		if tt.HasText("Close review dock") || tt.HasText("Close sidebar") {
			t.Fatalf("drawers cover full browser view at %v: %v", size, tt.Texts())
		}
		got := color.RGBAModel.Convert(tt.Image().At(size[0]-100, 200)).(color.RGBA)
		if got != (color.RGBA{255, 255, 255, 255}) {
			t.Fatalf("full-view canvas is %v at %v", got, size)
		}
		if _, ok := icons["minus"]; !ok {
			t.Fatal("floating header collapse icon is missing")
		}
		if _, ok := icons["chat"]; !ok {
			t.Fatal("chat bubble icon is missing")
		}
		exit, ok := tt.Find("Exit full view")
		if !ok || exit.W < 90 {
			t.Fatalf("exit should show its text: %+v", exit)
		}
		if err := tt.Click("Select chat tab"); err != nil {
			t.Fatal(err)
		}
		if !tt.HasText("Choose project") {
			t.Fatalf("wide chat context omits Choose project: %v", tt.Texts())
		}
	}
}

func TestFloatingChatKeepsAttachmentsAndOptionsInsideWindow(t *testing.T) {
	a := newFixtureApp()
	a.newSession()
	a.dockOpen = false
	a.attachments = []string{"floating-note.txt"}
	tt := ui.NewTester(a.view, 880, 620)
	tt.SetTitleBar(ui.TitleBar{})
	tt.Frame()
	if err := tt.Click("Expand browser"); err != nil {
		t.Fatal(err)
	}
	panel, panelOK := tt.Find("Floating chat")
	remove, removeOK := tt.Find("Remove floating-note.txt")
	editor, editorOK := tt.Find("Message nulo")
	send, sendOK := tt.Find("Send message")
	if !panelOK || !removeOK || !editorOK || !sendOK || panel.Y < 90 || panel.Y+panel.H > 620 ||
		remove.Y < panel.Y || remove.Y+remove.H > editor.Y || editor.X+editor.W > send.X ||
		math.Abs(float64(editor.Y+editor.H/2-send.Y-send.H/2)) > 3 {
		t.Fatalf("floating attachment/editor clipped: panel=%+v remove=%+v editor=%+v send=%+v", panel, remove, editor, send)
	}
	if err := tt.Click("Chat options"); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"Choose computer or project", "Choose project folder", "Switch model", approvalLabel(a.active().Approval)} {
		row, ok := tt.Find(label)
		if !ok || row.X < 0 || row.X+row.W > 880 || row.Y < 90 || row.Y+row.H > 620 {
			t.Fatalf("chat option %q is outside viewport: %+v", label, row)
		}
	}
	if tt.HasText("CHAT OPTIONS") {
		t.Fatal("unreferenced options heading remains visible")
	}
}
