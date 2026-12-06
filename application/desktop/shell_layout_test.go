package main

import (
	"fmt"
	"math"
	"net/url"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWelcomeUsesSplitBuilderAndBrowserWorkspace(t *testing.T) {
	a := newFixtureApp()
	a.newSession()
	a.dockOpen = false
	a.sidebarOpen = false
	tt := ui.NewTester(a.view, 1280, 820)
	tt.SetTitleBar(ui.TitleBar{})
	tt.Frame()

	heading, headingOK := tt.Find("What should we build?")
	composer, composerOK := tt.Find("Message nulo")
	address, addressOK := tt.Find("Search files or enter a URL")
	terminal, terminalOK := tt.Find("Open Terminal")
	if !headingOK || !composerOK || !addressOK || !terminalOK {
		t.Fatalf("split welcome is missing a pane: %v", tt.Texts())
	}
	if heading.X < sidebarRailWidth || heading.X+heading.W > sidebarRailWidth+welcomePaneWidth ||
		composer.X < sidebarRailWidth || composer.X+composer.W > sidebarRailWidth+welcomePaneWidth ||
		address.X < sidebarRailWidth+welcomePaneWidth || address.Y < 220 ||
		terminal.X < sidebarRailWidth+welcomePaneWidth || terminal.Y <= address.Y+address.H {
		t.Fatalf("unexpected split welcome geometry: heading=%+v composer=%+v address=%+v terminal=%+v", heading, composer, address, terminal)
	}
	if tt.HasText("What should we work on?") || tt.HasText("Debug an issue") || !tt.HasText("New tab") {
		t.Fatalf("old welcome content leaked into the latest workspace: %v", tt.Texts())
	}
	if err := tt.Click("Open Terminal"); err != nil {
		t.Fatal(err)
	}
	if a.dockOpen || a.dockDrawer || !tt.HasText("Select terminal tab") || tt.HasText("Browser address") {
		t.Fatal("terminal tile did not open a terminal tab in the browser workspace")
	}
}

func TestBrowserWorkspaceCanExpandAndRestoreBuilder(t *testing.T) {
	a := newFixtureApp()
	a.newSession()
	a.dockOpen = false
	a.active().browserTabs.Address = "https://example.test/path"
	tt := ui.NewTester(a.view, 1280, 820)
	tt.SetTitleBar(ui.TitleBar{})
	tt.Frame()
	before, beforeOK := tt.Find("Browser address")
	if !beforeOK || !tt.HasText("Message nulo") {
		t.Fatalf("builder workspace is incomplete before expand: %v", tt.Texts())
	}
	if err := tt.Click("Expand browser"); err != nil {
		t.Fatal(err)
	}
	if !a.browserExpanded || tt.HasText("What should we build?") || !tt.HasText("Floating chat") || !tt.HasText("Exit full view") {
		t.Fatalf("browser full view did not replace the builder with floating chat: expanded=%t texts=%v", a.browserExpanded, tt.Texts())
	}
	after, afterOK := tt.Find("Browser address")
	if !afterOK || after.X >= before.X || math.Abs(float64(after.W-576)) > 3 || a.active().browserTabs.Address != "https://example.test/path" {
		t.Fatalf("expanded browser did not center the reference-width address or retain its draft: before=%+v after=%+v address=%q", before, after, a.active().browserTabs.Address)
	}
	if err := tt.Click("Exit full view"); err != nil {
		t.Fatal(err)
	}
	if a.browserExpanded || !tt.HasText("Message nulo") || !tt.HasText("Expand browser") || a.active().browserTabs.Address != "https://example.test/path" {
		t.Fatalf("restoring browser lost the builder or address draft: expanded=%t address=%q texts=%v", a.browserExpanded, a.active().browserTabs.Address, tt.Texts())
	}
}

func TestWelcomeBrowserCanHideAndRestore(t *testing.T) {
	for _, width := range []int{880, 1280} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := newFixtureApp()
			a.newSession()
			a.dockOpen = false
			a.active().browserTabs.Address = "https://example.test/unsent"
			tt := ui.NewTester(a.view, width, 820)
			tt.SetTitleBar(ui.TitleBar{})
			tt.Frame()
			tt.Type("Keep this draft")
			before, ok := tt.Find("Message nulo")
			if !ok {
				t.Fatal("split composer is missing")
			}
			if err := tt.Click("Toggle browser sidebar"); err != nil {
				t.Fatal(err)
			}
			after, ok := tt.Find("Message nulo")
			heading, headingOK := tt.Find("What should we build?")
			if tt.HasText("Browser address") || tt.HasText("New tab") || !ok || after.W <= before.W+200 ||
				!headingOK || heading.H > 40 || !tt.HasText("Show browser") {
				t.Fatalf("hiding browser did not produce the wide welcome: composer=%+v heading=%+v texts=%v", after, heading, tt.Texts())
			}
			tt.Type(" while hidden")
			if a.draft != "Keep this draft while hidden" || a.active().browserTabs.Address != "https://example.test/unsent" {
				t.Fatalf("hide lost draft, focus or address: draft=%q address=%q", a.draft, a.active().browserTabs.Address)
			}
			if err := tt.Click("Show browser"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			restored, ok := tt.Find("Message nulo")
			if !ok || restored.W != before.W || !tt.HasText("Browser address") ||
				a.draft != "Keep this draft while hidden" || a.active().browserTabs.Address != "https://example.test/unsent" || !a.active().Welcome {
				t.Fatalf("restore lost workspace, focus or draft: composer=%+v draft=%q address=%q", restored, a.draft, a.active().browserTabs.Address)
			}
		})
	}
}

func TestHiddenBrowserWelcomeShowsWideControls(t *testing.T) {
	for _, width := range []int{880, 1280} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := newFixtureApp()
			a.newSession()
			a.dockOpen = false
			a.active().Approval = "manual"
			a.active().Model = "fixture/a-model-with-a-very-long-display-name"
			tt := ui.NewTester(a.view, width, 820)
			tt.SetTitleBar(ui.TitleBar{})
			tt.Frame()
			if _, ok := tt.Find("Choose project"); ok || tt.HasText("Ask for approval") {
				t.Fatal("wide labels leaked into the split builder")
			}
			if err := tt.Click("Toggle browser sidebar"); err != nil {
				t.Fatal(err)
			}
			if _, ok := tt.Find("Choose project"); !ok || !tt.HasText("Ask for approval") {
				t.Fatalf("wide welcome is missing reference controls: %v", tt.Texts())
			}
			computer, _ := tt.Find("Choose computer or project")
			project, projectOK := tt.Find("Choose project folder")
			permission, permissionOK := tt.Find("Manual")
			model, modelOK := tt.Find("Switch model")
			send, sendOK := tt.Find("Send message")
			if !projectOK || project.X < computer.X+computer.W || project.X > computer.X+computer.W+20 || project.W < 100 ||
				!permissionOK || permission.W < 90 || !modelOK || !sendOK ||
				permission.X+permission.W > model.X || model.X+model.W > send.X || send.X+send.W > float32(width) {
				t.Fatalf("wide controls overlap or project is not beside computer: computer=%+v project=%+v permission=%+v model=%+v send=%+v", computer, project, permission, model, send)
			}
			if err := tt.Click("Manual"); err != nil {
				t.Fatal(err)
			}
			if !a.showPerm {
				t.Fatal("wide permission label did not open the actual permission chooser")
			}
		})
	}
}

func TestHiddenBrowserWelcomeMatchesReferenceGeometry(t *testing.T) {
	a := newFixtureApp()
	a.newSession()
	a.dockOpen = false
	tt := ui.NewTester(a.view, 1280, 820)
	tt.SetTitleBar(ui.TitleBar{})
	tt.Frame()
	if err := tt.Click("Toggle browser sidebar"); err != nil {
		t.Fatal(err)
	}
	for _, target := range []struct {
		label      string
		x, y, w, h float32
	}{
		{"Welcome symbol", 786, 310, 48, 48},
		{"Message nulo", 443, 706, 734, 60},
		{"Show browser", 1248, 51, 28, 28},
	} {
		r, ok := tt.Find(target.label)
		if !ok || math.Abs(float64(r.X-target.x)) > 3 || math.Abs(float64(r.Y-target.y)) > 3 ||
			math.Abs(float64(r.W-target.w)) > 3 || math.Abs(float64(r.H-target.h)) > 3 {
			t.Errorf("%s geometry=%+v; want near (%v,%v,%v,%v)", target.label, r, target.x, target.y, target.w, target.h)
		}
	}
	if !tt.HasText("Choose project folder") || !tt.HasText(approvalLabel(a.active().Approval)) {
		t.Fatalf("wide welcome context and permission controls are missing: %v", tt.Texts())
	}
	a.newSession()
	tt.Frame()
	if tt.HasText("Browser address") || !tt.HasText("Show browser") {
		t.Fatalf("new chat reopened a browser hidden in this window: %v", tt.Texts())
	}
}

func TestWelcomeToolbarKeepsControlsVisible(t *testing.T) {
	for _, width := range []int{880, 1280} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := newFixtureApp()
			a.newSession()
			a.active().Model = "fixture/a-model-with-a-very-long-display-name"
			a.dockOpen = false
			tt := ui.NewTester(a.view, width, 820)
			tt.Frame()
			composer, ok := tt.Find("Message nulo")
			if !ok {
				t.Fatal("composer missing")
			}
			previousRight := composer.X
			for _, label := range []string{"Attach files", approvalLabel(a.active().Approval), "Switch model", "Send message"} {
				r, ok := tt.Find(label)
				if !ok || r.X < previousRight || r.X+r.W > composer.X+composer.W || r.W < 20 {
					t.Fatalf("welcome toolbar control %q overlaps or escapes composer: control=%+v composer=%+v previousRight=%v", label, r, composer, previousRight)
				}
				previousRight = r.X + r.W
			}
			if err := tt.Click("Message nulo"); err != nil {
				t.Fatal(err)
			}
			tt.Type("Build the toolbar fixture")
			if err := tt.Click("Send message"); err != nil {
				t.Fatal(err)
			}
			if a.active().Welcome || a.draft != "" || !tt.HasText("Build the toolbar fixture") {
				t.Fatal("visible send control did not deliver the prompt")
			}
		})
	}
}

func TestWelcomeResizeRetainsComposerFocus(t *testing.T) {
	a := newFixtureApp()
	a.newSession()
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	tt.Type("Before resize ")
	tt.SetSize(880, 620)
	tt.Type("after resize")
	if a.draft != "Before resize after resize" {
		t.Fatalf("responsive layout dropped composer focus: draft=%q", a.draft)
	}
	tt.SetSize(1280, 820)
	tt.Type(" restored")
	if a.draft != "Before resize after resize restored" {
		t.Fatalf("restored sidebar dropped composer focus: draft=%q", a.draft)
	}
}

func TestLatestWelcomeReferenceGeometry(t *testing.T) {
	a := newFixtureApp()
	a.newSession()
	a.dockOpen = false
	tt := ui.NewTester(a.view, 1280, 820)
	tt.SetTitleBar(ui.TitleBar{})
	tt.Frame()
	// Coordinates use the safe 1280x820 Codex capture, including its 340px sidebar.
	for _, target := range []struct {
		label      string
		x, y, w, h float32
	}{
		{"New tab", 664, 48, 238, 28},
		{"Browser address", 682, 272, 576, 50},
		{"Open Terminal", 682, 393, 138, 88},
	} {
		r, ok := tt.Find(target.label)
		if !ok || math.Abs(float64(r.X-target.x)) > 3 || math.Abs(float64(r.Y-target.y)) > 3 ||
			math.Abs(float64(r.W-target.w)) > 3 || math.Abs(float64(r.H-target.h)) > 3 {
			t.Errorf("%s geometry=%+v; want near (%v,%v,%v,%v)", target.label, r, target.x, target.y, target.w, target.h)
		}
	}
	badge, ok := tt.Find("Welcome symbol")
	heading, headingOK := tt.Find("What should we build?")
	if !ok || !headingOK || math.Abs(float64(badge.Y-277)) > 3 || math.Abs(float64(heading.Y-350)) > 3 ||
		heading.W > 245 || heading.H < 60 || heading.Y-badge.Y-badge.H < 24 {
		t.Errorf("welcome symbol and wrapped heading differ from reference: badge=%+v heading=%+v", badge, heading)
	}
}

func TestWelcomeContextBarOffersComputerAndProjectSelection(t *testing.T) {
	a := newFixtureApp()
	a.newSession()
	a.dockOpen = false
	tt := ui.NewTester(a.view, 1280, 820)
	tt.SetTitleBar(ui.TitleBar{})
	tt.Frame()
	if !tt.HasText("This computer") || !tt.HasText("Choose project folder") || !tt.HasText("Message nulo") {
		t.Fatalf("new-chat context controls missing: %v", tt.Texts())
	}
}

func TestWelcomeComputerMenuSwitchesActualWorkspace(t *testing.T) {
	opts := recoveryTestOptions(t)
	opts.Workspace, opts.Trusted = gitTestRepo(t), true
	a := newAppWithHost(opts)
	defer a.closeHost()
	s := a.active()
	a.draft = "Keep this prompt"
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	if err := tt.Click("Choose computer or project"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Worktree"); err != nil {
		t.Fatal(err)
	}
	if s.Env != "Worktree" || samePath(s.CWD, opts.Workspace) || a.host.engine(s).rt.Services.CWD != s.CWD {
		t.Fatalf("worktree menu did not switch the real workspace: env=%q cwd=%q", s.Env, s.CWD)
	}
	if err := tt.Click("Choose computer or project"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("This computer"); err != nil {
		t.Fatal(err)
	}
	if s.Env != "Local" || !samePath(s.CWD, opts.Workspace) || a.host.engine(s).rt.Services.CWD != s.CWD || a.draft != "Keep this prompt" {
		t.Fatalf("local menu lost workspace or draft: env=%q cwd=%q draft=%q", s.Env, s.CWD, a.draft)
	}
}

func TestSidebarProjectsUseLatestNavigationStructure(t *testing.T) {
	a, tt := newTester()
	a.dockOpen = false
	tt.Frame()
	for _, label := range []string{"Codex", "New chat", "Scheduled", "Plugins", "Projects", "NULO", "Recents", "Settings"} {
		if !tt.HasText(label) {
			t.Errorf("latest sidebar item %q is missing: %v", label, tt.Texts())
		}
	}
	if tt.HasText("Start from scratch") || tt.HasText("Use an existing folder") || tt.HasText("Chats") {
		t.Fatalf("outdated project creation or chat grouping remains in sidebar: %v", tt.Texts())
	}
	if err := tt.Click("Scheduled"); err != nil {
		t.Fatal(err)
	}
	if a.destination() != "scheduled" || !tt.HasText("Scheduled tasks") || !tt.HasText("not available yet") {
		t.Fatalf("unsupported scheduled workflow is not disclosed on its page: destination=%q texts=%v", a.destination(), tt.Texts())
	}
	if err := tt.Click("Open project NULO"); err != nil {
		t.Fatal(err)
	}
	if a.active().Project != "nulo" || a.destination() != "chat" {
		t.Fatalf("project did not navigate to its recent chat: project=%q page=%q", a.active().Project, a.destination())
	}
	previousID := a.activeID
	if err := tt.Click("New chat in NULO"); err != nil {
		t.Fatal(err)
	}
	if a.activeID == previousID || a.active().Project != "nulo" || !a.active().Welcome {
		t.Fatalf("project shortcut did not create a new project chat: active=%+v", a.active())
	}
	if err := tt.Click("Organize projects"); err != nil {
		t.Fatal(err)
	}
	if a.destination() != "projects" {
		t.Fatalf("project organizer opened %q", a.destination())
	}
}

func TestNormalizeBrowserAddress(t *testing.T) {
	for _, tc := range []struct {
		input, want string
	}{
		{"https://example.com", "https://example.com"},
		{"example.com/docs", "https://example.com/docs"},
		{"http://127.0.0.1:8080", "http://127.0.0.1:8080"},
	} {
		got, err := normalizeBrowserAddress(tc.input)
		if err != nil || got != tc.want {
			t.Errorf("normalizeBrowserAddress(%q) = %q, %v; want %q", tc.input, got, err, tc.want)
		}
	}
	search, err := normalizeBrowserAddress("find these words")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(search)
	if err != nil || parsed.Host != "www.google.com" || parsed.Query().Get("q") != "find these words" {
		t.Fatalf("search query not safely encoded: %q, %v", search, err)
	}
	for _, input := range []string{"", "javascript:alert(1)", "file:///C:/secret", "https://", "two\nlines"} {
		if got, err := normalizeBrowserAddress(input); err == nil {
			t.Errorf("normalizeBrowserAddress(%q) accepted %q", input, got)
		}
	}
}

func TestBrowserNavigationWithoutNativeViewReportsUnavailable(t *testing.T) {
	a := newFixtureApp()
	tabs := &a.active().browserTabs
	tabs.Address = "example.com"
	a.navigateBrowser(a.active())
	if tabs.Error == "" || tabs.Address != "example.com" || tabs.HasPage {
		t.Fatalf("missing native browser was not reported safely: address=%q hasPage=%t error=%q", tabs.Address, tabs.HasPage, tabs.Error)
	}
}

func TestComposerProjectSelectionCarriesDraftAndAttachments(t *testing.T) {
	a, tt := newTester()
	a.newSession()
	a.active().Welcome = false
	originalID := a.activeID
	a.draft, a.attachments = "Investigate this", []string{"notes.md"}
	tt.Frame()
	if err := tt.Click("Choose chat project"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("dotfiles"); err != nil {
		t.Fatal(err)
	}
	if a.activeID == originalID || a.active().Project != "dotfiles" || a.draft != "Investigate this" || len(a.attachments) != 1 || a.attachments[0] != "notes.md" {
		t.Fatalf("project selection lost prompt: id=%s project=%s draft=%q attachments=%v", a.activeID, a.active().Project, a.draft, a.attachments)
	}
	a.selectSession(originalID)
	if a.draft != "Investigate this" || len(a.attachments) != 1 {
		t.Fatal("project selection overwrote original chat draft")
	}
}

func TestSearchDialogDismissesWithoutStoppingTurn(t *testing.T) {
	a, tt := newTester()
	a.selectSession("s3")
	a.active().Status = "running"
	id := a.activeID
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	input, ok := tt.Find("Search sessions")
	if !ok || input.W > 520 || input.Y < 150 || input.Y > 350 || !a.anyOverlayOpen() {
		t.Fatalf("search is not a centered dialog: %+v", input)
	}
	tt.Key(0, ui.KeyEscape)
	if a.destination() != "chat" || a.searchOpen || a.activeID != id || a.active().Status != "running" || tt.HasText("Search sessions") {
		t.Fatalf("dismissal changed turn: destination=%s active=%s status=%s", a.destination(), a.activeID, a.active().Status)
	}
}

func TestSearchDialogKeyboardAndBackdrop(t *testing.T) {
	a, tt := newTester()
	a.openPage("projects")
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	tt.ClickAt(5, 100)
	if a.destination() != "projects" || a.searchOpen {
		t.Fatal("search backdrop did not restore previous page")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	expected := a.visibleSessions()[1].ID
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	if a.destination() != "chat" || a.activeID != expected || a.searchOpen {
		t.Fatalf("keyboard result: destination=%s active=%s want=%s", a.destination(), a.activeID, expected)
	}
}

func TestSettingsUsesPrimarySidebarAndReturnsToApp(t *testing.T) {
	a, tt := newTester()
	a.openPage("plugins")
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyComma)
	nav, ok := tt.Find("Back to app")
	if !ok || nav.X > sidebarWidth || tt.HasText("New session") || !tt.HasText("Integrations") {
		t.Fatalf("settings retained a second sidebar: %v", tt.Texts())
	}
	if err := tt.Click("Appearance"); err != nil {
		t.Fatal(err)
	}
	if a.settingsTab != 3 || !tt.HasText("Neutral") {
		t.Fatal("appearance was not reachable")
	}
	if err := tt.Click("Back to app"); err != nil {
		t.Fatal(err)
	}
	if a.destination() != "plugins" {
		t.Fatalf("back to app stopped at a settings tab: %s", a.destination())
	}
}
