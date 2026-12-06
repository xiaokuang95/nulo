package main

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type slashCommand struct {
	Name string
	Desc string
	Key  string
}

var slashCommands = []slashCommand{
	{"/plan", "Open the plan for this session", "⇧⌘P"},
	{"/diff", "Review the working-tree changes", "⇧⌘D"},
	{"/review", "Alias for /diff", "⇧⌘D"},
	{"/terminal", "Open the terminal dock", ""},
	{"/model", "Switch model or thinking level", ""},
	{"/settings", "Open settings", "⌘,"},
	{"/context", "Inspect context usage and loaded files", ""},
	{"/compact", "Drop stale tool results from context", ""},
	{"/approve", "Approve the pending command", ""},
	{"/clear", "Start a clean thread", ""},
}

func (a *app) composer(c *ui.Context, s *session) {
	p := a.pal()
	if a.sessionFlags[s.ID].Archived {
		ui.Row(c).FillWidth().Padding(16, 24).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "This chat is archived").FontSize(13).TextColor(p.text3).Grow(1)
			if a.smallButton(c, "Restore chat").Clicked() {
				a.archiveSession(s, false)
			}
		})
		return
	}
	bottom := float32(16)
	if a.compactDensity {
		bottom = 8
	}
	dock := ui.Column(c).Shrink(0).FillWidth().Padding(0, 24, bottom, 24).Background(p.surface)
	dock.Children(func() {
		wrap := ui.Column(c).WidthPercent(100).MaxWidth(736).AlignSelf(ui.Center)
		wrap.Children(func() {
			a.composerBox(c, s)
			a.composerProject(c, s)
			a.composerMeta(c, s)
		})
	})
}

func (a *app) composerBox(c *ui.Context, s *session) {
	p := a.pal()
	approval := s.pendingApproval()
	border := p.lineStrong
	if approval != nil {
		border = p.warn.Alpha(0.38)
	}
	shadow := ui.RGBA(0, 0, 0, 0.22)
	if !p.dark {
		shadow = ui.RGBA(0, 0, 0, 0.06)
	}
	box := ui.Column(c).FillWidth().Clip().Radius(20).Border(1, border).Background(p.surface).
		Shadow(0, 12, 32, 0, shadow)
	miniComposer := a.browserExpanded && !s.browserTabs.ChatActive
	if miniComposer {
		box.MinHeight(100).Radius(22).BorderColor(chooser(p.dark, p.lineStrong, ui.Hex("#ededed"))).
			Shadow(0, 8, 20, 0, ui.RGBA(0, 0, 0, 0.12))
	}
	if paths := box.DroppedFiles(); len(paths) > 0 {
		a.addAttachments(paths)
	}
	box.Children(func() {
		a.promptQueue(c, s)
		if miniComposer {
			ui.Row(c).FillWidth().Height(46).Shrink(0).Padding(0, 10).Gap(8).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(chooser(p.dark, p.line, ui.Hex("#ededed"))).Children(func() {
				collapse := ui.ButtonBase(c).Size(22, 22).Radius(5).Label("Collapse floating chat")
				if collapse.Hovered() {
					collapse.Background(p.hover)
				}
				if collapse.Clicked() {
					a.browserChatCollapsed = true
					a.showChatOptions = false
				}
				collapse.Children(func() { a.icon(c, "minus", 12, p.text3) })
				ui.Text(c, "Chat").FontSize(13).FontWeight(500).TextColor(p.text3).Grow(1)
			})
		}
		editing := a.editingMessage(s)
		if editing {
			ui.Row(c).FillWidth().Height(30).Padding(0, 12).Gap(7).AlignItems(ui.Center).
				Background(p.accentSoft).BorderWidth(0, 0, 1, 0).BorderColor(p.accent.Alpha(0.18)).Children(func() {
				a.icon(c, "edit", 12, p.accent)
				ui.Text(c, "Editing message · Enter to resend").Font("monospace").FontSize(10).TextColor(p.accent2).Grow(1)
				if a.smallButton(c, "Cancel").Clicked() {
					a.cancelMessageEdit(true)
				}
			})
		}
		if len(a.attachments) > 0 {
			a.attachmentTray(c)
		}
		placeholder := "Ask for follow-up changes"
		if s.Welcome {
			placeholder = "Do anything"
		}
		if editing {
			placeholder = "Edit message…"
		}
		drawInput := func() {
			minHeight := float32(58)
			padding := [4]float32{10, 15, 6, 15}
			lines := [2]int{1, 8}
			if s.Welcome {
				minHeight = 60
			}
			if a.compactDensity {
				minHeight = 44
			}
			if miniComposer {
				minHeight = 18
				padding = [4]float32{0, 12, 0, 12}
				lines = [2]int{1, 2}
			}
			in := ui.TextAreaBase(c, &a.draft).Placeholder(placeholder).
				Label("Message nulo").FontSize(14).LineHeight(1.6).TextColor(p.text).
				Padding(padding[0], padding[1], padding[2], padding[3]).MinHeight(minHeight).MaxHeight(184).Lines(lines[0], lines[1]).
				OnPaste(func(text string) bool { return a.pasteClipboardImage(c, text) })
			if miniComposer {
				in.Width(0).Grow(1).MinWidth(0).Height(38).MaxHeight(38).FontSize(13).Padding(8, 4).
					PlaceholderColor(chooser(p.dark, p.text4, ui.Hex("#c2c5c9")))
			}
			if a.focusComposer {
				in.Focus()
				a.focusComposer = false
			}

			in.OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEscape {
					if a.slashOpen || a.mentionOpen {
						a.slashOpen, a.mentionOpen = false, false
						return true
					}
					if a.editingMessage(s) {
						a.cancelMessageEdit(true)
						return true
					}
					return false
				}
				if a.slashOpen {
					items := a.filteredSlash()
					switch k.Key {
					case ui.KeyUp:
						if len(items) > 0 {
							a.slashIndex = (a.slashIndex - 1 + len(items)) % len(items)
						}
						return true
					case ui.KeyDown:
						if len(items) > 0 {
							a.slashIndex = (a.slashIndex + 1) % len(items)
						}
						return true
					case ui.KeyTab:
						if len(items) > 0 {
							a.slashIndex = max(0, min(a.slashIndex, len(items)-1))
							text := items[a.slashIndex].Name + " "
							a.draft = text
							k.SetText(text)
							return true
						}
					case ui.KeyEnter:
						if len(items) > 0 {
							a.runSlash(items[max(0, min(a.slashIndex, len(items)-1))].Name)
							k.SetText("")
							return true
						}
					}
				}
				if a.mentionOpen {
					items := a.currentMentions()
					switch k.Key {
					case ui.KeyUp:
						if len(items) > 0 {
							a.mentionIndex = (a.mentionIndex - 1 + len(items)) % len(items)
						}
						return true
					case ui.KeyDown:
						if len(items) > 0 {
							a.mentionIndex = (a.mentionIndex + 1) % len(items)
						}
						return true
					case ui.KeyTab:
						if len(items) > 0 {
							a.insertMention(items[max(0, min(a.mentionIndex, len(items)-1))])
							k.SetText(a.draft)
							return true
						}
					case ui.KeyEnter:
						if len(items) > 0 {
							a.insertMention(items[max(0, min(a.mentionIndex, len(items)-1))])
							k.SetText(a.draft)
							return true
						}
					}
				}
				if k.Key == ui.KeyEnter && k.Mods == 0 {
					a.send(k.Text())
					k.SetText(a.draft)
					return true
				}
				return false
			})
			if in.Changed() {
				a.syncMenus()
				a.scheduleSessionRecovery()
			}
		}
		if !miniComposer {
			drawInput()
		}

		toolbarHeight := float32(38)
		toolbarPadding := [4]float32{5, 8, 8, 9}
		if miniComposer {
			toolbarHeight = 52
			toolbarPadding = [4]float32{8, 8, 0, 8}
		}
		toolbar := ui.Row(c).FillWidth().Height(toolbarHeight).Shrink(0).
			Padding(toolbarPadding[0], toolbarPadding[1], toolbarPadding[2], toolbarPadding[3]).
			Gap(4).AlignItems(ui.Center)
		toolbar.Children(func() {
			a.iconButton(c, "plus", "Attach files", false, a.pickAttachments)
			if miniComposer {
				drawInput()
				options := a.iconButton(c, "sliders-horizontal", "Chat options", a.showChatOptions, nil).Radius(14)
				if options.Clicked() {
					a.showChatOptions = !a.showChatOptions
					a.showPerm, a.showEnv, a.showModel = false, false, false
				}
				if a.showChatOptions {
					ui.Popover(c, options, &a.showChatOptions, func() { a.chatOptionsPopover(c, s) }).
						Background(p.surface).Radius(18).Shadow(0, 4, 12, 0, ui.RGBA(0, 0, 0, 0.10))
				}
				a.sendButton(c, s)
				return
			}

			perm := ui.Element{}
			if s.Welcome && (a.browserHidden || s.browserTabs.ChatActive) {
				label := approvalLabel(s.Approval)
				if s.Approval == "manual" {
					label = "Ask for approval"
				}
				perm = ui.ButtonBase(c).Height(28).Padding(0, 6).Shrink(0).Radius(6).
					Label(approvalLabel(s.Approval)).Tooltip(approvalLabel(s.Approval))
				if a.showPerm || perm.Hovered() {
					perm.Background(p.surface2)
				}
				perm.Children(func() { ui.Text(c, label).FontSize(12).TextColor(p.text4).SingleLine() })
			} else if s.Welcome {
				perm = a.iconButton(c, "hand", approvalLabel(s.Approval), a.showPerm, nil)
			} else {
				perm = a.chip(c, "shield", approvalLabel(s.Approval), a.showPerm)
			}
			if perm.Clicked() {
				a.showPerm = !a.showPerm
				a.showEnv, a.showModel = false, false
			}
			if a.showPerm {
				ui.Popover(c, perm, &a.showPerm, func() { a.permissionPopover(c, s) })
			}

			if !s.Welcome {
				ui.Spacer(c)
			}

			model := a.modelChip(c, s)
			if model.Clicked() {
				a.showModel = !a.showModel
				a.showPerm, a.showEnv = false, false
			}
			if a.showModel {
				ui.Popover(c, model, &a.showModel, func() { a.modelPopover(c, s) })
			}
			a.sendButton(c, s)
		})
	})

	current := strings.TrimSpace(a.draft)
	if strings.HasPrefix(current, "/") && a.slashOpen {
		items := a.filteredSlash()
		if len(items) > 0 {
			ui.Popover(c, box, &a.slashOpen, func() { a.slashMenu(c, items) })
		}
	}
	if a.mentionOpen {
		items := a.currentMentions()
		if len(items) > 0 {
			ui.Popover(c, box, &a.mentionOpen, func() { a.mentionMenu(c, items) })
		}
	}
}

func (a *app) pickAttachments() {
	if a.win == nil {
		a.pendingToast = "Drop files onto the composer to attach them"
		return
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: a.win, Title: "Attach files", ButtonLabel: "Attach", Multiple: true,
	})
	if err != nil || len(paths) == 0 {
		return
	}
	a.addAttachments(paths)
}

func (a *app) addAttachments(paths []string) {
	seen := make(map[string]bool, len(a.attachments))
	for _, p := range a.attachments {
		seen[p] = true
	}
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		a.attachments = append(a.attachments, p)
	}
	if len(a.attachments) > 0 {
		a.pendingToast = "Attached " + filepath.Base(a.attachments[len(a.attachments)-1])
	}
	a.scheduleSessionRecovery()
}

func (a *app) attachmentTray(c *ui.Context) {
	p := a.pal()
	items := append([]string(nil), a.attachments...)
	remove := -1
	tray := ui.Row(c).FillWidth().Padding(9, 12, 2, 12).Gap(6).Wrap()
	tray.Children(func() {
		for i, path := range items {
			idx := i
			height := float32(25)
			if isImagePath(path) {
				height = 40
			}
			chip := ui.Row(c).Height(height).Padding(0, 7).Gap(5).Radius(5).
				Border(1, p.line).Background(p.surface2).AlignItems(ui.Center)
			chip.Children(func() {
				if !a.imageThumbButton(c, path, 34) {
					a.icon(c, "file", 11, p.text4)
				}
				ui.Text(c, filepath.Base(path)).Font("monospace").FontSize(10).
					TextColor(p.text3).SingleLine()
				button := ui.ButtonBase(c).Size(17, 17).Radius(4).Label("Remove " + filepath.Base(path))
				if button.Hovered() {
					button.Background(p.hover)
				}
				if button.Clicked() {
					remove = idx
				}
				button.Children(func() { a.icon(c, "x", 9, p.text4) })
			})
		}
	})
	if remove >= 0 && remove < len(a.attachments) {
		a.attachments = append(a.attachments[:remove], a.attachments[remove+1:]...)
		a.scheduleSessionRecovery()
	}
}

func (a *app) syncMenus() {
	d := a.draft
	if d == a.lastDraft {
		return
	}
	a.lastDraft = d
	trimmed := strings.TrimSpace(d)
	if strings.HasPrefix(trimmed, "/") && !strings.Contains(trimmed, " ") {
		a.slashOpen = true
		a.slashIndex = 0
	} else {
		a.slashOpen = false
	}
	if _, ok := a.mentionQuery(); ok {
		a.mentionOpen = true
		a.mentionIndex = 0
	} else {
		a.mentionOpen = false
	}
}

func (a *app) mentionQuery() (string, bool) {
	d := a.draft
	i := strings.LastIndexByte(d, '@')
	if i < 0 {
		return "", false
	}
	if i > 0 {
		prev := d[i-1]
		if prev != ' ' && prev != '\n' && prev != '\t' {
			return "", false
		}
	}
	q := d[i+1:]
	if strings.ContainsAny(q, " \n\t") {
		return "", false
	}
	return q, true
}

func (a *app) filteredSlash() []slashCommand {
	trimmed := strings.TrimSpace(a.draft)
	q := strings.TrimPrefix(trimmed, "/")
	if i := strings.IndexAny(q, " \n\t"); i >= 0 {
		q = q[:i]
	}
	q = strings.ToLower(q)
	var out []slashCommand
	for _, cmd := range slashCommands {
		if q == "" || strings.Contains(strings.ToLower(strings.TrimPrefix(cmd.Name, "/")), q) {
			out = append(out, cmd)
		}
	}
	return out
}

var defaultMentionFiles = []string{
	"application/desktop/main.go",
	"application/desktop/app.go",
	"application/desktop/thread.go",
	"application/desktop/dock.go",
	"application/desktop/composer.go",
	"ui/design/desktop/index.html",
	"ui/design/desktop/app.css",
	"ui/design/desktop/app.js",
	"sdk/session.go",
	"sdk/session_test.go",
	"README.md",
	"AGENTS.md",
}

func (a *app) currentMentions() []string {
	s := a.active()
	if s == nil {
		return nil
	}
	if s.CWD == "" {
		q, _ := a.mentionQuery()
		q = strings.ToLower(strings.TrimSpace(q))
		var out []string
		for _, file := range defaultMentionFiles {
			if q == "" || strings.Contains(strings.ToLower(file), q) {
				out = append(out, file)
			}
		}
		return out
	}
	return a.filteredMentions(s.CWD)
}

func (a *app) invalidateFileIndex(cwd string) {
	if cwd != "" {
		delete(a.fileIndices, filepath.Clean(cwd))
	}
}

func (a *app) runSlash(name string) {
	a.draft = ""
	a.lastDraft = ""
	a.slashOpen = false
	a.send(name)
}

func (a *app) insertMention(path string) {
	i := strings.LastIndexByte(a.draft, '@')
	if i < 0 {
		a.draft += "@" + path + " "
		return
	}
	a.draft = a.draft[:i] + "@" + path + " "
	a.mentionOpen = false
	a.lastDraft = a.draft
}

func (a *app) slashMenu(c *ui.Context, items []slashCommand) {
	p := a.pal()
	panel := ui.Column(c).Width(368).Padding(5)
	panel.Children(func() {
		head := ui.Row(c).Height(24).Padding(0, 7).AlignItems(ui.Center)
		head.Children(func() {
			ui.Text(c, "COMMANDS").Font("monospace").FontSize(9).TextColor(p.text4).LetterSpacing(0.7).Grow(1)
			ui.Text(c, "↑↓ · tab · enter").Font("monospace").FontSize(9).TextColor(p.text4)
		})
		for i, cmd := range items {
			idx := i
			row := ui.ButtonBase(c).FillWidth().Height(36).Padding(6, 8).Gap(9).Radius(5).
				Justify(ui.Start).Label(cmd.Name)
			if i == a.slashIndex {
				row.Background(p.accentSoft)
			} else if row.Hovered() {
				row.Background(p.surface2)
			}
			if row.Clicked() {
				a.runSlash(cmd.Name)
			}
			row.Children(func() {
				a.icon(c, "command", 13, chooser(i == a.slashIndex, p.accent, p.text4))
				ui.Column(c).Grow(1).Gap(1).Children(func() {
					ui.Text(c, cmd.Name).Font("monospace").FontSize(12).TextColor(p.text2)
					ui.Text(c, cmd.Desc).FontSize(11).TextColor(p.text4).SingleLine()
				})
				if cmd.Key != "" {
					a.shortcutKey(c, cmd.Key)
				}
				_ = idx
			})
		}
	})
}

func (a *app) mentionMenu(c *ui.Context, items []string) {
	p := a.pal()
	panel := ui.Column(c).Width(420).Padding(5)
	panel.Children(func() {
		head := ui.Row(c).Height(24).Padding(0, 7).AlignItems(ui.Center)
		head.Children(func() {
			a.icon(c, "at", 11, p.text4)
			ui.Text(c, "FILES").Font("monospace").FontSize(9).TextColor(p.text4).LetterSpacing(0.7).Grow(1)
			ui.Text(c, "↑↓ · enter").Font("monospace").FontSize(9).TextColor(p.text4)
		})
		for i, f := range items {
			idx := i
			row := ui.ButtonBase(c).FillWidth().Height(30).Padding(6, 8).Gap(8).Radius(5).
				Justify(ui.Start).Label(f)
			if i == a.mentionIndex {
				row.Background(p.accentSoft)
			} else if row.Hovered() {
				row.Background(p.surface2)
			}
			if row.Clicked() {
				a.insertMention(f)
			}
			row.Children(func() {
				a.icon(c, "file", 12, chooser(idx == a.mentionIndex, p.accent, p.text4))
				ui.Text(c, f).Font("monospace").FontSize(11).TextColor(p.text2).SingleLine()
			})
		}
	})
}

func (a *app) contextPill(c *ui.Context, s *session, onClick func()) {
	p := a.pal()
	pct := 0
	if s.Context.Limit > 0 {
		pct = s.Context.Used * 100 / s.Context.Limit
	}
	b := ui.ButtonBase(c).Height(25).Padding(0, 6).Gap(6).Radius(6).
		Background(ui.Transparent).Label("Context usage")
	if b.Hovered() {
		b.Background(p.surface2)
	}
	if b.Clicked() {
		onClick()
	}
	b.Children(func() {
		ring := ui.Box(c).Size(11, 11)
		ring.Draw(func(painter *ui.Painter, r ui.Rect) {
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			bg := (&ui.Path{}).Circle(cx, cy, 4.2)
			painter.StrokePath(bg, 1.6, p.lineStrong)
			if pct > 0 {
				fg := (&ui.Path{}).Circle(cx, cy, 4.2).Trim(0, float32(min(pct, 100))/100)
				painter.StrokePath(fg, 1.6, p.accent)
			}
		})
		ui.Textf(c, "%s / %s", formatTokens(s.Context.Used), formatTokens(s.Context.Limit)).
			Font("monospace").FontSize(10).TextColor(p.text4)
	})
}

func (a *app) modelChip(c *ui.Context, s *session) ui.Element {
	p := a.pal()
	label := a.trimmed(s.modelName(), 22)
	if thinking := s.thinkingName(); thinking != "" {
		label += " · " + thinking
	}
	b := ui.ButtonBase(c).Height(26).Padding(0, 7).Gap(5).Radius(6).
		Background(ui.Transparent).Label("Switch model")
	if s.Welcome {
		b.Grow(1).Shrink(1).MinWidth(0).Justify(ui.End)
	}
	if a.showModel {
		b.Background(p.surface2).BorderColor(p.lineStrong)
	} else if b.Hovered() {
		b.Background(p.surface2).BorderColor(p.line)
	}
	b.Children(func() {
		text := ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(p.text3).SingleLine()
		if s.Welcome {
			text.Shrink(1).MinWidth(0)
		}
		a.icon(c, "chevron-down", 11, p.text4)
	})
	return b
}

func (a *app) sendButton(c *ui.Context, s *session) {
	p := a.pal()
	editing := a.editingMessage(s)
	empty := strings.TrimSpace(a.draft) == ""
	running := s.Status == "running" && empty && !editing
	bg := p.accent
	color := p.accentInk
	iconName := "arrow-up"
	label := "Send message"
	if editing {
		label = "Save & resend"
	}
	if empty {
		bg, color = p.surface3, p.text4
	}
	if running {
		iconName, label = "stop", "Stop generation"
		bg, color = p.warnSoft, p.warn
	}
	if empty && !running && a.browserExpanded && !s.browserTabs.ChatActive && !p.dark {
		bg, color = ui.Hex("#909091"), ui.Hex("#ffffff")
	}
	b := ui.ButtonBase(c).Size(29, 29).Radius(15).Background(bg).Label(label)
	if b.Hovered() && (!empty || running) {
		b.Background(p.accent2)
	}
	if b.Clicked() {
		if running {
			a.stopSession(s)
		} else if !empty {
			a.send(a.draft)
		}
	}
	b.Children(func() {
		a.icon(c, iconName, 14, color)
	})
}

func (a *app) composerProject(c *ui.Context, s *session) {
	p := a.pal()
	ui.Row(c).FillWidth().Height(42).Padding(0, 10).Gap(8).AlignItems(ui.Center).
		Radius(0, 0, 18, 18).Background(p.surface2).Children(func() {
		project := ui.ButtonBase(c).Height(30).Padding(0, 6).Gap(7).Radius(6).
			Justify(ui.Start).Label("Choose chat project").Tooltip(s.CWD)
		if project.Hovered() {
			project.Background(p.hover)
		}
		project.Menu(func(m *ui.Menu) {
			for _, group := range a.projects {
				g := group
				if a.projectHidden(g) {
					continue
				}
				if m.Item(a.projectDisplayName(g.Key)).Checked(s.Project == g.Key).Chosen() {
					a.chooseComposerProject(g)
				}
			}
			m.Separator()
			if m.Item("Browse projects…").Chosen() {
				a.openPage("projects")
			}
			if m.Item("Open project folder…").Chosen() {
				a.pickProject()
			}
		})
		project.Children(func() {
			a.icon(c, "folder-plus", 13, p.text4)
			ui.Text(c, "Work in "+a.projectDisplayName(s.Project)).FontSize(12).TextColor(p.text3).SingleLine()
			a.icon(c, "chevron-down", 11, p.text4)
		})
		ui.Spacer(c)
		env := ui.ButtonBase(c).Height(28).Padding(0, 6).Gap(6).Radius(6).
			Label("Choose chat environment").Tooltip(s.Env + " · " + s.Branch)
		if env.Hovered() {
			env.Background(p.hover)
		}
		env.Children(func() {
			a.icon(c, "git-branch", 12, p.text4)
			ui.Text(c, a.trimmed(s.Branch, 24)).FontSize(12).TextColor(p.text3).SingleLine()
			a.icon(c, "chevron-down", 10, p.text4)
		})
		if env.Clicked() {
			a.showEnv = !a.showEnv
			a.showPerm, a.showModel = false, false
		}
		if a.showEnv {
			ui.Popover(c, env, &a.showEnv, func() { a.environmentPopover(c, s) })
		}
	})
}

func (a *app) chooseComposerProject(g projectGroup) {
	if s := a.active(); s == nil || s.Project == g.Key {
		return
	}
	previousID := a.activeID
	draft := a.draft
	attachments := append([]string(nil), a.attachments...)
	a.newSessionFor(g)
	if a.activeID != previousID {
		a.draft, a.attachments = draft, attachments
		a.scheduleSessionRecovery()
	}
}

func (a *app) composerMeta(c *ui.Context, s *session) {
	if s.pendingApproval() == nil && s.Status != "running" {
		return
	}
	p := a.pal()
	row := ui.Row(c).FillWidth().Padding(6, 3, 0, 3).Gap(8).AlignItems(ui.Center)
	row.Children(func() {
		left := ui.Row(c).Gap(6).AlignItems(ui.Center).Grow(1)
		left.Children(func() {
			if s.pendingApproval() != nil {
				a.icon(c, "alert", 10, p.warn)
				ui.Text(c, "1 command awaiting approval").Font("monospace").FontSize(10).TextColor(p.warn).SingleLine()
			} else if s.Status == "running" {
				ui.Box(c).Size(6, 6).Radius(6).Background(p.accent)
				ui.Text(c, "working · Esc to stop").Font("monospace").FontSize(10).TextColor(p.accent2).SingleLine()
			} else {
				ui.Text(c, "Enter to send · Shift+Enter for a new line").Font("monospace").FontSize(10).TextColor(p.text4).SingleLine()
			}
		})
	})
}

func (a *app) providerLabel(id string) string {
	for _, p := range a.providers {
		if p.ID == id {
			return p.Name
		}
	}
	return id
}

func (a *app) chatOptionsPopover(c *ui.Context, s *session) {
	p := a.pal()
	panel := ui.Column(c).Width(400).Padding(0, 6)
	panel.Children(func() {
		computer := ui.ButtonBase(c).FillWidth().Height(28).Padding(0, 8).Gap(8).Radius(6).
			Justify(ui.Start).Label("Choose computer or project")
		if computer.Hovered() {
			computer.Background(p.surface2)
		}
		computer.Menu(func(m *ui.Menu) {
			if m.Item("This computer").Checked(s.Env == "Local").Chosen() {
				a.switchEnvironment(s, "Local")
			}
			if m.Item("Worktree").Checked(s.Env == "Worktree").Chosen() {
				a.switchEnvironment(s, "Worktree")
			}
			m.Separator()
			if m.Item("Choose project folder…").Chosen() {
				a.pickProject()
			}
		})
		computer.Children(func() {
			a.icon(c, "laptop", 14, p.text2)
			label := "This computer"
			if s.Env == "Worktree" {
				label = "Worktree"
			}
			ui.Text(c, label).FontSize(12).TextColor(p.text2)
			a.icon(c, "chevron-down", 11, p.text4)
		})
		folder := ui.ButtonBase(c).FillWidth().Height(28).Padding(0, 8).Gap(8).Radius(6).
			Justify(ui.Start).Label("Choose project folder")
		if folder.Hovered() {
			folder.Background(p.surface2)
		}
		if folder.Clicked() {
			a.pickProject()
		}
		folder.Children(func() {
			a.icon(c, "folder", 14, p.text4)
			ui.Text(c, "Choose project").FontSize(12).TextColor(p.text4)
		})
		model := ui.ButtonBase(c).FillWidth().Height(28).Padding(0, 8).Gap(8).Radius(6).
			Justify(ui.Start).Label("Switch model")
		if model.Hovered() || a.showModel {
			model.Background(p.surface2)
		}
		model.Children(func() {
			a.icon(c, "brain", 14, p.text2)
			label := s.modelName()
			if thinking := s.thinkingName(); thinking != "" {
				label += " · " + thinking
			}
			ui.Text(c, label).FontSize(12).TextColor(p.text2).Grow(1).Shrink(1).MinWidth(0).SingleLine()
			a.icon(c, "chevron-right", 11, p.text4)
		})
		if model.Clicked() {
			a.showModel = !a.showModel
			a.showPerm = false
		}
		if a.showModel {
			ui.Popover(c, model, &a.showModel, func() { a.modelPopover(c, s) })
		}
		permissionLabel := approvalLabel(s.Approval)
		if s.Approval == "manual" {
			permissionLabel = "Ask for approval"
		}
		permission := ui.ButtonBase(c).FillWidth().Height(28).Padding(0, 8).Gap(8).Radius(6).
			Justify(ui.Start).Label(permissionLabel)
		if permission.Hovered() || a.showPerm {
			permission.Background(p.surface2)
		}
		if permission.Clicked() {
			a.showPerm = !a.showPerm
			a.showModel = false
		}
		permission.Children(func() {
			a.icon(c, "hand", 14, p.text3)
			ui.Text(c, permissionLabel).FontSize(12).TextColor(p.text2).Grow(1)
			a.icon(c, "chevron-right", 11, p.text4)
		})
		if a.showPerm {
			ui.Popover(c, permission, &a.showPerm, func() { a.permissionPopover(c, s) })
		}
	})
}

func (a *app) permissionPopover(c *ui.Context, s *session) {
	p := a.pal()
	panel := ui.Column(c).Width(320).Padding(6)
	panel.Children(func() {
		head := ui.Row(c).Height(26).Padding(0, 8).AlignItems(ui.Center)
		head.Children(func() {
			ui.Text(c, "PERMISSION MODE").Font("monospace").FontSize(9).TextColor(p.text4).LetterSpacing(0.7)
		})
		options := []struct{ id, title, desc string }{
			{"manual", "Manual", "Ask before commands and file edits"},
			{"auto-edits", "Auto edits", "Allow file edits; ask before commands"},
			{"plan", "Plan only", "Read and plan; never change files"},
			{"auto", "Auto", "Run commands and edits without asking"},
		}
		for _, o := range options {
			opt := o
			row := ui.ButtonBase(c).FillWidth().Height(44).Padding(7, 8).Gap(8).Radius(6).
				Justify(ui.Start).Label(opt.title)
			if s.Approval == opt.id {
				row.Background(p.accentSoft)
			} else if row.Hovered() {
				row.Background(p.surface2)
			}
			if row.Clicked() {
				s.Approval = opt.id
				a.showPerm = false
				a.focusComposer = true
				a.pendingToast = "Permission mode: " + opt.title
			}
			row.Children(func() {
				a.icon(c, "shield", 14, chooser(s.Approval == opt.id, p.accent, p.text4))
				ui.Column(c).Grow(1).Gap(1).Children(func() {
					ui.Text(c, opt.title).FontSize(12).TextColor(p.text2)
					ui.Text(c, opt.desc).FontSize(11).TextColor(p.text4).SingleLine()
				})
				if s.Approval == opt.id {
					a.icon(c, "check", 12, p.accent)
				}
			})
		}
	})
}

func (a *app) environmentPopover(c *ui.Context, s *session) {
	p := a.pal()
	panel := ui.Column(c).Width(330).Padding(6)
	panel.Children(func() {
		head := ui.Row(c).Height(26).Padding(0, 8).AlignItems(ui.Center)
		head.Children(func() {
			ui.Text(c, "ENVIRONMENT").Font("monospace").FontSize(9).TextColor(p.text4).LetterSpacing(0.7)
		})
		localCWD := s.CWD
		if s.Env == "Worktree" && s.BaseCWD != "" {
			localCWD = s.BaseCWD
		}
		localDesc := localCWD + " · current working tree"
		if localCWD == "" {
			localDesc = "current working tree"
		}
		worktreeDesc := "Create an isolated git worktree for this session"
		if s.Worktree != "" {
			worktreeDesc = s.Worktree + " · " + s.Branch
		}
		for _, o := range []struct{ id, title, desc string }{
			{"Local", "Local", localDesc},
			{"Worktree", "Worktree", worktreeDesc},
		} {
			opt := o
			row := ui.ButtonBase(c).FillWidth().Height(44).Padding(7, 8).Gap(8).Radius(6).
				Justify(ui.Start).Label(opt.title)
			if s.Env == opt.id {
				row.Background(p.accentSoft)
			} else if row.Hovered() {
				row.Background(p.surface2)
			}
			if row.Clicked() {
				a.showEnv = false
				a.switchEnvironment(s, opt.id)
				continue
			}
			row.Children(func() {
				iconName := "folder"
				if opt.id == "Worktree" {
					iconName = "git-branch"
				}
				a.icon(c, iconName, 14, chooser(s.Env == opt.id, p.accent, p.text4))
				ui.Column(c).Grow(1).Gap(1).Children(func() {
					ui.Text(c, opt.title).FontSize(12).TextColor(p.text2)
					ui.Text(c, opt.desc).FontSize(11).TextColor(p.text4).SingleLine()
				})
				if s.Env == opt.id {
					a.icon(c, "check", 12, p.accent)
				}
			})
		}
		if s.Env == "Worktree" && a.host != nil {
			record, ok := a.host.worktreeFor(s.ID)
			if ok {
				ui.Box(c).Height(1).FillWidth().Background(p.line).Margin(5, 0)
				if mergeInProgress(record.Root) {
					if a.smallButton(c, "Resolve merge conflicts").Clicked() {
						a.showEnv = false
						a.openMergeConflicts(s, record.Root, record.Branch)
					}
				}
				ui.Row(c).FillWidth().Gap(5).Children(func() {
					if a.smallButton(c, "Merge into Local").Clicked() {
						a.showEnv = false
						a.confirmDestructive("Merge worktree?", "Merge "+record.Branch+" into the local branch. The local working tree must be clean.", "Merge", func() {
							if err := a.host.mergeWorktree(a, s); err != nil {
								a.pendingToast = "Merge: " + err.Error()
							}
						})
					}
					if a.smallButton(c, "Remove worktree").Clicked() {
						a.showEnv = false
						a.confirmDestructive("Remove worktree?", "Switch this session back to Local, delete "+record.Path+" and the branch "+record.Branch+". Uncommitted worktree changes are discarded.", "Remove worktree", func() {
							if err := a.host.removeWorktree(a, s); err != nil {
								a.pendingToast = "Worktree: " + err.Error()
							}
						})
					}
				})
				ui.Text(c, record.Path).Font("monospace").FontSize(9).TextColor(p.text4).SingleLine()
			}
		}
	})
}

func (a *app) modelPopover(c *ui.Context, s *session) {
	p := a.pal()
	panel := ui.Column(c).Width(360).Padding(6)
	panel.Children(func() {
		head := ui.Row(c).Height(26).Padding(0, 8).AlignItems(ui.Center)
		head.Children(func() {
			ui.Text(c, "MODEL").Font("monospace").FontSize(9).TextColor(p.text4).LetterSpacing(0.7).Grow(1)
			ui.Text(c, formatTokens(s.Context.Limit)+" context").Font("monospace").FontSize(9).TextColor(p.text4)
		})
		searchRow := ui.Row(c).FillWidth().Height(34).Padding(0, 8, 0, 8).Gap(7).AlignItems(ui.Center)
		searchRow.Children(func() {
			a.icon(c, "search", 12, p.text4)
			ui.TextInputBase(c, &a.modelQuery).FillWidth().Height(26).Padding(0, 8).Radius(5).
				Border(1, p.line).Background(p.surface2).FontSize(11).TextColor(p.text).
				Placeholder("Search models…").Label("Search models").AutoFocus()
		})
		query := strings.ToLower(strings.TrimSpace(a.modelQuery))
		shown := 0
		list := ui.Scroll(c).FillWidth().MaxHeight(360)
		list.Children(func() {
			for _, prov := range a.providers {
				provider := prov
				matches := make([]model, 0, len(provider.Models))
				for _, mdl := range provider.Models {
					if query == "" || strings.Contains(strings.ToLower(mdl.Name+" "+mdl.ID+" "+provider.Name+" "+provider.ID), query) {
						matches = append(matches, mdl)
					}
				}
				if len(matches) == 0 {
					continue
				}
				shown += len(matches)
				ui.Row(c).Height(20).Padding(0, 8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, strings.ToUpper(provider.Name)).Font("monospace").FontSize(9).TextColor(p.text4).LetterSpacing(0.5)
				})
				for _, m := range matches {
					mdl := m
					id := provider.ID + "/" + mdl.ID
					row := ui.ButtonBase(c).FillWidth().Height(38).Padding(6, 8).Gap(8).Radius(5).
						Justify(ui.Start).Label(mdl.Name)
					if s.Model == id {
						row.Background(p.accentSoft)
					} else if row.Hovered() {
						row.Background(p.surface2)
					}
					if row.Clicked() {
						if err := a.setSessionModel(s, id); err != nil {
							a.pendingToast = "Model: " + err.Error()
						} else {
							a.showModel = false
							a.pendingToast = "Model: " + mdl.Name
						}
					}
					row.Children(func() {
						a.icon(c, "sparkles", 13, chooser(s.Model == id, p.accent2, p.text4))
						ui.Column(c).Grow(1).Gap(1).Children(func() {
							ui.Text(c, mdl.Name).FontSize(12).TextColor(p.text2)
							ui.Textf(c, "%s · %s out", formatTokens(mdl.Context), formatTokens(mdl.MaxOut)).
								Font("monospace").FontSize(10).TextColor(p.text4)
						})
						if s.Model == id {
							a.icon(c, "check", 12, p.accent)
						}
					})
				}
			}
			if shown == 0 {
				ui.Column(c).FillWidth().Padding(18, 8).Gap(2).Children(func() {
					ui.Text(c, "No models match").FontSize(12).TextColor(p.text3)
					ui.Text(c, "Try a provider or model name.").FontSize(10).TextColor(p.text4)
				})
			}
		})
		ui.Box(c).Height(1).FillWidth().Background(p.line).Margin(4, 0)
		ui.Row(c).Height(26).Padding(0, 8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "THINKING").Font("monospace").FontSize(9).TextColor(p.text4).LetterSpacing(0.7).Grow(1)
		})
		ui.Row(c).Padding(0, 6, 4, 6).Gap(4).Wrap().Children(func() {
			for _, level := range a.thinkingLevelOptions(s) {
				l := level
				b := ui.ButtonBase(c).Height(26).Padding(0, 9).Radius(5).Label(l).
					Background(p.surface2).Border(1, p.line)
				if s.Thinking == l {
					b.Background(p.accentSoft).BorderColor(p.accent.Alpha(0.3))
				} else if b.Hovered() {
					b.Background(p.surface3)
				}
				if b.Clicked() {
					a.setSessionThinking(s, l)
				}
				b.Children(func() {
					color := p.text3
					if s.Thinking == l {
						color = p.accent
					}
					ui.Text(c, strings.ToUpper(l)).Font("monospace").FontSize(10).TextColor(color)
				})
			}
		})
	})
}
