package sdk

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/xiaokuang95/nulo/sdk/internal/plugin"
)

// PluginInfo describes a plugin without executing it. For discovered libraries
// metadata comes from plugin.json, if present. LoadedPlugins uses registration
// metadata instead. Path is canonical and absolute; Kind is library or protocol;
// Scope is user (under AgentDir), project (under CWD/.nulo), or external.
type PluginInfo struct {
	Path        string
	Name        string
	Version     string
	Description string
	Kind        string
	Scope       string
	Disabled    bool
}

// ListPlugins inventories native and protocol plugins without loading libraries,
// starting processes, or creating services or a Registry. Disabled entries remain
// listed, and NoPlugins does not affect inventory. A supplied SettingsManager is
// used as-is; otherwise project settings are read only when ProjectTrusted.
func ListPlugins(opt CreateAgentSessionServicesOptions) ([]PluginInfo, []PluginDiagnostic) {
	var infos []PluginInfo
	var diagnostics []PluginDiagnostic
	discoverPlugins(opt, func(_ plugin.Source, info PluginInfo) {
		infos = append(infos, info)
	}, func(diag PluginDiagnostic) {
		diagnostics = append(diagnostics, diag)
	})
	return infos, diagnostics
}

// LoadedPlugins returns registration metadata in load order without discovering
// or loading anything. The returned slice is independent of the plugin host.
func (s *AgentSessionServices) LoadedPlugins() []PluginInfo {
	if s == nil || s.plugins == nil {
		return nil
	}
	var infos []PluginInfo
	for _, instance := range s.plugins.Instances() {
		reg := instance.Snapshot()
		path := canonicalPluginPath(s.CWD, instance.Path)
		infos = append(infos, PluginInfo{
			Path: path, Name: reg.Name, Version: reg.Version,
			Description: reg.Description, Kind: string(instance.Kind()),
			Scope: pluginScope(path, s.AgentDir, s.CWD),
		})
	}
	return infos
}

func (s *AgentSessionServices) pluginOptions() CreateAgentSessionServicesOptions {
	return CreateAgentSessionServicesOptions{
		CWD: s.CWD, AgentDir: s.AgentDir, ProjectTrusted: s.ProjectTrusted,
		SettingsManager: s.SettingsManager, PluginPaths: s.PluginPaths,
		DisabledPluginPaths: s.DisabledPluginPaths,
	}
}

// Callbacks retain the interleaving of discovery and load diagnostics.
func discoverPlugins(opt CreateAgentSessionServicesOptions, visit func(plugin.Source, PluginInfo), diagnose func(PluginDiagnostic)) {
	if opt.CWD == "" {
		opt.CWD = "."
	}
	if opt.AgentDir == "" {
		opt.AgentDir = DefaultAgentDir()
	}
	if opt.SettingsManager == nil {
		opt.SettingsManager = NewSettingsManagerWithProjectTrust(opt.CWD, opt.AgentDir, opt.ProjectTrusted)
	}
	disabled := canonicalPluginPaths(opt.CWD, opt.DisabledPluginPaths)
	seen := map[string]bool{}
	for _, root := range pluginSourcePaths(opt) {
		sources, err := plugin.Discover(root)
		if err != nil {
			diagnose(PluginDiagnostic{Path: root, Message: err.Error()})
			continue
		}
		for _, source := range sources {
			path := canonicalPluginPath(opt.CWD, source.Path)
			key := pluginPathKey(path)
			if seen[key] {
				continue
			}
			seen[key] = true
			info := PluginInfo{
				Path: path, Name: source.Manifest.Name, Version: source.Manifest.Version,
				Description: source.Manifest.Description, Kind: string(source.Kind),
				Scope: pluginScope(path, opt.AgentDir, opt.CWD),
			}
			for _, root := range disabled {
				if pluginPathContains(root, path) {
					info.Disabled = true
					break
				}
			}
			visit(source, info)
		}
	}
}

func (s *AgentSessionServices) pluginSources() []string {
	return pluginSourcePaths(s.pluginOptions())
}

func pluginSourcePaths(opt CreateAgentSessionServicesOptions) []string {
	var paths []string
	if opt.SettingsManager != nil {
		paths = append(paths, opt.SettingsManager.GetExtensionPaths()...)
	}
	if opt.AgentDir != "" {
		for _, name := range []string{"plugins", "extensions"} {
			if path := filepath.Join(opt.AgentDir, name); pathExists(path) {
				paths = append(paths, path)
			}
		}
	}
	if opt.ProjectTrusted && opt.CWD != "" {
		for _, name := range []string{"plugins", "extensions"} {
			if path := filepath.Join(opt.CWD, ".nulo", name); pathExists(path) {
				paths = append(paths, path)
			}
		}
	}
	paths = append(paths, opt.PluginPaths...)
	seen := map[string]bool{}
	var out []string
	for _, path := range paths {
		if path == "" {
			continue
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(opt.CWD, path)
		}
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
		if !seen[path] {
			seen[path] = true
			out = append(out, path)
		}
	}
	sort.Strings(out)
	return out
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func canonicalPluginPaths(cwd string, paths []string) []string {
	var out []string
	for _, path := range paths {
		if path != "" {
			out = append(out, canonicalPluginPath(cwd, path))
		}
	}
	return out
}

func canonicalPluginPath(cwd, path string) string {
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	path = filepath.Clean(path)
	// Resolve existing ancestors too, so missing manifest targets still match.
	for parent, suffix := path, ""; ; parent = filepath.Dir(parent) {
		if resolved, err := filepath.EvalSymlinks(parent); err == nil {
			return filepath.Join(resolved, suffix)
		}
		if filepath.Dir(parent) == parent {
			return path
		}
		suffix = filepath.Join(filepath.Base(parent), suffix)
	}
}

func pluginPathKey(path string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}

func pluginPathContains(root, path string) bool {
	rel, err := filepath.Rel(pluginPathKey(root), pluginPathKey(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func pluginScope(path, agentDir, cwd string) string {
	if cwd != "" && pluginPathContains(canonicalPluginPath("", filepath.Join(cwd, ".nulo")), path) {
		return "project"
	}
	if agentDir != "" && pluginPathContains(canonicalPluginPath("", agentDir), path) {
		return "user"
	}
	return "external"
}
