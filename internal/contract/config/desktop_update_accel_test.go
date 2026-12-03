package config

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// A mirror is a menu, not a free-form field: what the user may choose, what an
// unset file reads as, and what a hand-edited value becomes.
func TestDesktopUpdateAccelReadsTheDefaultAndTheMenu(t *testing.T) {
	for _, tc := range []struct{ stored, want string }{
		{"", UpdateAccelDefault},
		{UpdateAccelDefault, UpdateAccelDefault},
		{"gh-proxy.org", "gh-proxy.org"},
		{UpdateAccelNone, UpdateAccelNone},
		{"GH-PROXY.ORG", "gh-proxy.org"},
		{"evil.example", UpdateAccelDefault},
	} {
		cfg := &Config{Desktop: DesktopConfig{UpdateAccel: tc.stored}}
		if got := cfg.DesktopUpdateAccel(); got != tc.want {
			t.Errorf("update_accel %q reads as %q, want %q", tc.stored, got, tc.want)
		}
	}
	if (*Config)(nil).DesktopUpdateAccel() != UpdateAccelDefault {
		t.Error("a nil config does not read as the default")
	}
}

func TestSetDesktopUpdateAccelRefusesAnUnknownMirror(t *testing.T) {
	cfg := Default()
	for _, bad := range []string{"evil.example", "https://v4.gh-proxy.org/", " "} {
		if err := cfg.SetDesktopUpdateAccel(bad); !errors.Is(err, ErrUpdateAccelInvalid) || cfg.Desktop.UpdateAccel != "" {
			t.Errorf("%q: err = %v, stored = %q; want a refusal and nothing stored", bad, err, cfg.Desktop.UpdateAccel)
		}
	}
	for _, host := range UpdateAccelHosts {
		if err := cfg.SetDesktopUpdateAccel(host); err != nil || cfg.DesktopUpdateAccel() != host {
			t.Fatalf("%s: %v, reads %q", host, err, cfg.DesktopUpdateAccel())
		}
	}
	if err := cfg.SetDesktopUpdateAccel(UpdateAccelNone); err != nil || cfg.DesktopUpdateAccel() != UpdateAccelNone {
		t.Fatalf("none: %v, reads %q", err, cfg.DesktopUpdateAccel())
	}
}

// The menu the window draws is the list the setter accepts, so the two cannot
// drift into offering a host the kernel would refuse.
func TestUpdateAccelOptionsMatchWhatTheSetterTakes(t *testing.T) {
	options := UpdateAccelOptions()
	if options[0] != UpdateAccelNone {
		t.Fatalf("options = %v, want a direct route first", options)
	}
	if !slices.Equal(options[1:], UpdateAccelHosts) {
		t.Fatalf("options = %v, want every mirror after it", options)
	}
}

// An unset or default value is not written back: a file that never chose keeps
// following the build's default.
func TestRenderWritesUpdateAccelOnlyOnceChosen(t *testing.T) {
	cfg := Default()
	if strings.Contains(RenderTOMLForScope(cfg, RenderScopeUser), "update_accel") {
		t.Fatal("an unchosen mirror was written to the file")
	}
	for _, host := range append([]string{UpdateAccelNone}, UpdateAccelHosts...) {
		if err := cfg.SetDesktopUpdateAccel(host); err != nil {
			t.Fatal(err)
		}
		if rendered := RenderTOMLForScope(cfg, RenderScopeUser); !strings.Contains(rendered, `update_accel = "`+host+`"`) {
			t.Fatalf("%s is not in the rendered file", host)
		}
	}
}

// A project file must not choose where an update is fetched from.
func TestAProjectFileCannotChooseTheUpdateMirror(t *testing.T) {
	cfg, _ := loadScoped(t, "", "[desktop]\nupdate_accel = \"gh-proxy.org\"\n")
	if cfg.DesktopUpdateAccel() != UpdateAccelDefault || !slices.Contains(ignoredKeys(cfg), "desktop.update_accel") {
		t.Fatalf("project mirror %q, ignored %v; a project file must not choose it", cfg.DesktopUpdateAccel(), ignoredKeys(cfg))
	}
}
