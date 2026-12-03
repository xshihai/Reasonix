package update

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

// answersCatalog records where the fetch went and replies without a network.
type answersCatalog struct {
	asked []string
	body  string
	fail  error
}

func (a *answersCatalog) RoundTrip(r *http.Request) (*http.Response, error) {
	a.asked = append(a.asked, r.URL.String())
	if a.fail != nil {
		return nil, a.fail
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(a.body)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Request:    r,
	}, nil
}

// Entries without a manifest are dropped by FetchIndex -- a rollback resolves
// through the target version's own manifest -- so a fixture without one lists
// nothing at all. The hub reads the release list instead, where a release
// always names its manifest.
const twoReleases = `[
  {"tag_name":"studio-v2.11.0","published_at":"2026-01-02T00:00:00Z","body":"## 新增\n- x","assets":[]},
  {"tag_name":"studio-v2.9.0","published_at":"2026-01-01T00:00:00Z","body":"","assets":[]}
]`

func hubFor(t *testing.T, rt *answersCatalog, running string) VersionHub {
	t.Helper()
	return hubOver(context.Background(), Install{Version: running}, &http.Client{Transport: rt})
}

// answersByURL answers each address with its own body, and everything else with
// 404: the hub reads the release list and the withdrawal record, and a test
// about one of them must not have the other answer with the same bytes.
type answersByURL map[string]string

func (a answersByURL) RoundTrip(r *http.Request) (*http.Response, error) {
	body, ok := a[r.URL.String()]
	if !ok {
		return &http.Response{StatusCode: http.StatusNotFound, Status: "404 Not Found", Header: http.Header{}, Body: http.NoBody, Request: r}, nil
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Request:    r,
	}, nil
}

func hubWith(rt answersByURL, running string) VersionHub {
	return hubOver(context.Background(), Install{Version: running}, &http.Client{Transport: rt})
}

// Where the fetch lands is not the shell's to choose: a catalog that could be
// pointed elsewhere would offer to update Studio into another product. The two
// addresses are the release list and the publisher's withdrawal record.
func TestHubReadsOnlyProjectAddresses(t *testing.T) {
	rt := &answersCatalog{body: twoReleases}
	hubFor(t, rt, "2.10.0")
	if len(rt.asked) == 0 {
		t.Fatal("the hub read no release list at all")
	}
	listed := false
	for _, url := range rt.asked {
		switch url {
		case GitHubReleasesURL:
			listed = true
		case StudioCatalog:
		default:
			t.Fatalf("fetched %q, which is neither the release list nor the withdrawal record", url)
		}
	}
	if !listed {
		t.Fatal("the hub never read the release list")
	}
}

func TestHubPlacesTheRunningBuildAmongWhatIsPublished(t *testing.T) {
	hub := hubFor(t, &answersCatalog{body: twoReleases}, "2.10.0")
	if hub.Err != "" {
		t.Fatalf("hub carries an error for a catalog that answered: %q", hub.Err)
	}
	if hub.Latest != "2.11.0" || !hub.Newer {
		t.Fatalf("latest=%q newer=%v, want 2.11.0 and a newer release available", hub.Latest, hub.Newer)
	}
	// Three rows: the two published, plus the running build the catalog omits.
	if len(hub.Versions) != 3 {
		t.Fatalf("rows = %+v, want the running build merged in", hub.Versions)
	}
	if hub.Versions[0].Version != "2.11.0" || !hub.Versions[1].Current {
		t.Fatalf("rows = %+v, want newest first with the running build marked", hub.Versions)
	}
}

// An unreachable catalog must not hide which version is running: that row is
// the panel's only handle for pinning, so it cannot depend on the network.
func TestHubStillSaysWhatRunsWhenTheCatalogIsUnreachable(t *testing.T) {
	hub := hubFor(t, &answersCatalog{fail: errors.New("no route to host")}, "2.10.0")
	if hub.Err == "" {
		t.Fatal("a failed catalog read reported no error")
	}
	if hub.Current != "2.10.0" {
		t.Fatalf("current = %q, want the running build", hub.Current)
	}
	if len(hub.Versions) != 1 || !hub.Versions[0].Current {
		t.Fatalf("rows = %+v, want the running build alone and marked current", hub.Versions)
	}
}

// A nil slice marshals to null and a client that maps over it crashes its
// whole render, so an empty catalog stays an empty list.
func TestHubNeverAnswersWithANullList(t *testing.T) {
	hub := hubFor(t, &answersCatalog{body: `[]`}, "")
	if hub.Versions == nil {
		t.Fatal("versions is nil, which marshals to null")
	}
}
