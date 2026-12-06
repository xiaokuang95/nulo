package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/xiaokuang95/nulo/sdk"
)

type managedNativePlugin struct {
	Path           string `json:"path"`
	Scope          string `json:"scope"`
	CWD            string `json:"cwd,omitempty"`
	Enabled        bool   `json:"enabled,omitempty"`
	PendingRemoval bool   `json:"pendingRemoval,omitempty"`
}

type nativePluginItem struct {
	sdk.PluginInfo
	Target         string
	Managed        bool
	Loaded         bool
	PendingRemoval bool
}

func pluginPathWithin(root, path string) bool {
	rel, err := filepath.Rel(projectPathKey(root), projectPathKey(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func nativeManagedRoot(agentDir, cwd, scope string) string {
	if scope == "project" {
		return filepath.Join(cwd, ".nulo", "plugins", ".desktop-managed")
	}
	return filepath.Join(agentDir, "plugins", ".desktop-managed")
}

func (h *desktopHost) managedPluginRoot(record managedNativePlugin) (string, error) {
	if record.Scope != "user" && record.Scope != "project" || record.Path == "" {
		return "", errors.New("invalid managed plugin record")
	}
	if record.Scope == "project" && !filepath.IsAbs(record.CWD) {
		return "", errors.New("managed project plugin needs an absolute workspace")
	}
	root := nativeManagedRoot(h.agentDir, record.CWD, record.Scope)
	if projectPathKey(filepath.Dir(record.Path)) != projectPathKey(root) || filepath.Base(record.Path) == "." {
		return "", errors.New("managed plugin path is outside its installation folder")
	}
	return root, nil
}

func (h *desktopHost) nativePluginOptions(cwd string) sdk.CreateAgentSessionServicesOptions {
	trusted := h.projectTrusted(cwd)
	opt := sdk.CreateAgentSessionServicesOptions{CWD: cwd, AgentDir: h.agentDir, ProjectTrusted: trusted}
	h.mu.Lock()
	defer h.mu.Unlock()
	for path, disabled := range h.disabledPlugins {
		if disabled {
			opt.DisabledPluginPaths = append(opt.DisabledPluginPaths, path)
		}
	}
	for _, record := range h.managedPlugins {
		if _, err := h.managedPluginRoot(record); err != nil || record.PendingRemoval {
			continue
		}
		if record.Scope == "project" && (!trusted || projectPathKey(record.CWD) != projectPathKey(cwd)) {
			continue
		}
		if record.Enabled {
			if err := validateNativePluginBundle(record.Path); err != nil {
				continue
			}
		}
		opt.PluginPaths = append(opt.PluginPaths, record.Path)
		if !record.Enabled {
			opt.DisabledPluginPaths = append(opt.DisabledPluginPaths, record.Path)
		}
	}
	sort.Strings(opt.PluginPaths)
	sort.Strings(opt.DisabledPluginPaths)
	return opt
}

func (h *desktopHost) nativePluginSnapshot() ([]managedNativePlugin, map[string]bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	managed := append([]managedNativePlugin(nil), h.managedPlugins...)
	disabled := make(map[string]bool, len(h.disabledPlugins))
	for path, off := range h.disabledPlugins {
		disabled[path] = off
	}
	return managed, disabled
}

func (h *desktopHost) setNativePluginState(managed []managedNativePlugin, disabled map[string]bool) {
	h.mu.Lock()
	h.managedPlugins, h.disabledPlugins = managed, disabled
	h.mu.Unlock()
}

func (a *app) refreshNativePlugins(s *session) {
	if a.host == nil || s == nil || !s.Real {
		return
	}
	h := a.host
	infos, diagnostics := sdk.ListPlugins(h.nativePluginOptions(s.CWD))
	managed, _ := h.nativePluginSnapshot()
	loaded := map[string]sdk.PluginInfo{}
	h.mu.Lock()
	svcs := h.services[filepath.Clean(s.CWD)]
	h.mu.Unlock()
	if svcs != nil {
		for _, info := range svcs.LoadedPlugins() {
			loaded[projectPathKey(info.Path)] = info
		}
	}
	s.NativePlugins = nil
	seenBundles := map[string]bool{}
	for _, info := range infos {
		item := nativePluginItem{PluginInfo: info, Target: info.Path}
		if live, ok := loaded[projectPathKey(info.Path)]; ok {
			item.Loaded = true
			item.Name, item.Version, item.Description = live.Name, live.Version, live.Description
		}
		for _, record := range managed {
			if _, err := h.managedPluginRoot(record); err == nil && pluginPathWithin(record.Path, info.Path) {
				item.Target, item.Managed, item.PendingRemoval = record.Path, true, record.PendingRemoval
				seenBundles[projectPathKey(record.Path)] = true
				break
			}
		}
		if item.Name == "" {
			item.Name = filepath.Base(item.Path)
		}
		s.NativePlugins = append(s.NativePlugins, item)
	}
	for _, record := range managed {
		if record.Scope == "project" && projectPathKey(record.CWD) != projectPathKey(s.CWD) || seenBundles[projectPathKey(record.Path)] {
			continue
		}
		if _, err := h.managedPluginRoot(record); err != nil {
			diagnostics = append(diagnostics, sdk.PluginDiagnostic{Path: record.Path, Message: err.Error()})
			continue
		}
		if record.Enabled {
			if err := validateNativePluginBundle(record.Path); err != nil {
				diagnostics = append(diagnostics, sdk.PluginDiagnostic{Path: record.Path, Message: err.Error()})
			}
		}
		s.NativePlugins = append(s.NativePlugins, nativePluginItem{
			PluginInfo: sdk.PluginInfo{Path: record.Path, Name: filepath.Base(record.Path), Scope: record.Scope, Disabled: !record.Enabled || record.PendingRemoval || record.Scope == "project" && !h.sessionTrusted(s)},
			Target: record.Path, Managed: true, PendingRemoval: record.PendingRemoval,
		})
	}
	s.NativePluginDiags = nil
	for _, diagnostic := range diagnostics {
		s.NativePluginDiags = append(s.NativePluginDiags, diagnostic.Error())
	}
	sort.SliceStable(s.NativePlugins, func(i, j int) bool {
		return strings.ToLower(s.NativePlugins[i].Name)+s.NativePlugins[i].Path < strings.ToLower(s.NativePlugins[j].Name)+s.NativePlugins[j].Path
	})
	s.NativePluginsListed = true
}

func (a *app) importNativePlugin(s *session, source, scope string) error {
	if a.host == nil || s == nil || !s.Real {
		return errors.New("local SDK session is unavailable")
	}
	if scope != "user" && scope != "project" {
		return errors.New("choose User or Project")
	}
	if scope == "project" && !a.host.sessionTrusted(s) {
		return errors.New("trust the project before importing a project plugin")
	}
	if err := a.host.validateConfigReload(a); err != nil {
		return err
	}
	root := nativeManagedRoot(a.host.agentDir, s.CWD, scope)
	bundle, err := copyNativePluginBundle(source, root)
	if err != nil {
		return err
	}
	managed, disabled := a.host.nativePluginSnapshot()
	previous := append([]managedNativePlugin(nil), managed...)
	record := managedNativePlugin{Path: bundle, Scope: scope}
	if scope == "project" {
		record.CWD = s.CWD
	}
	managed = append(managed, record)
	a.host.setNativePluginState(managed, disabled)
	if err := a.host.savePreferences(a); err != nil {
		a.host.setNativePluginState(previous, disabled)
		return errors.Join(err, removeNativePluginBundle(root, bundle))
	}
	a.refreshNativePlugins(s)
	return nil
}

func (a *app) setNativePluginEnabled(s *session, target string, enabled bool) error {
	if a.host == nil || s == nil || !s.Real {
		return errors.New("local SDK session is unavailable")
	}
	if err := a.host.validateConfigReload(a); err != nil {
		return err
	}
	a.refreshNativePlugins(s)
	var found *nativePluginItem
	for _, item := range s.NativePlugins {
		if projectPathKey(item.Target) == projectPathKey(target) {
			copy := item
			found = &copy
			break
		}
	}
	if found == nil || found.PendingRemoval {
		return errors.New("plugin is unavailable or pending removal")
	}
	if found.Scope == "project" && !a.host.sessionTrusted(s) {
		return errors.New("trust the project before changing project plugins")
	}
	oldManaged, oldDisabled := a.host.nativePluginSnapshot()
	managed, disabled := a.host.nativePluginSnapshot()
	if found.Managed {
		if enabled {
			if err := validateNativePluginBundle(found.Target); err != nil {
				return err
			}
		}
		for index := range managed {
			if projectPathKey(managed[index].Path) == projectPathKey(found.Target) {
				managed[index].Enabled = enabled
			}
		}
	} else if enabled {
		delete(disabled, projectPathKey(target))
	} else {
		disabled[projectPathKey(target)] = true
	}
	a.host.setNativePluginState(managed, disabled)
	if err := a.host.savePreferences(a); err != nil {
		a.host.setNativePluginState(oldManaged, oldDisabled)
		a.refreshNativePlugins(s)
		return err
	}
	err := a.host.reloadAfterConfig(a)
	if err == nil && enabled {
		err = a.verifyNativePluginLoaded(s, target)
	}
	if err != nil {
		a.host.setNativePluginState(oldManaged, oldDisabled)
		restoreErr := a.host.savePreferences(a)
		reloadErr := a.host.reloadAfterConfig(a)
		a.refreshNativePlugins(s)
		return errors.Join(err, restoreErr, reloadErr)
	}
	a.refreshNativePlugins(s)
	return nil
}

func (a *app) verifyNativePluginLoaded(s *session, target string) error {
	svcs, err := a.host.servicesFor(s.CWD)
	if err != nil {
		return err
	}
	loaded := map[string]bool{}
	for _, info := range svcs.LoadedPlugins() {
		loaded[projectPathKey(info.Path)] = true
	}
	infos, diagnostics := sdk.ListPlugins(a.host.nativePluginOptions(s.CWD))
	count := 0
	for _, info := range infos {
		if !pluginPathWithin(target, info.Path) {
			continue
		}
		count++
		if !loaded[projectPathKey(info.Path)] {
			for _, diag := range svcs.PluginDiagnostics() {
				if pluginPathWithin(target, diag.Path) {
					return fmt.Errorf("plugin failed to load: %s", diag.Error())
				}
			}
			return fmt.Errorf("plugin was not loaded: %s", info.Path)
		}
	}
	if count == 0 {
		return fmt.Errorf("no loadable plugin found: %v", diagnostics)
	}
	return nil
}

func (a *app) uninstallNativePlugin(s *session, target string) (bool, error) {
	if a.host == nil || s == nil || !s.Real {
		return false, errors.New("local SDK session is unavailable")
	}
	if err := a.host.validateConfigReload(a); err != nil {
		return false, err
	}
	managed, disabled := a.host.nativePluginSnapshot()
	index := -1
	for i, record := range managed {
		if projectPathKey(record.Path) == projectPathKey(target) {
			index = i
			break
		}
	}
	if index < 0 {
		return false, errors.New("only plugins imported by this app can be uninstalled")
	}
	record := managed[index]
	root, err := a.host.managedPluginRoot(record)
	if err != nil {
		return false, err
	}
	if record.Scope == "project" && (!a.host.sessionTrusted(s) || projectPathKey(record.CWD) != projectPathKey(s.CWD)) {
		return false, errors.New("open and trust the owning project first")
	}
	if record.Enabled {
		if err := a.setNativePluginEnabled(s, target, false); err != nil {
			return false, err
		}
		managed, disabled = a.host.nativePluginSnapshot()
	}
	previous := append([]managedNativePlugin(nil), managed...)
	managed[index].Enabled, managed[index].PendingRemoval = false, true
	a.host.setNativePluginState(managed, disabled)
	if err := a.host.savePreferences(a); err != nil {
		a.host.setNativePluginState(previous, disabled)
		return false, err
	}
	if err := removeNativePluginBundle(root, target); err != nil && !errors.Is(err, os.ErrNotExist) {
		a.refreshNativePlugins(s)
		return true, fmt.Errorf("removal saved for next launch: %w", err)
	}
	managed = append(managed[:index:index], managed[index+1:]...)
	a.host.setNativePluginState(managed, disabled)
	if err := a.host.savePreferences(a); err != nil {
		a.host.setNativePluginState(previous, disabled)
		a.host.mu.Lock()
		a.host.managedPlugins[index].PendingRemoval, a.host.managedPlugins[index].Enabled = true, false
		a.host.mu.Unlock()
		a.refreshNativePlugins(s)
		return true, err
	}
	a.refreshNativePlugins(s)
	return false, nil
}

func (h *desktopHost) cleanupPendingPlugins(a *app) error {
	var kept []managedNativePlugin
	var errs []error
	changed := false
	for _, record := range h.managedPlugins {
		if !record.PendingRemoval {
			kept = append(kept, record)
			continue
		}
		root, err := h.managedPluginRoot(record)
		if err == nil {
			err = removeNativePluginBundle(root, record.Path)
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
			kept = append(kept, record)
		} else {
			changed = true
		}
	}
	if changed {
		h.managedPlugins = kept
		if err := h.savePreferences(a); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (a *app) pickNativePlugin(s *session, scope string, directory bool) {
	if a.win == nil || a.host == nil {
		return
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "Import plugin", ButtonLabel: "Import", Directory: directory})
	if err != nil {
		a.pendingToast = "Plugins: " + err.Error()
		return
	}
	if len(paths) == 0 {
		return
	}
	if err := a.importNativePlugin(s, paths[0], scope); err != nil {
		a.pendingToast = "Plugins: " + err.Error()
		return
	}
	a.pendingToast = "Plugin imported · enable it to load its code"
}

func (a *app) settingsNativePlugins(c *ui.Context, s *session) {
	p := a.pal()
	a.settingsGroup(c, "Native & protocol plugins", func() {
		if s == nil {
			return
		}
		if !s.NativePluginsListed {
			a.refreshNativePlugins(s)
		}
		a.settingRow(c, "Local plugins", "Imports stay off until enabled. Native libraries fully unload after restarting the app.", func() {
			b := a.smallButton(c, "Import plugin…")
			b.Menu(func(m *ui.Menu) {
				for _, scope := range []string{"user", "project"} {
					for _, folder := range []bool{false, true} {
						label := scope + chooser(folder, " bundle folder…", " library or manifest…")
						if m.Item(label).Disabled(scope == "project" && !a.host.sessionTrusted(s)).Chosen() {
							a.pickNativePlugin(s, scope, folder)
						}
					}
				}
			})
			if a.smallButton(c, "Refresh plugins").Clicked() {
				if err := a.reloadConfig("Plugins reloaded"); err != nil {
					a.pendingToast = "Plugins: " + err.Error()
				}
				a.refreshNativePlugins(s)
			}
		})
		if len(s.NativePlugins) == 0 {
			a.settingRow(c, "No local plugins installed", "Import a library or self-contained plugin.json bundle.", nil)
		}
		for _, item := range s.NativePlugins {
			plugin := item
			status := "Not loaded"
			if plugin.Disabled {
				status = "Off"
			} else if plugin.Loaded {
				status = "Loaded"
			}
			if plugin.PendingRemoval {
				status = "Removal pending · restart"
			}
			a.settingRow(c, plugin.Name, plugin.Scope+" · "+plugin.Kind+" · "+plugin.Path, func() {
				ui.Text(c, status).FontSize(10).TextColor(chooser(plugin.Loaded && !plugin.Disabled, p.accent2, p.text4)).SingleLine()
				if !plugin.PendingRemoval {
					if a.smallButton(c, chooser(plugin.Disabled, "Enable", "Disable")).Disabled(plugin.Scope == "project" && !a.host.sessionTrusted(s)).Clicked() {
						if err := a.setNativePluginEnabled(s, plugin.Target, plugin.Disabled); err != nil {
							a.pendingToast = "Plugins: " + err.Error()
						} else {
							a.pendingToast = chooser(plugin.Disabled, "Plugin enabled", "Plugin disabled · restart to fully unload native libraries")
						}
					}
				}
				if plugin.Managed && a.dangerButton(c, "Uninstall "+plugin.Name).Clicked() {
					a.confirmDestructive("Uninstall plugin?", "Remove the imported copy at "+plugin.Target+". Your original files are retained. Locked libraries will be removed on next launch.", "Uninstall", func() {
						pending, err := a.uninstallNativePlugin(s, plugin.Target)
						if err != nil {
							a.pendingToast = "Plugins: " + err.Error()
						} else {
							a.pendingToast = chooser(pending, "Plugin removal pending · restart", "Plugin uninstalled")
						}
					})
				}
			})
		}
		seen := map[string]bool{}
		for _, diagnostic := range append(append([]string(nil), s.PluginDiags...), s.NativePluginDiags...) {
			if !seen[diagnostic] {
				seen[diagnostic] = true
				a.settingRow(c, "Plugin diagnostic", diagnostic, nil)
			}
		}
	})
}
