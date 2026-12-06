package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"

	"github.com/xiaokuang95/nulo/sdk"
)

const (
	nativePluginBundleMaxBytes = int64(256 << 20)
	nativePluginBundleMaxFiles = 4096
	nativePluginBundleMarker   = ".desktop-plugin"
	nativePluginBundleOwner    = "nulo desktop plugin bundle v1\n"
)

func copyNativePluginBundle(source, managedRoot string) (bundlePath string, err error) {
	if source == "" || managedRoot == "" {
		return "", errors.New("plugin source and managed root are required")
	}
	source, err = filepath.Abs(source)
	if err != nil {
		return "", err
	}
	managedRoot, err = filepath.Abs(managedRoot)
	if err != nil {
		return "", err
	}
	parent, err := openNativePluginDirectory(filepath.Dir(source), false)
	if err != nil {
		return "", err
	}
	defer parent.Close()
	name := filepath.Base(source)
	info, err := parent.Lstat(name)
	if err != nil {
		return "", err
	}
	if err := nativePluginSafeInfo(info); err != nil {
		return "", fmt.Errorf("plugin source: %w", err)
	}
	src := parent
	singleFile := ""
	switch {
	case info.IsDir():
		src, err = nativePluginChildDirectory(parent, name, false)
		if err != nil {
			return "", err
		}
		defer src.Close()
	case strings.EqualFold(name, "plugin.json"):
		name = filepath.Base(filepath.Dir(source))
	case nativePluginLibrary(name):
		singleFile = name
		name = strings.TrimSuffix(name, filepath.Ext(name))
	default:
		return "", errors.New("select a .dll, .so, .dylib, plugin.json, or folder containing plugin.json")
	}
	if singleFile == "" {
		manifest, err := nativePluginOpenRegular(src, "plugin.json")
		if err != nil {
			return "", fmt.Errorf("bundle must contain plugin.json: %w", err)
		}
		manifest.Close()
		rel, err := filepath.Rel(src.Name(), managedRoot)
		if err != nil || filepath.IsLocal(rel) {
			return "", errors.New("managed root cannot be inside the source bundle")
		}
	}
	name = nativePluginBundleName(name)
	managed, err := openNativePluginDirectory(managedRoot, true)
	if err != nil {
		return "", err
	}
	defer managed.Close()
	if _, err := managed.Lstat(name); !errors.Is(err, os.ErrNotExist) {
		if err == nil {
			err = errors.New("destination already exists")
		}
		return "", fmt.Errorf("plugin bundle %s: %w", name, err)
	}
	var token [12]byte
	if _, err := rand.Read(token[:]); err != nil {
		return "", err
	}
	stageName := fmt.Sprintf(".import-%x", token)
	if err := managed.Mkdir(stageName, 0o700); err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, managed.RemoveAll(stageName))
		}
	}()
	stage, err := nativePluginChildDirectory(managed, stageName, false)
	if err != nil {
		return "", err
	}
	defer stage.Close()
	budget := &nativePluginBundleBudget{}
	if singleFile != "" {
		err = nativePluginCopyFile(src, stage, singleFile, budget)
	} else {
		err = nativePluginWalkBundle(src, stage, "", budget, false, nil)
	}
	if err != nil {
		return "", err
	}
	marker, err := stage.OpenFile(nativePluginBundleMarker, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	_, writeErr := io.WriteString(marker, nativePluginBundleOwner)
	if err := errors.Join(writeErr, marker.Close()); err != nil {
		return "", err
	}
	if err := validateNativePluginBundle(stage.Name()); err != nil {
		return "", err
	}
	if err := stage.Close(); err != nil {
		return "", err
	}
	if _, err := managed.Lstat(name); !errors.Is(err, os.ErrNotExist) {
		if err == nil {
			err = errors.New("destination already exists")
		}
		return "", fmt.Errorf("plugin bundle %s: %w", name, err)
	}
	if err := managed.Rename(stageName, name); err != nil {
		return "", err
	}
	return filepath.Join(managedRoot, name), nil
}

func validateNativePluginBundle(bundlePath string) error {
	root, err := openNativePluginDirectory(bundlePath, false)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := nativePluginCheckOwner(root); err != nil {
		return err
	}
	var manifests []string
	if err := nativePluginWalkBundle(root, nil, "", &nativePluginBundleBudget{}, true, &manifests); err != nil {
		return err
	}
	for _, path := range manifests {
		if err := nativePluginValidateManifest(root, path); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	canonical, err := filepath.EvalSymlinks(root.Name())
	if err != nil {
		return err
	}
	infos, diagnostics := sdk.ListPlugins(sdk.CreateAgentSessionServicesOptions{
		CWD: canonical, AgentDir: canonical, PluginPaths: []string{canonical},
		SettingsManager: sdk.NewInMemorySettingsManager(sdk.Settings{}),
	})
	if len(diagnostics) > 0 {
		return fmt.Errorf("plugin discovery: %s", diagnostics[0].Error())
	}
	if len(infos) == 0 {
		return errors.New("bundle contains no plugin sources")
	}
	for _, info := range infos {
		rel, err := filepath.Rel(canonical, info.Path)
		if err != nil || !filepath.IsLocal(rel) {
			return errors.New("discovered plugin source escapes the bundle")
		}
		if err := nativePluginCheckReference(root, ".", rel, false); err != nil {
			return fmt.Errorf("plugin source: %w", err)
		}
	}
	return nil
}

func removeNativePluginBundle(managedRoot, bundlePath string) error {
	if managedRoot == "" || bundlePath == "" {
		return errors.New("managed root and bundle path are required")
	}
	managedRoot, err := filepath.Abs(managedRoot)
	if err != nil {
		return err
	}
	bundlePath, err = filepath.Abs(bundlePath)
	if err != nil {
		return err
	}
	name, err := filepath.Rel(managedRoot, bundlePath)
	if err != nil || name == "." || !filepath.IsLocal(name) || strings.ContainsAny(name, `/\`) {
		return errors.New("only an immediate child of the managed root can be removed")
	}
	managed, err := openNativePluginDirectory(managedRoot, false)
	if err != nil {
		return err
	}
	defer managed.Close()
	bundle, err := nativePluginChildDirectory(managed, name, false)
	if err != nil {
		return err
	}
	defer bundle.Close()
	if err := nativePluginCheckOwner(bundle); err != nil {
		return err
	}
	if err := nativePluginWalkBundle(bundle, nil, "", &nativePluginBundleBudget{}, true, nil); err != nil {
		return err
	}
	listing, err := bundle.Open(".")
	if err != nil {
		return err
	}
	for {
		entries, readErr := listing.ReadDir(64)
		for _, entry := range entries {
			if entry.Name() != nativePluginBundleMarker {
				if err := bundle.RemoveAll(entry.Name()); err != nil {
					listing.Close()
					return err
				}
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			listing.Close()
			return readErr
		}
	}
	if err := listing.Close(); err != nil {
		return err
	}
	if err := bundle.Remove(nativePluginBundleMarker); err != nil {
		return err
	}
	if err := bundle.Close(); err != nil {
		return err
	}
	if err := managed.Remove(name); err != nil {
		// Preserve ownership when a directory lock requires cleanup at restart.
		remaining, openErr := nativePluginChildDirectory(managed, name, false)
		if openErr == nil {
			marker, markerErr := remaining.OpenFile(nativePluginBundleMarker, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
			if markerErr == nil {
				_, markerErr = io.WriteString(marker, nativePluginBundleOwner)
				markerErr = errors.Join(markerErr, marker.Close())
			}
			remaining.Close()
			openErr = markerErr
		}
		return errors.Join(err, openErr)
	}
	return nil
}

func nativePluginCheckOwner(bundle *os.Root) error {
	marker, err := nativePluginOpenRegular(bundle, nativePluginBundleMarker)
	if err != nil {
		return fmt.Errorf("bundle is not desktop-owned: %w", err)
	}
	data, readErr := io.ReadAll(io.LimitReader(marker, int64(len(nativePluginBundleOwner)+1)))
	if err := errors.Join(readErr, marker.Close()); err != nil {
		return err
	}
	if string(data) != nativePluginBundleOwner {
		return errors.New("bundle has an invalid desktop ownership marker")
	}
	return nil
}

// Open each ancestor through its parent handle; never follow a checked path
// again with an unconfined open. SameFile rejects replacements while opening.
func openNativePluginDirectory(path string, create bool) (*os.Root, error) {
	if path == "" {
		return nil, errors.New("directory path is required")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	volume := filepath.VolumeName(abs)
	anchor := volume + string(filepath.Separator)
	root, err := os.OpenRoot(anchor)
	if err != nil {
		return nil, err
	}
	anchorInfo, err := root.Stat(".")
	if err == nil {
		err = nativePluginSafeInfo(anchorInfo)
	}
	if err != nil {
		root.Close()
		return nil, err
	}
	for _, part := range strings.FieldsFunc(strings.TrimPrefix(abs, volume), func(c rune) bool { return c == '/' || c == '\\' }) {
		child, err := nativePluginChildDirectory(root, part, create)
		root.Close()
		if err != nil {
			return nil, err
		}
		root = child
	}
	return root, nil
}

func nativePluginSafeInfo(info os.FileInfo) error {
	if kind := info.Mode() & os.ModeType; kind != 0 && kind != os.ModeDir {
		return fmt.Errorf("symlinks, reparse points and special files are not allowed: %s", info.Name())
	}
	if runtime.GOOS == "windows" {
		// Sys exposes Win32FileAttributeData; reflection keeps this file portable.
		value := reflect.ValueOf(info.Sys())
		if value.Kind() == reflect.Pointer && !value.IsNil() {
			value = value.Elem()
		}
		if value.Kind() != reflect.Struct {
			return errors.New("cannot inspect Windows file attributes")
		}
		attributes := value.FieldByName("FileAttributes")
		if !attributes.IsValid() || attributes.Kind() != reflect.Uint32 {
			return errors.New("cannot inspect Windows reparse attributes")
		}
		if attributes.Uint()&0x400 != 0 {
			return fmt.Errorf("Windows reparse points are not allowed: %s", info.Name())
		}
	}
	return nil
}

func nativePluginChildDirectory(parent *os.Root, name string, create bool) (*os.Root, error) {
	info, err := parent.Lstat(name)
	if errors.Is(err, os.ErrNotExist) && create {
		if err := parent.Mkdir(name, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		info, err = parent.Lstat(name)
	}
	if err != nil {
		return nil, err
	}
	if err := nativePluginSafeInfo(info); err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("not a directory: %s", name)
	}
	child, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	opened, err := child.Stat(".")
	if err == nil {
		err = nativePluginSafeInfo(opened)
	}
	if err == nil && !os.SameFile(info, opened) {
		err = fmt.Errorf("directory changed while opening: %s", name)
	}
	if err != nil {
		child.Close()
		return nil, err
	}
	return child, nil
}

func nativePluginOpenRegular(root *os.Root, name string) (*os.File, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if err := nativePluginSafeInfo(info); err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file: %s", name)
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	if err == nil {
		err = nativePluginSafeInfo(opened)
	}
	if err == nil && (!opened.Mode().IsRegular() || !os.SameFile(info, opened)) {
		err = fmt.Errorf("file changed while opening: %s", name)
	}
	if err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

type nativePluginBundleBudget struct {
	bytes int64
	files int
	dirs  int
}

func (b *nativePluginBundleBudget) add(size int64) error {
	if b.files >= nativePluginBundleMaxFiles {
		return errors.New("plugin bundle exceeds 4096 files")
	}
	if size < 0 || size > nativePluginBundleMaxBytes-b.bytes {
		return errors.New("plugin bundle exceeds 256 MiB")
	}
	b.files++
	b.bytes += size
	return nil
}

func nativePluginWalkBundle(src, dst *os.Root, prefix string, budget *nativePluginBundleBudget, allowMarker bool, manifests *[]string) error {
	if strings.Count(prefix, string(filepath.Separator)) >= 64 {
		return errors.New("plugin bundle exceeds 64 directory levels")
	}
	dir, err := src.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	for {
		entries, readErr := dir.ReadDir(64)
		for _, entry := range entries {
			name := entry.Name()
			if strings.EqualFold(name, nativePluginBundleMarker) {
				if !allowMarker || prefix != "" {
					return errors.New("source contains reserved .desktop-plugin ownership marker")
				}
				file, err := nativePluginOpenRegular(src, name)
				if err != nil {
					return err
				}
				file.Close()
				continue
			}
			info, err := src.Lstat(name)
			if err != nil {
				return err
			}
			if err := nativePluginSafeInfo(info); err != nil {
				return err
			}
			if info.IsDir() {
				budget.dirs++
				if budget.dirs > nativePluginBundleMaxFiles {
					return errors.New("plugin bundle exceeds 4096 directories")
				}
				child, err := nativePluginChildDirectory(src, name, false)
				if err != nil {
					return err
				}
				var target *os.Root
				if dst != nil {
					target, err = nativePluginChildDirectory(dst, name, true)
				}
				if err == nil {
					err = nativePluginWalkBundle(child, target, filepath.Join(prefix, name), budget, allowMarker, manifests)
				}
				child.Close()
				if target != nil {
					target.Close()
				}
				if err != nil {
					return err
				}
			} else {
				if err := nativePluginCopyFile(src, dst, name, budget); err != nil {
					return err
				}
				if manifests != nil && strings.EqualFold(name, "plugin.json") {
					*manifests = append(*manifests, filepath.Join(prefix, name))
				}
			}
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}

func nativePluginCopyFile(src, dst *os.Root, name string, budget *nativePluginBundleBudget) error {
	file, err := nativePluginOpenRegular(src, name)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if err := budget.add(info.Size()); err != nil {
		return err
	}
	if dst == nil {
		return nil
	}
	copy, err := dst.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(copy, io.LimitReader(file, info.Size()+1))
	if copyErr == nil && n != info.Size() {
		copyErr = errors.New("source file changed size while copying")
	}
	if copyErr == nil {
		copyErr = copy.Chmod(info.Mode().Perm())
	}
	return errors.Join(copyErr, copy.Close())
}

func nativePluginBundleName(base string) string {
	var name strings.Builder
	for _, char := range strings.ToLower(base) {
		if char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || char == '_' || char == '-' {
			name.WriteRune(char)
		} else if name.Len() > 0 && !strings.HasSuffix(name.String(), "-") {
			name.WriteByte('-')
		}
		if name.Len() >= 80 {
			break
		}
	}
	return "plugin-" + strings.Trim(name.String(), "-_")
}

func nativePluginLibrary(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".dll", ".so", ".dylib":
		return true
	}
	return false
}

type nativePluginBundleManifest struct {
	Library   string            `json:"library"`
	Platforms map[string]string `json:"platforms"`
	Command   string            `json:"command"`
	Args      []string          `json:"args"`
	CWD       string            `json:"cwd"`
	Env       map[string]string `json:"env"`
}

func nativePluginValidateManifest(root *os.Root, path string) error {
	file, err := nativePluginOpenRegular(root, path)
	if err != nil {
		return err
	}
	defer file.Close()
	var manifest *nativePluginBundleManifest
	decoder := json.NewDecoder(file)
	if err := decoder.Decode(&manifest); err != nil {
		return err
	}
	if manifest == nil {
		return errors.New("plugin manifest must be an object")
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("plugin manifest contains trailing data")
	}
	base := filepath.Dir(path)
	libraries := []string{manifest.Library}
	for _, library := range manifest.Platforms {
		if library == "" {
			return errors.New("platform library reference is empty")
		}
		libraries = append(libraries, library)
	}
	for _, library := range libraries {
		if library != "" {
			if !nativePluginLibrary(library) {
				return fmt.Errorf("not a shared library: %s", library)
			}
			if err := nativePluginCheckReference(root, base, library, false); err != nil {
				return err
			}
		}
	}
	cwd := base
	if manifest.CWD != "" {
		if err := nativePluginCheckReference(root, base, manifest.CWD, true); err != nil {
			return err
		}
		cwd = filepath.Join(base, filepath.FromSlash(strings.ReplaceAll(manifest.CWD, `\`, "/")))
	}
	if manifest.Command != "" {
		if _, err := nativePluginLocalReference(manifest.Command); err != nil {
			return fmt.Errorf("plugin command: %w", err)
		}
		if strings.ContainsAny(manifest.Command, `/\`) || strings.HasPrefix(manifest.Command, ".") {
			if err := nativePluginCheckReference(root, base, manifest.Command, false); err != nil {
				return err
			}
		}
	}
	for _, arg := range manifest.Args {
		if strings.HasPrefix(arg, "-") {
			if _, value, ok := strings.Cut(arg, "="); ok {
				arg = value
			} else {
				continue
			}
		}
		if strings.ContainsAny(arg, `/\`) || filepath.Ext(arg) != "" {
			if err := nativePluginCheckReference(root, cwd, arg, false); err != nil {
				return fmt.Errorf("plugin argument: %w", err)
			}
		}
	}
	return nil
}

func nativePluginLocalReference(reference string) (string, error) {
	normalized := strings.ReplaceAll(reference, `\`, "/")
	if normalized == "" || strings.ContainsAny(normalized, ":\x00") || strings.HasPrefix(normalized, "/") {
		return "", fmt.Errorf("reference must be a local relative path: %q", reference)
	}
	for _, part := range strings.Split(normalized, "/") {
		if part == ".." {
			return "", fmt.Errorf("reference contains traversal: %q", reference)
		}
	}
	path := filepath.FromSlash(normalized)
	if !filepath.IsLocal(path) {
		return "", fmt.Errorf("reference escapes the bundle: %q", reference)
	}
	return path, nil
}

func nativePluginCheckReference(root *os.Root, base, reference string, directory bool) error {
	local, err := nativePluginLocalReference(reference)
	if err != nil {
		return err
	}
	path := filepath.Join(base, local)
	parent, err := root.OpenRoot(".")
	if err != nil {
		return err
	}
	for _, part := range strings.Split(filepath.Dir(path), string(filepath.Separator)) {
		if part == "." {
			continue
		}
		child, err := nativePluginChildDirectory(parent, part, false)
		parent.Close()
		if err != nil {
			return err
		}
		parent = child
	}
	defer parent.Close()
	if directory {
		dir, err := nativePluginChildDirectory(parent, filepath.Base(path), false)
		if err != nil {
			return err
		}
		return dir.Close()
	}
	file, err := nativePluginOpenRegular(parent, filepath.Base(path))
	if err != nil {
		return err
	}
	return file.Close()
}
