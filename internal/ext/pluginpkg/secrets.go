package pluginpkg

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"reasonix/internal/base/fileutil"
	"reasonix/internal/contract/config"
)

// Plugin secrets are user-level credentials the host holds on a runtime's
// behalf: injected as REASONIX_SECRET_<KEY> at launch and surfaced nowhere
// else — not in a payload, a trajectory row, or the manifest. The file lives
// under the Reasonix home, not the plugin root, so an update keeps the keys and
// an uninstall removes them.
const (
	// MaxSecretKeys is the number of keys one plugin may store.
	MaxSecretKeys = 16
	// MaxSecretBytes bounds one value. A token is short; anything longer
	// belongs in a credential file the runtime names itself.
	MaxSecretBytes = 8 << 10
	// SecretEnvPrefix prefixes every injected variable. The key is already
	// upper case, so the variable name is SecretEnvPrefix + key.
	SecretEnvPrefix = "REASONIX_SECRET_"
)

var secretKeyShape = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)

// Secrets is one plugin's stored credentials, keyed by upper-case name.
type Secrets map[string]string

// SecretsPath is where one plugin's keys live. The name is the installed
// package name, which is also what the runtime receives as its identity.
func SecretsPath(reasonixHome, name string) string {
	return filepath.Join(reasonixHome, config.PluginSecretsDirName, filepath.Base(strings.TrimSpace(name))+".json")
}

// ValidateSecretKey accepts the names that can become an environment variable
// without a second transformation step.
func ValidateSecretKey(key string) error {
	if !secretKeyShape.MatchString(key) {
		return fmt.Errorf("secret key %q must match %s", key, secretKeyShape)
	}
	return nil
}

// ValidateSecretValue holds one value to the size a credential needs.
func ValidateSecretValue(value string) error {
	if strings.TrimSpace(value) == "" {
		return errors.New("secret value must not be empty")
	}
	if len(value) > MaxSecretBytes {
		return fmt.Errorf("secret value is %d bytes, over the %d-byte limit", len(value), MaxSecretBytes)
	}
	return nil
}

// LoadSecrets returns one plugin's keys, empty when none were set.
func LoadSecrets(reasonixHome, name string) (Secrets, error) {
	path := SecretsPath(reasonixHome, name)
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Secrets{}, nil
	}
	if err != nil {
		return nil, err
	}
	var doc struct {
		Keys map[string]string `json:"keys"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	out := make(Secrets, len(doc.Keys))
	for key, value := range doc.Keys {
		if err := ValidateSecretKey(key); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		out[key] = value
	}
	return out, nil
}

var secretMutationMu sync.Mutex

// SetSecret writes one key atomically.
func SetSecret(reasonixHome, name, key, value string) error {
	if err := ValidateSecretValue(value); err != nil {
		return err
	}
	return SetSecrets(reasonixHome, name, Secrets{key: value})
}

// SetSecrets validates the whole batch before one atomic write. Blank values
// preserve existing credentials, allowing a page to update without reading them.
func SetSecrets(reasonixHome, name string, values Secrets) error {
	secretMutationMu.Lock()
	defer secretMutationMu.Unlock()
	for key, value := range values {
		if err := ValidateSecretKey(key); err != nil {
			return err
		}
		if strings.TrimSpace(value) == "" {
			continue
		}
		if err := ValidateSecretValue(value); err != nil {
			return err
		}
	}
	secrets, err := LoadSecrets(reasonixHome, name)
	if err != nil {
		return err
	}
	for key, value := range values {
		if strings.TrimSpace(value) != "" {
			secrets[key] = value
		}
	}
	if len(secrets) > MaxSecretKeys {
		return errors.New("already holds too many plugin secret keys")
	}
	return saveSecrets(reasonixHome, name, secrets)
}

// DeleteSecret removes one key, reporting whether it existed.
func DeleteSecret(reasonixHome, name, key string) (bool, error) {
	secretMutationMu.Lock()
	defer secretMutationMu.Unlock()
	secrets, err := LoadSecrets(reasonixHome, name)
	if err != nil {
		return false, err
	}
	if _, ok := secrets[key]; !ok {
		return false, nil
	}
	delete(secrets, key)
	if len(secrets) == 0 {
		return true, deleteAllSecrets(reasonixHome, name)
	}
	return true, saveSecrets(reasonixHome, name, secrets)
}

// DeleteAllSecrets removes every key of one plugin. Uninstall calls it; a
// disable does not, because disabling keeps the plugin's data.
func DeleteAllSecrets(reasonixHome, name string) error {
	secretMutationMu.Lock()
	defer secretMutationMu.Unlock()
	return deleteAllSecrets(reasonixHome, name)
}

func deleteAllSecrets(reasonixHome, name string) error {
	err := os.Remove(SecretsPath(reasonixHome, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Names lists the stored keys in sorted order.
func (s Secrets) Names() []string {
	out := make([]string, 0, len(s))
	for key := range s {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

// Env renders the keys as environment entries in sorted order, so a launch is
// reproducible and a test can compare the slice directly.
func (s Secrets) Env() []string {
	names := s.Names()
	out := make([]string, 0, len(names))
	for _, key := range names {
		out = append(out, SecretEnvPrefix+key+"="+s[key])
	}
	return out
}

func saveSecrets(reasonixHome, name string, secrets Secrets) error {
	path := SecretsPath(reasonixHome, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(struct {
		Keys map[string]string `json:"keys"`
	}{Keys: secrets}, "", "  ")
	if err != nil {
		return err
	}
	return fileutil.AtomicWriteFile(path, append(b, '\n'), 0o600)
}
