package serve

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"

	"reasonix/internal/contract/config"
	"reasonix/internal/ext/pluginpkg"
)

// A plugin page stores its own credentials through the host: the page never
// holds the token, and the values never leave this route as anything but the
// names of the keys that are set.
const (
	codePluginSecretsUnwritable = "plugin.secrets_unwritable"
	codePluginSecretsTooLarge   = "plugin.secrets.too_large"
)

func (s *Server) pluginSecrets(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !pluginNamePattern.MatchString(name) {
		refuse(w, http.StatusBadRequest, codePluginBadName, "that is not a plugin name", nil)
		return
	}
	home := config.ReasonixHomeDir()
	if _, ok, err := pluginpkg.FindInstalled(home, name); err != nil {
		saveFailed(w, http.StatusInternalServerError, "plugin.state_unreadable", err)
		return
	} else if !ok {
		refuse(w, http.StatusNotFound, codePluginNotInstalled, "that plugin is not installed", nil)
		return
	}
	if r.Method == http.MethodPost {
		values, ok := decodePluginSecrets(w, r)
		if !ok {
			return
		}
		if err := pluginpkg.SetSecrets(home, name, values); err != nil {
			saveFailed(w, http.StatusUnprocessableEntity, codePluginSecretsUnwritable, err)
			return
		}
	}
	stored, err := pluginpkg.LoadSecrets(home, name)
	if err != nil {
		saveFailed(w, http.StatusInternalServerError, codePluginSecretsUnwritable, err)
		return
	}
	// A runtime that declared secrets.live reads this file on every call, so
	// its page may use the new value at once. Every other runtime only saw the
	// keys at launch and must be told to restart.
	writeJSON(w, map[string]any{
		"keys":            stored.Names(),
		"restartRequired": r.Method == http.MethodPost && !secretsLive(home, name),
	})
}

func secretsLive(home, name string) bool {
	installed, ok, err := pluginpkg.FindInstalled(home, name)
	if err != nil || !ok {
		return false
	}
	pkg, _, err := pluginpkg.ParseDir(pluginpkg.ResolveRoot(home, installed.Root))
	if err != nil || pkg.Manifest.Runtime == nil {
		return false
	}
	return slices.Contains(pkg.Manifest.Runtime.Capabilities, pluginpkg.CapabilitySecretsLive)
}

func decodePluginSecrets(w http.ResponseWriter, r *http.Request) (pluginpkg.Secrets, bool) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxPluginRPCBody+1))
	if err != nil {
		badBody(w)
		return nil, false
	}
	if len(body) > maxPluginRPCBody {
		refuse(w, http.StatusRequestEntityTooLarge, codePluginSecretsTooLarge, "secret batch is too large",
			map[string]any{"limit": maxPluginRPCBody})
		return nil, false
	}
	var req struct {
		Values map[string]string `json:"values"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		badBody(w)
		return nil, false
	}
	if req.Values == nil {
		missingField(w, "values")
		return nil, false
	}
	values := make(pluginpkg.Secrets, len(req.Values))
	for key, value := range req.Values {
		if err := pluginpkg.ValidateSecretKey(key); err != nil {
			refuse(w, http.StatusBadRequest, codeBadValue, "that is not a secret key",
				map[string]any{"field": key})
			return nil, false
		}
		// A blank field means "keep what is stored": the page never reads a
		// value back and sends every field, whether or not the person filled it.
		if strings.TrimSpace(value) == "" {
			continue
		}
		if err := pluginpkg.ValidateSecretValue(value); err != nil {
			refuse(w, http.StatusBadRequest, codeBadValue, "that secret value is too long",
				map[string]any{"field": key, "max": pluginpkg.MaxSecretBytes})
			return nil, false
		}
		values[key] = value
	}
	return values, true
}
