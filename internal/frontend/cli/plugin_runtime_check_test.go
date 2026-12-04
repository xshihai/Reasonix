package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/ext/pluginpkg"
)

// The install gate resolves a runtime command exactly the way the launcher
// does, so a manifest naming bin/tapd passes where the platform build wrote
// bin/tapd.exe — and still fails when nothing was built at all.
func TestCheckRuntimeCommandResolvesPlatformSuffix(t *testing.T) {
	root := testenv.TempDir(t)
	stem := filepath.Join(root, "bin", "tapd")
	built := stem
	if runtime.GOOS == "windows" {
		built = stem + ".exe"
	}
	if err := os.MkdirAll(filepath.Dir(built), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(built, []byte("fixture"), 0o755); err != nil {
		t.Fatalf("write %s: %v", built, err)
	}

	rt := &pluginpkg.RuntimeSpec{Command: "${REASONIX_PLUGIN_ROOT}/bin/tapd"}
	if err := checkRuntimeCommand(rt, root); err != nil {
		t.Fatalf("checkRuntimeCommand: %v", err)
	}
}

func TestCheckRuntimeCommandReportsMissingBinary(t *testing.T) {
	root := testenv.TempDir(t)
	rt := &pluginpkg.RuntimeSpec{Command: "${REASONIX_PLUGIN_ROOT}/bin/tapd"}
	err := checkRuntimeCommand(rt, root)
	if err == nil {
		t.Fatal("checkRuntimeCommand accepted a command with no binary behind it")
	}
	if want := filepath.Join(root, "bin", "tapd"); !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want it to name %s", err, want)
	}
}
