package installsource

import (
	"os"
	"path/filepath"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/ext/pluginpkg"
)

func TestRemovingAPluginReclaimsItsSupersededCopies(t *testing.T) {
	home := testenv.TempDir(t)
	dir := pluginpkg.PluginsDir(home)
	mk := func(name string) string {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	canonical := mk("kit")
	older := mk(".kit.staging-111")
	active := mk(".kit.staging-222")
	other := mk(".kit.staging-x.staging-333")
	if err := pluginpkg.Upsert(home, pluginpkg.InstalledPlugin{Name: "kit.staging-x", Root: pluginpkg.RelativeRoot(home, other)}); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(active); err != nil {
		t.Fatal(err)
	}
	CleanupPluginDirs(home, "kit")
	for _, gone := range []string{canonical, older} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Fatalf("%s survived the removal: %v", filepath.Base(gone), err)
		}
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("another plugin's directory was removed: %v", err)
	}
}

func TestUpdateReclaimsSupersededCopiesKeepsActiveRoot(t *testing.T) {
	home := testenv.TempDir(t)
	dir := pluginpkg.PluginsDir(home)
	mk := func(name string) string {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	canonical := mk("kit")
	olderA := mk(".kit.staging-111")
	olderB := mk(".kit.staging-222")
	active := mk(".kit.staging-333")
	other := mk(".kit.staging-x.staging-444")
	if err := pluginpkg.Upsert(home, pluginpkg.InstalledPlugin{Name: "kit", Root: pluginpkg.RelativeRoot(home, active)}); err != nil {
		t.Fatal(err)
	}
	if err := pluginpkg.Upsert(home, pluginpkg.InstalledPlugin{Name: "kit.staging-x", Root: pluginpkg.RelativeRoot(home, other)}); err != nil {
		t.Fatal(err)
	}
	reclaimSupersededPluginCopies(home, dir, "kit")
	for _, gone := range []string{canonical, olderA, olderB} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Fatalf("%s survived the update: %v", filepath.Base(gone), err)
		}
	}
	for _, kept := range []string{active, other} {
		if _, err := os.Stat(kept); err != nil {
			t.Fatalf("%s was removed: %v", filepath.Base(kept), err)
		}
	}
}

func TestCleanupPluginDirsRemovesCanonicalAndStagingCopies(t *testing.T) {
	home := testenv.TempDir(t)
	dir := pluginpkg.PluginsDir(home)
	mk := func(name string) string {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	canonical := mk("kit")
	staging := mk(".kit.staging-111")
	probe := mk(".kit.staging-222.reclaim-probe")
	other := mk(".kit-extra.staging-333")
	// No registration at all: uninstall has already dropped the pointer.
	CleanupPluginDirs(home, "kit")
	for _, gone := range []string{canonical, staging, probe} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Fatalf("%s survived cleanup: %v", filepath.Base(gone), err)
		}
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("similarly prefixed plugin was removed: %v", err)
	}
}

func TestUpdateReclaimsLeftoverProbeCopies(t *testing.T) {
	home := testenv.TempDir(t)
	dir := pluginpkg.PluginsDir(home)
	mk := func(name string) string {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	active := mk(".kit.staging-333")
	if err := pluginpkg.Upsert(home, pluginpkg.InstalledPlugin{Name: "kit", Root: pluginpkg.RelativeRoot(home, active)}); err != nil {
		t.Fatal(err)
	}
	leftovers := []string{
		mk("kit.reclaim-probe"),
		mk(".kit.staging-111.reclaim-probe"),
		mk(".kit.staging-222.reclaim-probe.reclaim-probe"),
	}
	reclaimSupersededPluginCopies(home, dir, "kit")
	for _, gone := range leftovers {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Fatalf("%s survived the reclamation: %v", filepath.Base(gone), err)
		}
	}
	if _, err := os.Stat(active); err != nil {
		t.Fatalf("active root was removed: %v", err)
	}
}
