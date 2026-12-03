package update

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

// route pins the mirror for one test, so a case never depends on the machine's
// config file.
func route(t *testing.T, prefix string) {
	t.Helper()
	previous := acceleratorPrefix
	acceleratorPrefix = func() string { return prefix }
	t.Cleanup(func() { acceleratorPrefix = previous })
}

// A mirror is a route, never an address: the prefix carries the whole original
// URL, so what a client downloads is still exactly what the release published.
func TestAcceleratedURLsCarryTheOriginalAddress(t *testing.T) {
	route(t, "https://proxy.test/")
	const original = "https://github.com/xshihai/Reasonix/releases/download/studio-v2.0.0/latest.json"
	got := AcceleratedURLs(original)
	if len(got) != 1 || got[0] != "https://proxy.test/"+original {
		t.Fatalf("routes = %v, want the prefixed original", got)
	}
	if api := AcceleratedURLs("https://api.github.com/repos/x/y/releases"); len(api) != 1 {
		t.Fatal("the release API is not routed; a CN route fails there first")
	}
}

// Anything that is not a GitHub address has no mirror route. Handing a mirror a
// URL it does not serve would turn a working fetch into a broken one.
func TestAcceleratedURLsLeaveOtherAddressesAlone(t *testing.T) {
	route(t, "https://proxy.test/")
	for _, raw := range []string{
		"https://dl.example.test/studio-v2.0.0/latest.json",
		"https://objects.githubusercontent.com/blob/x",
		"http://github.com/x/y",
		"not a url",
		"",
	} {
		if got := AcceleratedURLs(raw); len(got) != 0 {
			t.Errorf("AcceleratedURLs(%q) = %v, want none", raw, got)
		}
	}
}

// A direct route rewrites nothing and wraps nothing: the client a caller handed
// in is the client it gets back.
func TestADirectRouteLeavesTheClientAlone(t *testing.T) {
	route(t, "")
	if got := AcceleratedURLs("https://github.com/x/y"); got != nil {
		t.Fatalf("routes = %v, want none for a direct route", got)
	}
	c := &http.Client{}
	if Accelerated(c) != c {
		t.Fatal("a direct route wrapped the client anyway")
	}
}

// A mirror is a third party. It may carry the request, never the credentials.
func TestAcceleratedDropsCredentials(t *testing.T) {
	route(t, "https://proxy.test/")
	var seen *http.Request
	base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		seen = r
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ok")), Header: http.Header{}, Request: r}, nil
	})
	c := &http.Client{Transport: acceleratedTransport{base: base}}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.github.com/repos/x/y/releases", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer secret")
	if _, err := c.Do(req); err != nil {
		t.Fatal(err)
	}
	if seen == nil {
		t.Fatal("the mirror saw no request")
	}
	if auth := seen.Header.Get("Authorization"); auth != "" {
		t.Fatalf("Authorization = %q, want it dropped before the mirror sees it", auth)
	}
	if want := "https://proxy.test/https://api.github.com/repos/x/y/releases"; seen.URL.String() != want {
		t.Fatalf("mirrored URL = %q, want %q", seen.URL, want)
	}
}

// An address no mirror serves is fetched as it always was.
func TestAcceleratedPassesUntouchedAddressesThrough(t *testing.T) {
	route(t, "https://proxy.test/")
	var seen *http.Request
	base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		seen = r
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ok")), Header: http.Header{}, Request: r}, nil
	})
	c := &http.Client{Transport: acceleratedTransport{base: base}}
	const address = "https://example.test/a"
	if _, err := c.Get(address); err != nil {
		t.Fatal(err)
	}
	if seen.URL.String() != address {
		t.Fatalf("request went to %q, want %q", seen.URL, address)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
