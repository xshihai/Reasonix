package installsource

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"reasonix/internal/ext/pluginpkg"
)

// siblingPublication is true where a directory held open by another process
// cannot be renamed, so a replacement is published beside the old tree.
var siblingPublication = runtime.GOOS == "windows"

func installPluginCopy(pkg pluginpkg.Package, sourceRoot, target string, replace bool, approvedRoot, expected string) (string, func(), error) {
	if !replace || !siblingPublication {
		if err := installCopiedPlugin(pkg, sourceRoot, target, replace, approvedRoot, expected); err != nil {
			return "", nil, err
		}
		if replace {
			return target, func() {}, nil
		}
		return target, func() { _ = os.RemoveAll(target) }, nil
	}
	// A sibling keeps the old tree intact through content validation and pointer
	// publication, including Windows watches that deny ancestor renames.
	root, err := stagePluginCopy(pkg, sourceRoot, target, approvedRoot, expected)
	if err != nil {
		return "", nil, err
	}
	return root, func() { _ = os.RemoveAll(root) }, nil
}

func stagePluginCopy(pkg pluginpkg.Package, sourceRoot, target, approvedRoot string, expected ...string) (string, error) {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}
	staging, err := os.MkdirTemp(filepath.Dir(target), "."+filepath.Base(target)+".staging-")
	if err != nil {
		return "", err
	}
	complete := false
	defer func() {
		if !complete {
			_ = os.RemoveAll(staging)
		}
	}()
	if err := copyDir(sourceRoot, staging, tarballTotalLimit, approvedRoot); err != nil {
		return "", err
	}
	// Copying a symlink must not silently remove approved capabilities.
	if err := verifyCopiedCapabilities(pkg, staging); err != nil {
		return "", err
	}
	if len(expected) != 0 {
		if err := verifyPluginDigest(staging, expected[0]); err != nil {
			return "", err
		}
	}
	if err := os.Chmod(staging, 0o755); err != nil {
		return "", err
	}
	if err := syncPluginCopy(staging); err != nil {
		return "", err
	}
	complete = true
	return staging, nil
}

func syncPluginCopy(root string) error {
	var dirs []string
	if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			dirs = append(dirs, path)
			return nil
		}
		f, err := os.OpenFile(path, os.O_RDWR, 0)
		if err != nil {
			return err
		}
		syncErr := f.Sync()
		closeErr := f.Close()
		if syncErr != nil {
			return syncErr
		}
		return closeErr
	}); err != nil {
		return err
	}
	// Directory fsync is unsupported on Windows; the registry remains the sole
	// restart authority even when directory-entry durability is unavailable.
	for _, dir := range slices.Backward(dirs) {
		if f, err := os.Open(dir); err == nil {
			_ = f.Sync()
			_ = f.Close()
		}
	}
	return nil
}

// supersededPluginCopies returns the plugin's canonical install dir and any
// ".name.staging-*" sibling that the registry no longer points at. A directory
// the registry still points at is never returned: another plugin's name may
// share the prefix.
func supersededPluginCopies(reasonixHome, pluginsDir, name string) []string {
	entries, err := os.ReadDir(pluginsDir)
	if err != nil {
		return nil
	}
	inUse := map[string]bool{}
	if st, err := pluginpkg.LoadState(reasonixHome); err == nil {
		for _, p := range st.Plugins {
			inUse[filepath.Clean(pluginpkg.ResolveRoot(reasonixHome, p.Root))] = true
		}
	}
	prefix := "." + name + ".staging-"
	var copies []string
	for _, entry := range entries {
		path := filepath.Join(pluginsDir, entry.Name())
		if !entry.IsDir() || inUse[filepath.Clean(path)] {
			continue
		}
		// A probe left behind by an interrupted reclamation is still ours to
		// reclaim; strip the suffix before matching it against the plugin's
		// canonical name and staging prefix.
		base := strings.TrimSuffix(entry.Name(), reclaimProbeSuffix)
		if base == name || strings.HasPrefix(base, prefix) {
			copies = append(copies, path)
		}
	}
	return copies
}

const reclaimProbeSuffix = ".reclaim-probe"

// reclaimSupersededPluginCopies runs after a successful update and keeps the
// accumulation of staging copies bounded. On Windows it first probes each tree
// with a rename: a watcher or sidecar holding the tree denies the rename even
// though FILE_SHARE_DELETE permits an unlink. Such a tree must survive — the
// sibling publication exists precisely so a watched directory is never
// disturbed — so it is left for the next update or for uninstall. An idle tree
// is renamed to a private name and removed from there.
func reclaimSupersededPluginCopies(reasonixHome, pluginsDir, name string) {
	for _, path := range supersededPluginCopies(reasonixHome, pluginsDir, name) {
		// An already-renamed probe has passed the occupancy check; probing it
		// again could rename it to ".reclaim-probe.reclaim-probe" forever.
		if siblingPublication && !strings.HasSuffix(path, reclaimProbeSuffix) {
			probe := path + reclaimProbeSuffix
			if err := os.Rename(path, probe); err != nil {
				continue
			}
			path = probe
		}
		_ = os.RemoveAll(path)
	}
}

