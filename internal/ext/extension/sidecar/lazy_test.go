package sidecar

import (
	"path/filepath"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/ext/extension/protocol"
	"reasonix/internal/ext/pluginpkg"
)

func TestToolOnlyRuntimeIsDeferredWithoutCopyingPackage(t *testing.T) {
	p := pluginpkg.InstalledPackage{}
	p.Installed.Name = "lazy-tools"
	p.Package.Root = "/nonexistent-package-not-read-at-selection"
	p.Package.Manifest.Runtime = &pluginpkg.RuntimeSpec{
		Command: "/must-not-start",
		Tools:   []pluginpkg.RuntimeTool{{Name: "echo"}},
	}
	m, _, err := StartLivePackages(t.Context(), testenv.TempDir(t), []pluginpkg.InstalledPackage{p}, protocol.SessionContext{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if len(m.Clients()) != 0 || len(m.DeferredPackages()) != 1 || len(m.privateRoots) != 0 {
		t.Fatal("tool-only package was launched, copied or omitted")
	}
}

// The shipped TAPD package is the shape this deferral exists for: it declares a
// workbench page and its cards must appear without starting its process.
// Reading the real manifest pins the predicate to the shipped package rather
// than to a hand-written fixture that could drift from it.
func TestShippedPagePluginIsDeferred(t *testing.T) {
	pkg, _, err := pluginpkg.ParseDir(filepath.Join("..", "..", "..", "..", "plugs", "tapd"))
	if err != nil {
		t.Fatalf("ParseDir: %v", err)
	}
	if pkg.Manifest.Runtime == nil {
		t.Fatal("the tapd package declares no runtime")
	}
	p := pluginpkg.InstalledPackage{Installed: pluginpkg.InstalledPlugin{Name: pkg.Manifest.Name}, Package: pkg}
	if !deferOnDemand(p) {
		t.Fatal("the shipped tapd runtime is not deferrable; opening its page would still start it at boot")
	}
	if len(webSurfacePages(pkg.Manifest.Runtime)) == 0 {
		t.Fatal("the shipped tapd runtime declares no workbench page to list")
	}
}
