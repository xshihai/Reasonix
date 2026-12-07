package boot

import (
	"os"
	"path/filepath"
	"testing"

	"reasonix/internal/contract/config"
)

func TestPreparePluginSecretsDirectory(t *testing.T) {
	home := robustTempDir(t)
	if err := preparePluginSecretsDirectory(config.RootsForHome(home)); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, config.PluginSecretsDirName)
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("the credential store is not there before the sandbox is built: %v", err)
	}
	if !info.IsDir() {
		t.Fatalf("%s is not a directory", dir)
	}
}

func TestPreparePluginSecretsDirectoryRefusesABlockedPath(t *testing.T) {
	home := robustTempDir(t)
	blocked := filepath.Join(home, config.PluginSecretsDirName)
	if err := os.WriteFile(blocked, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := preparePluginSecretsDirectory(config.RootsForHome(home)); err == nil {
		t.Fatal("a credential store that cannot be created must fail the build")
	}
}
