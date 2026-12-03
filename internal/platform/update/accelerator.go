package update

import (
	"net/http"
	"net/url"
	"strings"

	"reasonix/internal/contract/config"
)

// Accelerator is the mirror updates travel through, read from the user's file:
// a host from config.UpdateAccelHosts, or config.UpdateAccelNone for a direct
// route. It is a choice rather than a guess, so the route an update takes is
// the same one every time and the user can change it.
func Accelerator() string {
	if cfg, err := config.Load(); err == nil && cfg != nil {
		return cfg.DesktopUpdateAccel()
	}
	return config.UpdateAccelDefault
}

// SetAccelerator records the user's choice. A host this build does not offer is
// refused with config.ErrUpdateAccelInvalid rather than stored.
func SetAccelerator(host string) error {
	unlock := config.LockUserConfigEdits()
	defer unlock()
	cfg := config.LoadForEdit(config.UserConfigPath())
	if err := cfg.SetDesktopUpdateAccel(host); err != nil {
		return err
	}
	return cfg.SaveTo(config.UserConfigPath())
}

// acceleratorPrefix is the chosen mirror as a URL prefix, or "" for a direct
// route. It is a variable so a test can pick a route without a config file.
var acceleratorPrefix = func() string {
	if host := Accelerator(); host != config.UpdateAccelNone {
		return "https://" + host + "/"
	}
	return ""
}

// AcceleratorHosts is every mirror this build offers, for the redirect policies
// that have to admit a route a mirror hands back to itself.
func AcceleratorHosts() []string {
	return append([]string(nil), config.UpdateAccelHosts...)
}

// AcceleratedURLs is the address a request travels to through the chosen
// mirror, or nil when the route is direct or no mirror carries this address.
// The original URL is carried whole, so what a client fetches is still exactly
// what the release published.
func AcceleratedURLs(raw string) []string {
	prefix := acceleratorPrefix()
	if prefix == "" {
		return nil
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return nil
	}
	// Only the two hosts a mirror serves. The CDN a release redirects through is
	// deliberately absent: the mirror follows that redirect itself, and
	// rewriting it a second time would ask for an address it does not serve.
	switch strings.ToLower(u.Hostname()) {
	case "github.com", "api.github.com":
	default:
		return nil
	}
	candidate, err := url.Parse(prefix + u.String())
	if err != nil || candidate.Hostname() == "" {
		return nil
	}
	return []string{candidate.String()}
}

// Accelerated returns c sending GitHub requests through the chosen mirror. It
// returns c unchanged for a direct route, so a caller can hand it in without
// knowing whether a mirror is configured.
//
// The mirror is a third party, so the request it receives carries no
// credentials: a GitHub API read may be authenticated, and a proxy has no
// business seeing the token.
func Accelerated(c *http.Client) *http.Client {
	if acceleratorPrefix() == "" {
		return c
	}
	base := c
	if base == nil {
		base = &http.Client{}
	}
	routed := *base
	tp := routed.Transport
	if tp == nil {
		tp = http.DefaultTransport
	}
	routed.Transport = acceleratedTransport{base: tp}
	return &routed
}

type acceleratedTransport struct{ base http.RoundTripper }

func (t acceleratedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	targets := AcceleratedURLs(req.URL.String())
	if len(targets) == 0 {
		return t.base.RoundTrip(req)
	}
	mirrored, err := rewriteRequest(req, targets[0])
	if err != nil {
		return nil, err
	}
	return t.base.RoundTrip(mirrored)
}

// rewriteRequest aims req at target, with the headers a mirror may see.
func rewriteRequest(req *http.Request, target string) (*http.Request, error) {
	u, err := url.Parse(target)
	if err != nil {
		return nil, err
	}
	mirrored := req.Clone(req.Context())
	if req.Body != nil && req.GetBody != nil {
		body, err := req.GetBody()
		if err != nil {
			return nil, err
		}
		mirrored.Body = body
	}
	mirrored.URL = u
	mirrored.Host = u.Host
	mirrored.RequestURI = ""
	mirrored.Header.Del("Authorization")
	mirrored.Header.Del("Cookie")
	return mirrored, nil
}
