package pluginpkg

import (
	"os"
	"runtime"
	"strings"
	"testing"

	"reasonix/internal/base/testenv"
)

func TestSecretsRoundTripAndEnvironment(t *testing.T) {
	home := testenv.TempDir(t)
	if err := SetSecret(home, "pm-tapd", "TAPD_TOKEN", "tok-1"); err != nil {
		t.Fatal(err)
	}
	if err := SetSecret(home, "pm-tapd", "TAPD_WORKSPACE", "ws-9"); err != nil {
		t.Fatal(err)
	}
	values, err := LoadSecrets(home, "pm-tapd")
	if err != nil {
		t.Fatal(err)
	}
	if len(values) != 2 || values["TAPD_TOKEN"] != "tok-1" {
		t.Fatalf("secrets = %+v", values)
	}
	env := values.Env()
	if len(env) != 2 || env[0] != "REASONIX_SECRET_TAPD_TOKEN=tok-1" || env[1] != "REASONIX_SECRET_TAPD_WORKSPACE=ws-9" {
		t.Fatalf("env = %v, want sorted REASONIX_SECRET_ entries", env)
	}
	// A sibling plugin must not see these keys.
	other, err := LoadSecrets(home, "other")
	if err != nil || len(other) != 0 {
		t.Fatalf("other = %+v, %v", other, err)
	}
}

func TestSecretsFileIsOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX mode bits are not reported on Windows")
	}
	home := testenv.TempDir(t)
	if err := SetSecret(home, "pm-tapd", "TOKEN", "v"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(SecretsPath(home, "pm-tapd"))
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("mode = %o, want 600", perm)
	}
}

func TestSecretsHoldTheDocumentedLimits(t *testing.T) {
	home := testenv.TempDir(t)
	for i := 0; i < MaxSecretKeys; i++ {
		if err := SetSecret(home, "p", "KEY"+string(rune('A'+i)), "v"); err != nil {
			t.Fatalf("key %d: %v", i, err)
		}
	}
	if err := SetSecret(home, "p", "ONE_TOO_MANY", "v"); err == nil || !strings.Contains(err.Error(), "already holds") {
		t.Fatalf("17th key err = %v", err)
	}
	// Overwriting an existing key is not a new slot.
	if err := SetSecret(home, "p", "KEYA", "v2"); err != nil {
		t.Fatalf("overwrite: %v", err)
	}
	if err := SetSecret(home, "q", "BIG", strings.Repeat("x", MaxSecretBytes+1)); err == nil || !strings.Contains(err.Error(), "over the") {
		t.Fatalf("oversized value err = %v", err)
	}
	if err := SetSecret(home, "q", "lower", "v"); err == nil || !strings.Contains(err.Error(), "must match") {
		t.Fatalf("lowercase key err = %v", err)
	}
	if err := SetSecret(home, "q", "EMPTY", "  "); err == nil || !strings.Contains(err.Error(), "must not be empty") {
		t.Fatalf("empty value err = %v", err)
	}
}

func TestDeleteSecretAndUninstall(t *testing.T) {
	home := testenv.TempDir(t)
	if err := SetSecret(home, "pm-tapd", "A", "1"); err != nil {
		t.Fatal(err)
	}
	if err := SetSecret(home, "pm-tapd", "B", "2"); err != nil {
		t.Fatal(err)
	}
	removed, err := DeleteSecret(home, "pm-tapd", "A")
	if err != nil || !removed {
		t.Fatalf("delete A = %v, %v", removed, err)
	}
	if removed, err := DeleteSecret(home, "pm-tapd", "A"); err != nil || removed {
		t.Fatalf("delete A twice = %v, %v", removed, err)
	}
	if _, err := os.Stat(SecretsPath(home, "pm-tapd")); err != nil {
		t.Fatalf("one key left, file should remain: %v", err)
	}

	p := InstalledPlugin{Name: "pm-tapd", Root: "plugins/pm-tapd", Enabled: true}
	if err := Upsert(home, p); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := Remove(home, "pm-tapd"); err != nil || !ok {
		t.Fatalf("Remove = %v, %v", ok, err)
	}
	if _, err := os.Stat(SecretsPath(home, "pm-tapd")); !os.IsNotExist(err) {
		t.Fatalf("uninstall left the secrets file behind: %v", err)
	}
}

func TestDisableKeepsSecrets(t *testing.T) {
	home := testenv.TempDir(t)
	p := InstalledPlugin{Name: "pm-tapd", Root: "plugins/pm-tapd", Enabled: true}
	if err := Upsert(home, p); err != nil {
		t.Fatal(err)
	}
	if err := SetSecret(home, "pm-tapd", "TOKEN", "v"); err != nil {
		t.Fatal(err)
	}
	if err := SetEnabled(home, "pm-tapd", false); err != nil {
		t.Fatal(err)
	}
	if values, err := LoadSecrets(home, "pm-tapd"); err != nil || len(values) != 1 {
		t.Fatalf("disable dropped the keys: %+v, %v", values, err)
	}
}
