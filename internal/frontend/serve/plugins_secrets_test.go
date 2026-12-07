package serve

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"reasonix/internal/ext/pluginpkg"
)

func installSecretsPlugin(t *testing.T, home, name string) string {
	t.Helper()
	if err := pluginpkg.Upsert(home, pluginpkg.InstalledPlugin{Name: name, Root: "plugins/" + name, ManifestKind: "reasonix", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	return name
}

func pluginSecretsResponse(t *testing.T, method, base, name, body string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, base+"/plugins/"+name+"/secrets", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s secrets: %v", method, err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, raw
}

func TestPluginSecretsProjectsOnlyKeyNames(t *testing.T) {
	home, _, base := pluginHome(t)
	name := installSecretsPlugin(t, home, "tapd-board")
	const value = "sk-secretcredential0000000000000000000000"
	if err := pluginpkg.SetSecret(home, name, "PASSWORD", value); err != nil {
		t.Fatal(err)
	}
	resp, raw := pluginSecretsResponse(t, http.MethodGet, base, name, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, raw)
	}
	if strings.Contains(string(raw), value) || strings.Contains(string(raw), "PASSWORD\":\"") {
		t.Fatalf("a credential reached the page: %s", raw)
	}
	var body struct {
		Keys            []string `json:"keys"`
		RestartRequired bool     `json:"restartRequired"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Keys) != 1 || body.Keys[0] != "PASSWORD" || body.RestartRequired {
		t.Fatalf("body = %+v", body)
	}
}

func TestPluginSecretsSavesWithoutReadingBackValues(t *testing.T) {
	home, _, base := pluginHome(t)
	name := installSecretsPlugin(t, home, "tapd-board")
	resp, raw := pluginSecretsResponse(t, http.MethodPost, base, name, `{"values":{"PASSWORD":"first","USER":"someone"}}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, raw)
	}
	var body struct {
		Keys            []string `json:"keys"`
		RestartRequired bool     `json:"restartRequired"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Keys) != 2 || body.Keys[0] != "PASSWORD" || body.Keys[1] != "USER" || !body.RestartRequired {
		t.Fatalf("body = %+v", body)
	}
	if strings.Contains(string(raw), "first") || strings.Contains(string(raw), "someone") {
		t.Fatalf("saved values reached the page: %s", raw)
	}
	resp, raw = pluginSecretsResponse(t, http.MethodPost, base, name, `{"values":{"PASSWORD":""}}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("blank preservation status = %d, body = %s", resp.StatusCode, raw)
	}
	stored, err := pluginpkg.LoadSecrets(home, name)
	if err != nil {
		t.Fatal(err)
	}
	if stored["PASSWORD"] != "first" || stored["USER"] != "someone" {
		t.Fatalf("a blank value erased a stored key: %v", stored.Names())
	}
}

func TestPluginSecretsLiveRuntimeNeedsNoRestart(t *testing.T) {
	home, _, base := pluginHome(t)
	name := installSecretsPlugin(t, home, "tapd-live")
	root := filepath.Join(home, "plugins", name)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"apiVersion":"reasonix.io/plugin/v2","name":"tapd-live","runtime":{"command":"./x","capabilities":["secrets","secrets.live"]}}`
	if err := os.WriteFile(filepath.Join(root, "reasonix-plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	resp, raw := pluginSecretsResponse(t, http.MethodPost, base, name, `{"values":{"TOKEN":"fresh"}}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, raw)
	}
	var body struct {
		RestartRequired bool `json:"restartRequired"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	if body.RestartRequired {
		t.Fatalf("a live runtime was told to restart: %s", raw)
	}
}

func TestPluginSecretsRefusesBadNamesKeysAndValues(t *testing.T) {
	home, _, base := pluginHome(t)
	name := installSecretsPlugin(t, home, "tapd-board")
	for _, tc := range []struct {
		name string
		path string
		body string
		code string
	}{
		{"unknown plugin", "not-installed", `{}`, codePluginNotInstalled},
		{"bad plugin name", "Bad_Name", `{}`, codePluginBadName},
		{"bad key", name, `{"values":{"lower":"x"}}`, codeBadValue},
		{"bad value", name, `{"values":{"PASSWORD":"` + strings.Repeat("x", 8193) + `"}}`, codeBadValue},
		{"bad body", name, `[]`, codeBadBody},
	} {
		resp, raw := pluginSecretsResponse(t, http.MethodPost, base, tc.path, tc.body)
		var reason Reason
		if err := json.Unmarshal(raw, &reason); err != nil {
			t.Errorf("%s: body %s: %v", tc.name, raw, err)
			continue
		}
		if resp.StatusCode == http.StatusOK || reason.Code != tc.code {
			t.Errorf("%s: status = %d, code = %q, want %q", tc.name, resp.StatusCode, reason.Code, tc.code)
		}
	}
}
