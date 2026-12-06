package main

import (
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func nativePluginBundleTestFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o700); err != nil {
		t.Fatal(err)
	}
}

func nativePluginBundleTestSource(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "Demo Bundle")
	nativePluginBundleTestFile(t, filepath.Join(dir, "plugin.json"), `{"name":"demo","apiVersion":1,"library":"demo.dll"}`)
	nativePluginBundleTestFile(t, filepath.Join(dir, "demo.dll"), "invalid library: loading this must never be attempted")
	return dir
}

func nativePluginBundleTestEmpty(t *testing.T, root string) {
	t.Helper()
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("staging or destination leaked: %v", entries)
	}
}

func TestNativePluginBundleImport(t *testing.T) {
	for _, kind := range []string{"library", "manifest", "directory"} {
		t.Run(kind, func(t *testing.T) {
			source := nativePluginBundleTestSource(t)
			selected := source
			switch kind {
			case "library":
				selected = filepath.Join(source, "demo.dll")
			case "manifest":
				selected = filepath.Join(source, "plugin.json")
			}
			managed := filepath.Join(t.TempDir(), "plugins", ".desktop-managed")
			bundle, err := copyNativePluginBundle(selected, managed)
			if err != nil {
				t.Fatal(err)
			}
			if filepath.Dir(bundle) != managed || strings.HasPrefix(filepath.Base(bundle), ".") || strings.ContainsAny(filepath.Base(bundle), " ") {
				t.Fatalf("invalid published name: %s", bundle)
			}
			if err := validateNativePluginBundle(bundle); err != nil {
				t.Fatal(err)
			}
			for _, path := range []string{filepath.Join(source, "demo.dll"), filepath.Join(bundle, "demo.dll")} {
				data, err := os.ReadFile(path)
				if err != nil || !strings.Contains(string(data), "invalid library") {
					t.Fatalf("source/copy changed at %s: %q %v", path, data, err)
				}
			}
			if runtime.GOOS != "windows" {
				info, err := os.Stat(filepath.Join(bundle, "demo.dll"))
				if err != nil || info.Mode().Perm() != 0o700 {
					t.Fatalf("executable mode not preserved: %v %v", info, err)
				}
			}
			owner, err := os.ReadFile(filepath.Join(bundle, nativePluginBundleMarker))
			if err != nil || string(owner) != nativePluginBundleOwner {
				t.Fatalf("ownership marker = %q %v", owner, err)
			}
			if err := removeNativePluginBundle(managed, bundle); err != nil {
				t.Fatal(err)
			}
			nativePluginBundleTestEmpty(t, managed)
			if _, err := os.Stat(filepath.Join(source, "demo.dll")); err != nil {
				t.Fatalf("source removed: %v", err)
			}
		})
	}
}

func TestNativePluginBundleImportDoesNotExecuteOrReadSettings(t *testing.T) {
	source := filepath.Join(t.TempDir(), "protocol")
	nativePluginBundleTestFile(t, filepath.Join(source, "plugin.json"), `{"name":"protocol","protocol":"stdio","command":"node","args":["./main.js"],"env":{"BUNDLE_TEST":"yes"}}`)
	nativePluginBundleTestFile(t, filepath.Join(source, "main.js"), `require('fs').writeFileSync('executed', 'bad'); throw new Error('do not run');`)
	// An authored settings file must not influence SDK validation of this bundle.
	nativePluginBundleTestFile(t, filepath.Join(source, "settings.json"), `{"extensions":["/must-not-be-read/plugin.json"]}`)
	managed := filepath.Join(t.TempDir(), ".desktop-managed")
	bundle, err := copyNativePluginBundle(source, managed)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(source, "executed"), filepath.Join(bundle, "executed")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("plugin executed: %s: %v", path, err)
		}
	}
}

func TestNativePluginBundleManifestReferences(t *testing.T) {
	cases := []struct {
		name     string
		manifest map[string]any
		valid    bool
	}{
		{"library", map[string]any{"library": "demo.dll"}, true},
		{"all platforms local", map[string]any{"library": "demo.dll", "platforms": map[string]string{"windows": "demo.dll", "linux": "other.so"}}, true},
		{"library traversal", map[string]any{"library": "../demo.dll"}, false},
		{"library windows traversal", map[string]any{"library": `..\demo.dll`}, false},
		{"library absolute", map[string]any{"library": "/demo.dll"}, false},
		{"library drive", map[string]any{"library": `C:\demo.dll`}, false},
		{"library drive relative", map[string]any{"library": "C:demo.dll"}, false},
		{"library UNC", map[string]any{"library": `\\server\share\demo.dll`}, false},
		{"library missing", map[string]any{"library": "missing.dll"}, false},
		{"platform missing on another OS", map[string]any{"library": "demo.dll", "platforms": map[string]string{"other-os": "missing.so"}}, false},
		{"platform traversal", map[string]any{"library": "demo.dll", "platforms": map[string]string{"other-os": "../other.so"}}, false},
		{"platform absolute", map[string]any{"library": "demo.dll", "platforms": map[string]string{"other-os": "/other.so"}}, false},
		{"platform empty", map[string]any{"library": "demo.dll", "platforms": map[string]string{"other-os": ""}}, false},
		{"cwd local", map[string]any{"library": "demo.dll", "cwd": "data"}, true},
		{"cwd root", map[string]any{"library": "demo.dll", "cwd": "."}, true},
		{"cwd traversal", map[string]any{"library": "demo.dll", "cwd": "../outside"}, false},
		{"cwd absolute", map[string]any{"library": "demo.dll", "cwd": "/outside"}, false},
		{"cwd missing", map[string]any{"library": "demo.dll", "cwd": "missing"}, false},
		{"cwd regular file", map[string]any{"library": "demo.dll", "cwd": "demo.dll"}, false},
		{"bare runtime", map[string]any{"protocol": "stdio", "command": "python", "args": []string{"main.py"}}, true},
		{"local command", map[string]any{"protocol": "stdio", "command": "./runner"}, true},
		{"missing local command", map[string]any{"protocol": "stdio", "command": "./missing"}, false},
		{"absolute command", map[string]any{"protocol": "stdio", "command": "/bin/sh"}, false},
		{"drive command", map[string]any{"protocol": "stdio", "command": `C:\runner.exe`}, false},
		{"escaping command", map[string]any{"protocol": "stdio", "command": "../runner"}, false},
		{"argument traversal", map[string]any{"protocol": "stdio", "command": "node", "args": []string{"../main.py"}}, false},
		{"argument absolute", map[string]any{"protocol": "stdio", "command": "node", "args": []string{"/main.py"}}, false},
		{"argument missing", map[string]any{"protocol": "stdio", "command": "node", "args": []string{"missing.js"}}, false},
		{"invalid protocol", map[string]any{"protocol": "http", "command": "node"}, false},
		{"invalid SDK API", map[string]any{"library": "demo.dll", "apiVersion": 999}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source := nativePluginBundleTestSource(t)
			data, err := json.Marshal(tc.manifest)
			if err != nil {
				t.Fatal(err)
			}
			nativePluginBundleTestFile(t, filepath.Join(source, "plugin.json"), string(data))
			for _, name := range []string{"other.so", "main.py", "runner", "data/file"} {
				nativePluginBundleTestFile(t, filepath.Join(source, name), "payload")
			}
			managed := filepath.Join(t.TempDir(), ".desktop-managed")
			_, err = copyNativePluginBundle(source, managed)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
			if !tc.valid {
				nativePluginBundleTestEmpty(t, managed)
			}
		})
	}
}

func TestNativePluginBundleRejectsInvalidSources(t *testing.T) {
	for _, body := range []string{"null", "[]", "{}", "not-json", `{"library":"demo.dll"} {}`} {
		t.Run(body, func(t *testing.T) {
			source := nativePluginBundleTestSource(t)
			nativePluginBundleTestFile(t, filepath.Join(source, "plugin.json"), body)
			if body == "{}" {
				// SDK permits an empty manifest when a local library is present.
				if err := os.Remove(filepath.Join(source, "demo.dll")); err != nil {
					t.Fatal(err)
				}
			}
			managed := filepath.Join(t.TempDir(), ".desktop-managed")
			if _, err := copyNativePluginBundle(source, managed); err == nil {
				t.Fatal("invalid manifest accepted")
			}
			nativePluginBundleTestEmpty(t, managed)
		})
	}
	for _, name := range []string{nativePluginBundleMarker, "nested/.DESKTOP-PLUGIN"} {
		t.Run(name, func(t *testing.T) {
			source := nativePluginBundleTestSource(t)
			nativePluginBundleTestFile(t, filepath.Join(source, name), "forged")
			managed := filepath.Join(t.TempDir(), ".desktop-managed")
			if _, err := copyNativePluginBundle(source, managed); err == nil {
				t.Fatal("reserved marker accepted")
			}
			nativePluginBundleTestEmpty(t, managed)
		})
	}
	root := t.TempDir()
	for _, source := range []string{"", root, filepath.Join(root, "missing"), filepath.Join(root, "file.zip")} {
		if strings.HasSuffix(source, ".zip") {
			nativePluginBundleTestFile(t, source, "not an archive")
		}
		if _, err := copyNativePluginBundle(source, filepath.Join(t.TempDir(), "managed")); err == nil {
			t.Fatalf("invalid source accepted: %q", source)
		}
	}
}

func TestNativePluginBundleCollisionAndNestedDestination(t *testing.T) {
	source := nativePluginBundleTestSource(t)
	managed := filepath.Join(t.TempDir(), ".desktop-managed")
	bundle, err := copyNativePluginBundle(source, managed)
	if err != nil {
		t.Fatal(err)
	}
	nativePluginBundleTestFile(t, filepath.Join(bundle, "keep"), "existing")
	if _, err := copyNativePluginBundle(source, managed); err == nil || !strings.Contains(err.Error(), "exists") {
		t.Fatalf("collision was not rejected: %v", err)
	}
	entries, err := os.ReadDir(managed)
	if err != nil || len(entries) != 1 {
		t.Fatalf("collision leaked staging: %v %v", entries, err)
	}
	if data, err := os.ReadFile(filepath.Join(bundle, "keep")); err != nil || string(data) != "existing" {
		t.Fatalf("collision overwrote bundle: %q %v", data, err)
	}
	nested := filepath.Join(source, "managed")
	if _, err := copyNativePluginBundle(source, nested); err == nil {
		t.Fatal("destination inside source accepted")
	}
	if _, err := os.Stat(nested); !os.IsNotExist(err) {
		t.Fatalf("source mutated: %v", err)
	}
}

func TestNativePluginBundleLimits(t *testing.T) {
	for _, tc := range []struct {
		name   string
		budget nativePluginBundleBudget
		size   int64
		valid  bool
	}{
		{"exact bytes", nativePluginBundleBudget{}, nativePluginBundleMaxBytes, true},
		{"over bytes", nativePluginBundleBudget{}, nativePluginBundleMaxBytes + 1, false},
		{"cumulative bytes", nativePluginBundleBudget{bytes: nativePluginBundleMaxBytes}, 1, false},
		{"exact files", nativePluginBundleBudget{files: nativePluginBundleMaxFiles - 1}, 0, true},
		{"over files", nativePluginBundleBudget{files: nativePluginBundleMaxFiles}, 0, false},
		{"negative size", nativePluginBundleBudget{}, -1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.budget.add(tc.size)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
		})
	}
	path := filepath.Join(t.TempDir(), "oversized.dll")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(nativePluginBundleMaxBytes + 1); err != nil {
		file.Close()
		t.Fatal(err)
	}
	file.Close()
	managed := filepath.Join(t.TempDir(), ".desktop-managed")
	if _, err := copyNativePluginBundle(path, managed); err == nil || !strings.Contains(err.Error(), "256 MiB") {
		t.Fatalf("oversized source: %v", err)
	}
	nativePluginBundleTestEmpty(t, managed)
}

func TestNativePluginBundleOwnedOnlyRemove(t *testing.T) {
	managed := filepath.Join(t.TempDir(), ".desktop-managed")
	unowned := filepath.Join(managed, "unowned")
	invalid := filepath.Join(managed, "invalid")
	ownedParent := filepath.Join(managed, "parent")
	nested := filepath.Join(ownedParent, "nested")
	outside := t.TempDir()
	for _, dir := range []string{unowned, invalid, ownedParent, nested, outside} {
		nativePluginBundleTestFile(t, filepath.Join(dir, "keep"), "keep")
	}
	for _, dir := range []string{ownedParent, nested, outside} {
		nativePluginBundleTestFile(t, filepath.Join(dir, nativePluginBundleMarker), nativePluginBundleOwner)
	}
	nativePluginBundleTestFile(t, filepath.Join(invalid, nativePluginBundleMarker), "forged")
	for _, path := range []string{managed, unowned, invalid, nested, outside, ""} {
		if err := removeNativePluginBundle(managed, path); err == nil {
			t.Fatalf("unsafe removal succeeded: %s", path)
		}
	}
	for _, path := range []string{unowned, invalid, nested, outside} {
		if _, err := os.Stat(filepath.Join(path, "keep")); err != nil {
			t.Fatalf("unsafe removal changed %s: %v", path, err)
		}
	}
}

func TestNativePluginBundleRejectsSymlinks(t *testing.T) {
	runNativePluginBundleLinkTests(t, false)
}

func TestNativePluginBundleRejectsJunctions(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows junction test")
	}
	runNativePluginBundleLinkTests(t, true)
}

func runNativePluginBundleLinkTests(t *testing.T, junction bool) {
	t.Helper()
	for _, location := range []string{"source ancestor", "source itself", "inside bundle", "managed ancestor", "owned child", "owned contents"} {
		t.Run(location, func(t *testing.T) {
			source := nativePluginBundleTestSource(t)
			managed := filepath.Join(t.TempDir(), ".desktop-managed")
			link := filepath.Join(t.TempDir(), "link")
			target := source
			if location == "managed ancestor" {
				target = t.TempDir()
			}
			if location == "inside bundle" {
				link = filepath.Join(source, "linked-directory")
				target = t.TempDir()
			}
			if location == "owned child" || location == "owned contents" {
				bundle, err := copyNativePluginBundle(source, managed)
				if err != nil {
					t.Fatal(err)
				}
				if location == "owned child" {
					link, target = filepath.Join(managed, "alias"), bundle
				} else {
					link, target = filepath.Join(bundle, "alias"), t.TempDir()
				}
			}
			if junction {
				if output, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
					t.Skipf("junction unavailable: %v: %s", err, output)
				}
			} else if err := os.Symlink(target, link); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			switch location {
			case "source ancestor":
				source = filepath.Join(link, "plugin.json")
			case "source itself":
				source = link
			case "managed ancestor":
				managed = filepath.Join(link, ".desktop-managed")
			case "owned child":
				if err := validateNativePluginBundle(link); err == nil {
					t.Fatal("linked owned child validated")
				}
				if err := removeNativePluginBundle(managed, link); err == nil {
					t.Fatal("linked owned child removed")
				}
				return
			case "owned contents":
				if err := validateNativePluginBundle(filepath.Dir(link)); err == nil {
					t.Fatal("bundle containing link validated")
				}
				if err := removeNativePluginBundle(managed, filepath.Dir(link)); err == nil {
					t.Fatal("bundle containing link removed")
				}
				return
			}
			if _, err := copyNativePluginBundle(source, managed); err == nil {
				t.Fatal("link accepted")
			}
			if location != "managed ancestor" {
				nativePluginBundleTestEmpty(t, managed)
			}
		})
	}
}

func TestNativePluginBundleValidateTampering(t *testing.T) {
	for _, change := range []string{"missing marker", "altered marker", "escaping manifest", "nested manifest", "missing library", "library symlink"} {
		t.Run(change, func(t *testing.T) {
			source := nativePluginBundleTestSource(t)
			managed := filepath.Join(t.TempDir(), ".desktop-managed")
			bundle, err := copyNativePluginBundle(source, managed)
			if err != nil {
				t.Fatal(err)
			}
			switch change {
			case "missing marker":
				if err := os.Remove(filepath.Join(bundle, nativePluginBundleMarker)); err != nil {
					t.Fatal(err)
				}
			case "altered marker":
				nativePluginBundleTestFile(t, filepath.Join(bundle, nativePluginBundleMarker), "not owned")
			case "escaping manifest":
				nativePluginBundleTestFile(t, filepath.Join(bundle, "plugin.json"), `{"library":"../outside.dll"}`)
			case "nested manifest":
				nativePluginBundleTestFile(t, filepath.Join(bundle, "unused", "plugin.json"), `{"library":"../../outside.dll"}`)
			case "missing library":
				if err := os.Remove(filepath.Join(bundle, "demo.dll")); err != nil {
					t.Fatal(err)
				}
			case "library symlink":
				path := filepath.Join(bundle, "demo.dll")
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(source, "demo.dll"), path); err != nil {
					t.Skipf("file symlinks unavailable: %v", err)
				}
			}
			if err := validateNativePluginBundle(bundle); err == nil {
				t.Fatal("tampered bundle validated")
			}
		})
	}
}

func TestNativePluginBundleLockedRemoval(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows file sharing locks")
	}
	managed := filepath.Join(t.TempDir(), ".desktop-managed")
	bundle, err := copyNativePluginBundle(nativePluginBundleTestSource(t), managed)
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(filepath.Join(bundle, "demo.dll"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := removeNativePluginBundle(managed, bundle); err == nil {
		t.Fatal("locked-file removal falsely reported success")
	}
	if _, err := os.Stat(filepath.Join(bundle, "demo.dll")); err != nil {
		t.Fatalf("locked file disappeared: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if err := removeNativePluginBundle(managed, bundle); err != nil {
		t.Fatalf("retry after unlocking failed: %v", err)
	}
}

func TestNativePluginBundleRejectsSpecialFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix socket fixture")
	}
	source := nativePluginBundleTestSource(t)
	listener, err := net.Listen("unix", filepath.Join(source, "socket"))
	if err != nil {
		t.Skipf("Unix socket unavailable: %v", err)
	}
	defer listener.Close()
	managed := filepath.Join(t.TempDir(), ".desktop-managed")
	if _, err := copyNativePluginBundle(source, managed); err == nil {
		t.Fatal("special file accepted")
	}
	nativePluginBundleTestEmpty(t, managed)
}
