package config

import (
	"errors"
	"strings"
)

// Where update traffic goes when the user asked for a mirror. These are the
// hosts of a gh-proxy style front door: the request keeps its original address,
// prefixed by the mirror, so a mirror can serve a release but never name one.
const (
	// UpdateAccelNone is a direct route: no mirror, whatever the default is.
	UpdateAccelNone = "none"
	// UpdateAccelDefault is what a build with nothing on file uses. It is a
	// choice, not a fallback: the update a user sees is fetched the same way
	// every time, so a slow route is something they can see and change.
	UpdateAccelDefault = "v4.gh-proxy.org"
)

// UpdateAccelHosts is every mirror this build offers, in the order a menu
// shows them. A host outside this list is not storable.
var UpdateAccelHosts = []string{"v4.gh-proxy.org", "gh-proxy.org", "v6.gh-proxy.org", "cdn.gh-proxy.org"}

// ErrUpdateAccelInvalid is a mirror this build does not offer.
var ErrUpdateAccelInvalid = errors.New("config: unknown update accelerator")

// DesktopUpdateAccel is the mirror updates travel through, or UpdateAccelNone
// for a direct route. An unset or unrecognized value reads as the default, so a
// hand-edited file never silently sends updates somewhere unintended.
func (c *Config) DesktopUpdateAccel() string {
	if chosen := c.chosenUpdateAccel(); chosen != "" {
		return chosen
	}
	return UpdateAccelDefault
}

// chosenUpdateAccel is what the user picked, or "" while nothing is on file, so
// that changing the default never rewrites their file.
func (c *Config) chosenUpdateAccel() string {
	if c == nil {
		return ""
	}
	switch host := strings.ToLower(strings.TrimSpace(c.Desktop.UpdateAccel)); host {
	case UpdateAccelNone:
		return UpdateAccelNone
	default:
		for _, known := range UpdateAccelHosts {
			if host == known {
				return host
			}
		}
	}
	return ""
}

// SetDesktopUpdateAccel records the user's choice. An unknown host is refused
// rather than stored, so updates are never fetched through something the menu
// does not offer.
func (c *Config) SetDesktopUpdateAccel(host string) error {
	switch h := strings.ToLower(strings.TrimSpace(host)); h {
	case UpdateAccelNone:
		c.Desktop.UpdateAccel = h
		return nil
	default:
		for _, known := range UpdateAccelHosts {
			if h == known {
				c.Desktop.UpdateAccel = h
				return nil
			}
		}
	}
	return ErrUpdateAccelInvalid
}

// UpdateAccelOptions is the menu: a direct route first, then every mirror.
func UpdateAccelOptions() []string {
	return append([]string{UpdateAccelNone}, UpdateAccelHosts...)
}
