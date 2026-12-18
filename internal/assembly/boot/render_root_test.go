package boot

import (
	"testing"

	"reasonix/internal/contract/config"
	"reasonix/internal/platform/browser"
)

// A look is owed only where the agent can take one: a browser offered to it and
// a model that can see the screenshot. Either missing, nothing is asked for. A
// session the person holds alone — the browser tools turned off — does not owe
// the agent a look, since the tools it was told it has no browser for.
func TestRenderRootNeedsABrowserAndAModelThatSees(t *testing.T) {
	session := browser.NewSession(browser.Config{Roots: []string{"/ws"}})
	seeing := &config.ProviderEntry{Vision: true}
	blind := &config.ProviderEntry{Vision: false}
	cases := []struct {
		name    string
		session *browser.Session
		offered bool
		entry   *config.ProviderEntry
		want    string
	}{
		{"both", session, true, seeing, "/ws"},
		{"no browser", nil, true, seeing, ""},
		{"not offered", session, false, seeing, ""},
		{"blind model", session, true, blind, ""},
		{"no model", session, true, nil, ""},
	}
	for _, c := range cases {
		if got := renderRoot(c.session, c.offered, c.entry, "/ws"); got != c.want {
			t.Errorf("%s: renderRoot = %q, want %q", c.name, got, c.want)
		}
	}
}
