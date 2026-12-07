package boot

import (
	"os"
	"path/filepath"

	"reasonix/internal/contract/config"
)

// preparePluginSecretsDirectory creates the credential store before the
// sandbox takes its forbid-read roots: a path that does not exist is not masked.
func preparePluginSecretsDirectory(roots config.Roots) error {
	home := roots.Home()
	if home == "" {
		return nil
	}
	return os.MkdirAll(filepath.Join(home, config.PluginSecretsDirName), 0o700)
}
