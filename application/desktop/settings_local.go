package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/xiaokuang95/nulo/sdk"
)

func (a *app) settingsAgent(c *ui.Context, s *session) {
	p := a.pal()
	a.settingsHeading(c, "Configuration", "Local SDK defaults and configuration files.")
	ui.Row(c).Gap(8).Wrap().Margin(0, 0, 18, 0).Children(func() {
		for _, item := range []settingsNavItem{{"Providers & models", "code", 1}, {"Usage", "layers", 11}, {"About", "info", 5}} {
			if a.smallButton(c, item.label).Clicked() {
				a.selectSettingsTab(item.tab)
			}
		}
	})
	if a.host == nil || s == nil || !s.Real {
		ui.Text(c, "Agent settings require a local SDK session.").FontSize(12).TextColor(p.text4)
		return
	}
	svcs, err := a.host.servicesFor(s.CWD)
	if err != nil {
		a.localSettingsError(c, "Agent settings", err)
		return
	}
	manager := svcs.SettingsManager
	if manager == nil {
		a.localSettingsError(c, "Agent settings", errors.New("SDK settings are unavailable"))
		return
	}
	a.settingsGroup(c, "Run behavior", func() {
		tools := manager.GetDefaultTools()
		label := "Custom tools"
		if tools == nil {
			label = "Default tools"
		} else if len(tools) == 0 {
			label = "No tools"
		} else if len(tools) == 1 && tools[0] == "read" {
			label = "Read files only"
		}
		a.settingRow(c, "Default tools", "Saves global defaults and reloads idle sessions. Trusted project settings take precedence.", func() {
			a.smallButton(c, label).Menu(func(menu *ui.Menu) {
				for _, preset := range []struct {
					label string
					tools []string
				}{{"Default tools", nil}, {"Read files only", []string{"read"}}, {"No tools", []string{}}} {
					if menu.Item(preset.label).Chosen() {
						if err := a.updateAgentSetting(s, func(m *sdk.SettingsManager) error {
							return m.SetDefaultTools(preset.tools)
						}); err != nil {
							a.pendingToast = "Agent settings: " + err.Error()
						} else {
							a.pendingToast = "Default tools saved; SDK sessions reloaded"
						}
					}
				}
			})
		})
		a.settingRow(c, "Default model", s.modelName(), func() {
			a.smallButton(c, "Choose model").Menu(func(menu *ui.Menu) {
				for _, provider := range a.providers {
					for _, model := range provider.Models {
						spec := provider.ID + "/" + model.ID
						if menu.Item(spec).Chosen() {
							if err := a.setDefaultModel(s, spec); err != nil {
								a.pendingToast = "Default model: " + err.Error()
							}
						}
					}
				}
			})
		})
		a.settingRow(c, "Default permission", approvalLabel(s.Approval), func() { a.permissionChoices(c, s) })
		a.settingRow(c, "Default thinking", s.thinkingName(), func() { a.thinkingChoices(c, s) })
	})
	a.settingsGroup(c, "Configuration", func() {
		globalPath := manager.GlobalPath()
		a.settingRow(c, "Global settings", globalPath, func() {
			if a.smallButton(c, "Edit JSON").Clicked() {
				a.openAgentSettingsEditor(s, globalPath)
			}
		})
		if a.host.sessionTrusted(s) {
			projectPath := filepath.Join(sdk.ProjectDir(s.CWD), "settings.json")
			a.settingRow(c, "Trusted project settings", projectPath, func() {
				if a.smallButton(c, "Edit JSON").Clicked() {
					a.openAgentSettingsEditor(s, projectPath)
				}
			})
		} else {
			a.settingRow(c, "Project settings", "Trust this project to read or edit .nulo/settings.json.", nil)
		}
	})
}

func (a *app) updateAgentSetting(s *session, update func(*sdk.SettingsManager) error) error {
	if a.host == nil || s == nil || update == nil {
		return errors.New("SDK host or session is unavailable")
	}
	if err := a.validateLocalSettingsReload(); err != nil {
		return err
	}
	svcs, err := a.host.servicesFor(s.CWD)
	if err != nil {
		return err
	}
	manager := svcs.SettingsManager
	if manager == nil || manager.GlobalPath() == "" {
		return errors.New("global SDK settings file is unavailable")
	}
	path := manager.GlobalPath()
	previous, err := os.ReadFile(path)
	existed := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	updateErr := update(manager)
	if updateErr == nil {
		updateErr = a.reloadAgentSettings(s)
	}
	if updateErr != nil {
		rollbackErr := restoreLocalSettings(path, previous, existed)
		manager.Reload()
		var reloadErr error
		if rollbackErr == nil {
			reloadErr = a.reloadAgentSettings(s)
		}
		return errors.Join(updateErr, wrapLocalError("restore settings", rollbackErr), wrapLocalError("reload restored settings", reloadErr))
	}
	return nil
}

func (a *app) validateLocalSettingsReload() error {
	if a.host == nil {
		return errors.New("SDK host is unavailable")
	}
	if err := a.host.validateConfigReload(a); err != nil {
		return err
	}
	for _, s := range a.sessions {
		if len(a.host.queuedPrompts(s)) > 0 {
			return errors.New("send or remove queued messages before reloading settings")
		}
		if s.Real && !s.Welcome && (s.Path == "" || !fileExists(s.Path)) {
			return errors.New("persist the current session before reloading settings")
		}
	}
	a.host.mu.Lock()
	defer a.host.mu.Unlock()
	for _, engine := range a.host.engines {
		if engine.sending || len(engine.prompts) > 0 {
			return errors.New("stop sending turns and resolve queued messages before reloading settings")
		}
	}
	return nil
}

func (a *app) openAgentSettingsEditor(s *session, path string) {
	if err := a.validateLocalSettingsReload(); err != nil {
		a.pendingToast = "Agent settings: " + err.Error()
		return
	}
	if s == nil || (projectPathKey(path) != projectPathKey(filepath.Join(a.host.agentDir, "settings.json")) &&
		(!a.host.sessionTrusted(s) || projectPathKey(path) != projectPathKey(filepath.Join(sdk.ProjectDir(s.CWD), "settings.json")))) {
		a.pendingToast = "Agent settings: configuration path is not a trusted settings file"
		return
	}
	a.openConfigEditor("Agent settings", path, "Global defaults are overridden by trusted project settings. Saving validates JSON and reloads idle SDK sessions.", func() error {
		if err := a.validateLocalSettingsReload(); err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var object map[string]json.RawMessage
		if err := json.Unmarshal(data, &object); err != nil {
			return err
		}
		if object == nil {
			return errors.New("settings must be a JSON object")
		}
		if err := a.checkAgentSettings(s); err != nil {
			return err
		}
		return a.reloadAgentSettings(s)
	})
}

func (a *app) checkAgentSettings(s *session) error {
	manager := sdk.NewSettingsManagerWithProjectTrust(s.CWD, a.host.agentDir, a.host.sessionTrusted(s))
	var problems []error
	for _, diagnostic := range manager.DrainErrors() {
		problems = append(problems, diagnostic)
	}
	if _, err := manager.GetCompactionSettings(); err != nil {
		problems = append(problems, err)
	}
	_ = manager.GetRetrySettings()
	_ = manager.GetDefaultTools()
	return errors.Join(problems...)
}

func (a *app) reloadAgentSettings(s *session) error {
	if err := a.validateLocalSettingsReload(); err != nil {
		return err
	}
	if err := a.checkAgentSettings(s); err != nil {
		return err
	}
	manager := sdk.NewSettingsManagerWithProjectTrust(s.CWD, a.host.agentDir, a.host.sessionTrusted(s))
	previousModel, previousThinking := a.host.defaultMdl, a.host.thinking
	a.host.defaultMdl = "faux/faux-1"
	if id := manager.GetDefaultModel(); id != "" {
		a.host.defaultMdl = id
		if provider := manager.GetDefaultProvider(); provider != "" {
			a.host.defaultMdl = provider + "/" + id
		}
	}
	a.host.thinking = string(manager.GetDefaultThinkingLevel())
	if a.host.thinking == "" {
		a.host.thinking = "high"
	}
	if err := a.reloadConfig("Agent settings saved; SDK sessions reloaded"); err != nil {
		a.host.defaultMdl, a.host.thinking = previousModel, previousThinking
		return err
	}
	return nil
}

func restoreLocalSettings(path string, previous []byte, existed bool) error {
	if existed {
		return writeConfigFile(path, previous)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (a *app) settingsPersonalization(c *ui.Context, s *session) {
	p := a.pal()
	a.settingsHeading(c, "Personalization", "Instruction files are included with the local session prompt.")
	if a.host == nil || s == nil || !s.Real {
		ui.Text(c, "Personalization files require a local SDK session.").FontSize(12).TextColor(p.text4)
		return
	}
	ui.Text(c, "Within a directory: AGENTS.override.md, AGENTS.md, AGENTS.MD, CLAUDE.md, then CLAUDE.MD.").FontSize(12).TextColor(p.text3)
	ui.Text(c, "Global instructions come first, then ancestors from the Git root to the current directory, up to 16 directories.").FontSize(12).TextColor(p.text3)
	a.settingsGroup(c, "Instruction files", func() {
		for _, filename := range []string{"AGENTS.md", "AGENTS.override.md"} {
			path := filepath.Join(a.host.agentDir, filename)
			title := "User " + filename
			a.settingRow(c, title, path, func() {
				if a.smallButton(c, "Edit").Clicked() {
					a.openInstructionEditor(title, path)
				}
			})
		}
		if a.host.sessionTrusted(s) {
			for _, filename := range []string{"AGENTS.md", "AGENTS.override.md"} {
				path := filepath.Join(s.CWD, filename)
				title := "Project " + filename
				a.settingRow(c, title, path, func() {
					if a.smallButton(c, "Edit").Clicked() {
						a.openInstructionEditor(title, path)
					}
				})
			}
		} else {
			a.settingRow(c, "Project instructions", "Trust this project before editing its instruction files.", nil)
		}
	})
	a.settingsGroup(c, "Context sources", func() {
		if len(s.Context.Entries) == 0 {
			a.settingRow(c, "No listed sources", "No instruction or file sources are recorded for this session.", nil)
		}
		for _, entry := range s.Context.Entries {
			a.settingRow(c, entry.Kind, entry.Path, nil)
		}
	})
}

func (a *app) openInstructionEditor(title, path string) {
	info, err := os.Stat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		a.pendingToast = "Instructions: " + err.Error()
		return
	}
	if err == nil && !info.Mode().IsRegular() {
		a.pendingToast = "Instructions: choose a regular Markdown file"
		return
	}
	empty := errors.Is(err, os.ErrNotExist) || info.Size() == 0
	a.openConfigEditor(title, path, "Markdown instruction file. AGENTS.override.md takes precedence within the same directory; changes apply to future sessions.", nil)
	if a.configOpen && a.configPath == path && empty {
		a.configText = ""
	}
}

func (a *app) settingsGit(c *ui.Context, s *session) {
	a.settingsHeading(c, "Git", "Repository details and local change review.")
	if s == nil || s.CWD == "" {
		a.settingRow(c, "Repository", "No workspace is selected.", nil)
		return
	}
	root, err := gitOutput(s.CWD, "rev-parse", "--show-toplevel")
	if err != nil {
		a.localSettingsError(c, "Git", err)
		return
	}
	branch, err := gitOutput(s.CWD, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		branch, err = gitOutput(s.CWD, "rev-parse", "--short", "HEAD")
		if err != nil {
			a.localSettingsError(c, "Git branch", err)
			return
		}
		branch = []byte("detached HEAD · " + strings.TrimSpace(string(branch)))
	}
	a.settingsGroup(c, "Repository", func() {
		a.settingRow(c, "Root", strings.TrimSpace(string(root)), nil)
		a.settingRow(c, "Branch", strings.TrimSpace(string(branch)), nil)
		a.settingRow(c, "Changes", "Review, stage, and commit this workspace's local changes.", func() {
			if a.smallButton(c, "Open Changes").Clicked() {
				a.openPage("chat")
				a.openDock(0)
			}
		})
	})
}

func (a *app) settingsWorktrees(c *ui.Context, s *session) {
	p := a.pal()
	a.settingsHeading(c, "Worktrees", "Git worktrees recorded for real local sessions.")
	if a.host == nil {
		ui.Text(c, "Worktrees require the local SDK host.").FontSize(12).TextColor(p.text4)
		return
	}
	if s != nil && s.Real {
		a.settingsGroup(c, "This session", func() {
			desc := s.CWD + " · " + s.Branch + " · " + s.Env
			a.settingRow(c, "Environment", desc, func() {
				for _, env := range []string{"Local", "Worktree"} {
					choice := env
					if a.smallButton(c, "Use "+choice).Clicked() && s.Env != choice {
						a.switchEnvironment(s, choice)
					}
				}
			})
		})
	}
	if len(a.host.worktrees) == 0 {
		a.settingRow(c, "No recorded worktrees", "Switch a real Git session to Worktree to create one.", nil)
		return
	}
	ids := make([]string, 0, len(a.host.worktrees))
	for id := range a.host.worktrees {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	a.settingsGroup(c, "Recorded worktrees", func() {
		for _, id := range ids {
			record := a.host.worktrees[id]
			var owner *session
			for _, candidate := range a.sessions {
				if candidate.ID == id {
					owner = candidate
					break
				}
			}
			detail := record.Path + " · " + record.Branch
			if !fileExists(record.Path) {
				detail += " · missing path"
			}
			a.settingRow(c, filepath.Base(record.Path), detail, func() {
				if owner == nil {
					ui.Text(c, "Session unavailable · cleanup pending").FontSize(10).TextColor(p.text4)
				} else {
					if a.smallButton(c, "Switch to worktree").Clicked() && owner.Env != "Worktree" {
						a.switchEnvironment(owner, "Worktree")
					}
					if a.smallButton(c, "Merge").Clicked() {
						a.confirmDestructive("Merge worktree?", "Merge committed changes from "+record.Branch+" into the local branch.", "Merge", func() {
							if err := a.host.mergeWorktree(a, owner); err != nil {
								a.pendingToast = "Worktrees: " + err.Error()
							}
						})
					}
				}
				if a.dangerButton(c, "Remove").Clicked() {
					a.confirmDestructive("Remove worktree?", "Delete "+record.Path+" and branch "+record.Branch+". Uncommitted worktree changes are discarded.", "Remove worktree", func() {
						var err error
						if owner == nil {
							err = a.host.deleteWorktreeFiles(&session{ID: id, BaseCWD: record.Root})
						} else {
							err = a.host.removeWorktree(a, owner)
						}
						if err != nil {
							a.pendingToast = "Worktrees: " + err.Error()
						}
					})
				}
			})
		}
	})
}

func (a *app) settingsHooks(c *ui.Context, s *session) {
	p := a.pal()
	a.settingsHeading(c, "Hooks", "Registered SDK lifecycle callbacks and native plugin event subscriptions.")
	if s == nil || !s.Real {
		ui.Text(c, "Plugin hook status requires a local SDK session.").FontSize(12).TextColor(p.text4)
		return
	}
	engine := (*sessionEngine)(nil)
	if a.host != nil {
		engine = a.host.engine(s)
	}
	a.settingsGroup(c, "Registered hooks", func() {
		if engine == nil || engine.sess == nil {
			a.settingRow(c, "Hook inventory unavailable", "No loaded SDK session is available to inspect.", nil)
		} else if hooks := engine.sess.PluginHookInventory(); len(hooks) == 0 {
			a.settingRow(c, "No registered hooks", "No SDK lifecycle callbacks or native event subscriptions are registered.", nil)
		} else {
			for _, hook := range hooks {
				detail := hook.Source
				if hook.Registrations != 1 {
					detail += fmt.Sprintf(" · %d registrations", hook.Registrations)
				} else {
					detail += " · 1 registration"
				}
				a.settingRow(c, strings.ReplaceAll(hook.Event, "_", " "), detail, nil)
			}
		}
	})
	a.settingsGroup(c, "Native plugins", func() {
		if len(s.PluginNames) == 0 {
			a.settingRow(c, "No native plugins loaded", "No native plugins are loaded for this session.", nil)
		}
		for _, name := range s.PluginNames {
			a.settingRow(c, name, "Loaded for this session.", nil)
		}
		for _, diagnostic := range s.PluginDiags {
			a.settingRow(c, "Plugin diagnostic", diagnostic, nil)
		}
	})
	if a.host != nil && a.smallButton(c, "Open plugins").Clicked() {
		a.openPage("plugins")
	}
}

func (a *app) settingsUsage(c *ui.Context, s *session) {
	p := a.pal()
	a.settingsHeading(c, "Usage", "Token and cost totals reported by the local SDK for this session.")
	if a.host == nil || s == nil || !s.Real {
		ui.Text(c, "Usage is unavailable without a local SDK session.").FontSize(12).TextColor(p.text4)
		return
	}
	engine := a.host.engine(s)
	if engine == nil || engine.sess == nil {
		a.settingRow(c, "Usage", "No loaded SDK session is available.", nil)
		return
	}
	var input, output, cacheRead, cacheWrite, total int
	var cost float64
	messages := 0
	for _, message := range engine.sess.Messages() {
		if message.Role != "assistant" || message.Usage == nil {
			continue
		}
		usage := message.Usage
		messages++
		input += usage.Input
		output += usage.Output
		cacheRead += usage.CacheRead
		cacheWrite += usage.CacheWrite
		total += usage.TotalTokens
		cost += usage.Cost.Total
	}
	if messages == 0 {
		a.settingRow(c, "No usage recorded", "The provider has not supplied usage for this session.", nil)
		return
	}
	a.settingsGroup(c, "Current session", func() {
		a.settingRow(c, "Assistant messages", fmt.Sprint(messages), nil)
		a.settingRow(c, "Total tokens", formatTokens(total), nil)
		a.settingRow(c, "Input / output", formatTokens(input)+" / "+formatTokens(output), nil)
		a.settingRow(c, "Cache read / write", formatTokens(cacheRead)+" / "+formatTokens(cacheWrite), nil)
		a.settingRow(c, "SDK cost", fmt.Sprintf("$%.6f", cost), nil)
	})
	ui.Text(c, "SDK-reported or estimated usage; this is not account billing.").FontSize(10).TextColor(p.text4)
}

func (a *app) settingsData(c *ui.Context, s *session) {
	p := a.pal()
	a.settingsHeading(c, "Device storage", "Local session storage and explicit session export.")
	if a.host == nil {
		ui.Text(c, "Data controls require the local SDK host.").FontSize(12).TextColor(p.text4)
		return
	}
	infos, err := sdk.ListAllSessions(a.host.agentDir)
	if err != nil {
		a.localSettingsError(c, "Session storage", err)
		return
	}
	a.settingsGroup(c, "Stored sessions", func() {
		a.settingRow(c, "Saved sessions", fmt.Sprint(len(infos)), nil)
		a.settingRow(c, "Session directory", sdk.DefaultSessionDir(a.host.agentDir), nil)
		if s != nil && s.Real {
			a.settingRow(c, "Current session", s.Path, func() {
				if a.smallButton(c, "Export JSONL…").Clicked() {
					a.exportSessionDialog(s)
				}
			})
		}
		if a.smallButton(c, "Archived chats").Clicked() {
			a.selectSettingsTab(settingsArchivedChats)
		}
	})
	a.settingsGroup(c, "Local storage paths", func() {
		a.settingRow(c, "Agent data", a.host.agentDir, nil)
		a.settingRow(c, "Desktop preferences", desktopPreferencesPath(a.host.agentDir), nil)
		a.settingRow(c, "Agent settings", filepath.Join(a.host.agentDir, "settings.json"), nil)
		a.settingRow(c, "Worktree index", worktreeIndexPath(a.host.agentDir), nil)
		a.settingRow(c, "Checkpoints", filepath.Join(a.host.agentDir, "desktop-checkpoints"), nil)
	})
}

func (a *app) exportSessionDialog(s *session) {
	if err := a.validateSessionExport(s); err != nil {
		a.pendingToast = "Export: " + err.Error()
		return
	}
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent: a.win, Title: "Export session", ButtonLabel: "Export",
		DefaultPath: filepath.Base(s.Path), Filters: []mygo.FileFilter{{Name: "JSONL session", Extensions: []string{"jsonl"}}},
	})
	if err != nil {
		a.pendingToast = "Export: " + err.Error()
		return
	}
	if path == "" {
		return
	}
	if err := a.validateSessionExport(s); err != nil {
		a.pendingToast = "Export: " + err.Error()
		return
	}
	if err := exportSession(s, path); err != nil {
		a.pendingToast = "Export: " + err.Error()
		return
	}
	a.pendingToast = "Exported session to " + path
}

func (a *app) validateSessionExport(s *session) error {
	if s == nil || !s.Real || s.Welcome || s.Path == "" || !fileExists(s.Path) {
		return errors.New("only a saved local session can be exported")
	}
	if s.Status == "running" || s.Status == "awaiting" {
		return errors.New("stop the active turn before exporting")
	}
	if a.host != nil && len(a.host.queuedPrompts(s)) > 0 {
		return errors.New("send or remove queued messages before exporting")
	}
	if a.host != nil {
		a.host.mu.Lock()
		engine := a.host.engines[s.ID]
		busy := engine != nil && engine.sending
		a.host.mu.Unlock()
		if busy {
			return errors.New("wait for the current turn to finish saving before exporting")
		}
	}
	return nil
}

func exportSession(s *session, path string) error {
	if s == nil || !s.Real || s.Welcome || s.Path == "" {
		return errors.New("only a saved local session can be exported")
	}
	if s.Status == "running" || s.Status == "awaiting" {
		return errors.New("stop the active turn before exporting")
	}
	source, err := filepath.Abs(s.Path)
	if err != nil {
		return err
	}
	destination, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if projectPathKey(source) == projectPathKey(destination) {
		return errors.New("export destination is the source session")
	}
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("session file is not a complete saved session")
	}
	if _, err := os.Stat(destination); err == nil {
		return errors.New("export destination already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(destination), ".nulo-session-export-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := copySessionExport(tmp, in); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// Linking publishes the complete snapshot atomically and fails if the target exists.
	if err := os.Link(tmpPath, destination); err != nil {
		return err
	}
	return nil
}

func copySessionExport(destination io.Writer, source io.Reader) error {
	reader := bufio.NewReader(source)
	seenHeader := false
	for line := 1; ; line++ {
		data, readErr := reader.ReadBytes('\n')
		if len(strings.TrimSpace(string(data))) > 0 {
			var record struct {
				Type string `json:"type"`
			}
			if err := json.Unmarshal(data, &record); err != nil {
				return fmt.Errorf("invalid session record on line %d: %w", line, err)
			}
			if record.Type == "" {
				return fmt.Errorf("session record on line %d has no type", line)
			}
			if !seenHeader && record.Type != "session" {
				return errors.New("saved session header is missing")
			}
			seenHeader = true
		}
		if _, err := destination.Write(data); err != nil {
			return err
		}
		if errors.Is(readErr, io.EOF) {
			if !seenHeader {
				return errors.New("saved session is empty")
			}
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}

func (a *app) localSettingsError(c *ui.Context, area string, err error) {
	p := a.pal()
	text := area + ": " + err.Error()
	a.pendingToast = text
	ui.Text(c, text).FontSize(11).TextColor(p.bad)
}

func wrapLocalError(action string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", action, err)
}
