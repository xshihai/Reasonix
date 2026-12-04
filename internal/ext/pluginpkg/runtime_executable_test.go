package pluginpkg

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"reasonix/internal/base/testenv"
)

func writeExecutableFixture(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(p), err)
	}
	if err := os.WriteFile(p, []byte("fixture"), 0o755); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}

func TestResolveRuntimeExecutablePrefersThePathAsWritten(t *testing.T) {
	root := testenv.TempDir(t)
	exact := filepath.Join(root, "bin", "tapd")
	writeExecutableFixture(t, exact)
	if got := ResolveRuntimeExecutable(exact); got != exact {
		t.Fatalf("ResolveRuntimeExecutable(%q) = %q, want the exact path", exact, got)
	}
}

// A manifest writes one command for every platform; the build decides whether
// the file on disk carries the executable suffix. Windows must still find it.
func TestResolveRuntimeExecutableUsesPlatformSuffix(t *testing.T) {
	root := testenv.TempDir(t)
	stem := filepath.Join(root, "bin", "tapd")
	suffixed := stem + ".exe"
	writeExecutableFixture(t, suffixed)

	got := ResolveRuntimeExecutable(stem)
	if runtime.GOOS == "windows" {
		if got != suffixed {
			t.Fatalf("ResolveRuntimeExecutable(%q) = %q, want %q", stem, got, suffixed)
		}
		return
	}
	// POSIX starts a program by its exact name; no suffix is invented for it.
	if got != stem {
		t.Fatalf("ResolveRuntimeExecutable(%q) = %q, want the command unchanged", stem, got)
	}
}

func TestResolveRuntimeExecutableKeepsMissingCommand(t *testing.T) {
	root := testenv.TempDir(t)
	stem := filepath.Join(root, "bin", "absent")
	if got := ResolveRuntimeExecutable(stem); got != stem {
		t.Fatalf("ResolveRuntimeExecutable(%q) = %q, want the command unchanged", stem, got)
	}
}

func TestResolveRuntimeExecutableIgnoresDirectories(t *testing.T) {
	root := testenv.TempDir(t)
	stem := filepath.Join(root, "bin", "tapd")
	if err := os.MkdirAll(stem, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", stem, err)
	}
	suffixed := stem + ".exe"
	writeExecutableFixture(t, suffixed)

	got := ResolveRuntimeExecutable(stem)
	if runtime.GOOS == "windows" {
		if got != suffixed {
			t.Fatalf("ResolveRuntimeExecutable(%q) = %q, want %q", stem, got, suffixed)
		}
		return
	}
	if got != stem {
		t.Fatalf("ResolveRuntimeExecutable(%q) = %q, want the command unchanged", stem, got)
	}
}
