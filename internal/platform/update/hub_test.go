package update

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func rowVersions(rows []VersionEntry) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Version
	}
	return out
}

// The running build is the panel's statement of what runs and its only handle
// for pinning, so it cannot depend on a catalog fetch that may have failed.
func TestVersionRowsAlwaysCarryTheRunningBuild(t *testing.T) {
	rows := versionRows(nil, "2.0.0-dev")
	if len(rows) != 1 || rows[0].Version != "2.0.0-dev" || !rows[0].Current {
		t.Fatalf("rows = %+v, want the running build alone and marked current", rows)
	}
	if rows[0].Older {
		t.Error("the running build is not older than itself")
	}
	if got := versionRows(nil, ""); len(got) != 0 {
		t.Errorf("rows = %+v, want nothing to invent when there is no version", got)
	}
}

// A published catalog that does not list the running build (a release still
// publishing, or a local one) must not drop it.
func TestVersionRowsPrependAnUnpublishedRunningBuild(t *testing.T) {
	rows := versionRows([]IndexEntry{
		{Version: "1.25.1", Tag: "desktop-v1.25.1"},
	}, "2.0.0-dev")
	if got := rowVersions(rows); len(got) != 2 || got[0] != "2.0.0-dev" || got[1] != "1.25.1" {
		t.Fatalf("rows = %v, want the running build first", got)
	}
	if !rows[0].Current || rows[1].Current {
		t.Errorf("rows = %+v, want exactly the running build marked current", rows)
	}
	if !rows[1].Older {
		t.Error("1.25.1 is older than the running build and must say so")
	}
}

// When the catalog does carry it, the row is marked rather than duplicated.
func TestVersionRowsDoNotDuplicateTheRunningBuild(t *testing.T) {
	rows := versionRows([]IndexEntry{
		{Version: "2.0.0", Tag: "studio-v2.0.0"},
		{Version: "1.25.1", Tag: "desktop-v1.25.1"},
	}, "v2.0.0") // the leading v the tag and the manifest disagree about
	if got := rowVersions(rows); len(got) != 2 {
		t.Fatalf("rows = %v, want no duplicate row for the running build", got)
	}
	if !rows[0].Current || rows[0].Tag != "studio-v2.0.0" {
		t.Errorf("rows[0] = %+v, want the catalog entry marked current, keeping its tag", rows[0])
	}
}

// Newest first, and a newer published release is not "older".
func TestVersionRowsOrderNewestFirst(t *testing.T) {
	rows := versionRows([]IndexEntry{
		{Version: "1.9.0"},
		{Version: "2.1.0"},
		{Version: "1.25.0"},
	}, "1.25.0")
	if got := rowVersions(rows); len(got) != 3 || got[0] != "2.1.0" || got[1] != "1.25.0" || got[2] != "1.9.0" {
		t.Fatalf("rows = %v, want 2.1.0, 1.25.0, 1.9.0", got)
	}
	if rows[0].Older {
		t.Error("2.1.0 is ahead of the running build, not behind it")
	}
	if !rows[2].Older {
		t.Error("1.9.0 is behind the running build")
	}
}

type agentCapture struct{ got []string }

func (a *agentCapture) RoundTrip(r *http.Request) (*http.Response, error) {
	a.got = append(a.got, r.Header.Get("User-Agent"))
	return &http.Response{StatusCode: http.StatusForbidden, Status: "403 Forbidden", Header: http.Header{}, Body: http.NoBody, Request: r}, nil
}

func TestHubReadsTheCatalogAsStudio(t *testing.T) {
	cap := &agentCapture{}
	hubOver(context.Background(), Install{Version: "2.26.0"}, &http.Client{Transport: cap})
	want := UserAgent("2.26.0")
	if len(cap.got) != 1 || cap.got[0] != want || !strings.HasPrefix(want, "Reasonix-Studio/2.26.0 (") {
		t.Fatalf("catalog User-Agent = %q, want %q", cap.got, want)
	}
}

type catalogBody string

func (c catalogBody) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(string(c))), Request: r}, nil
}

// The release list is what is published; the catalog is where the publisher
// records a release it pulled, with the reason GitHub has no field for.
const withdrawnReleases = `[
 {"tag_name":"studio-v2.37.0","published_at":"2026-02-03T00:00:00Z","body":"the fix"},
 {"tag_name":"studio-v2.36.0","published_at":"2026-02-02T00:00:00Z","body":"blank window"},
 {"tag_name":"studio-v2.35.0","published_at":"2026-02-01T00:00:00Z","body":"older"}
]`

const hubWithdrawnCatalog = `{"schemaVersion":1,"versions":[
 {"version":"2.37.0","tag":"studio-v2.37.0","manifest":"https://x/2.37.0/latest.json"},
 {"version":"2.35.0","tag":"studio-v2.35.0","manifest":"https://x/2.35.0/latest.json"}],
 "withdrawn":[{"version":"2.36.0","tag":"studio-v2.36.0","manifest":"https://x/2.36.0/latest.json","reason":"blank window on a fresh folder"}]}`

func contained(t *testing.T, hub VersionHub, version string) bool {
	t.Helper()
	for _, row := range hub.Versions {
		if row.Version == version {
			return true
		}
	}
	return false
}

func TestHubNamesAWithdrawnRunningVersionAndPointsAtTheFix(t *testing.T) {
	hub := hubWith(answersByURL{GitHubReleasesURL: withdrawnReleases, StudioCatalog: hubWithdrawnCatalog}, "2.36.0")
	if hub.Withdrawn == nil || hub.Withdrawn.Version != "2.36.0" || hub.Withdrawn.Reason != "blank window on a fresh folder" {
		t.Fatalf("Withdrawn = %+v, want the running 2.36.0 with its reason", hub.Withdrawn)
	}
	if hub.Latest != "2.37.0" || !hub.Newer {
		t.Fatalf("latest = %q newer = %v, want the fix offered", hub.Latest, hub.Newer)
	}
	for _, row := range hub.Versions {
		if row.Version == "2.36.0" && !row.Current {
			t.Errorf("the running row lost its mark: %+v", row)
		}
	}
}

func TestHubSaysNothingOfWithdrawalForAVersionThatWasNeverPulled(t *testing.T) {
	hub := hubWith(answersByURL{GitHubReleasesURL: withdrawnReleases, StudioCatalog: hubWithdrawnCatalog}, "2.35.0")
	if hub.Withdrawn != nil {
		t.Fatalf("Withdrawn = %+v, want none for 2.35.0", hub.Withdrawn)
	}
	if !contained(t, hub, "2.35.0") {
		t.Fatal("the running build is not among the rows")
	}
}

// A mirror that does not answer costs the panel the explanation, never the
// version list: what is published comes from the release list alone.
func TestHubKeepsTheReleaseListWhenTheWithdrawalRecordIsUnreachable(t *testing.T) {
	hub := hubWith(answersByURL{GitHubReleasesURL: withdrawnReleases}, "2.36.0")
	if hub.Err != "" {
		t.Fatalf("hub carries an error for a release list that answered: %q", hub.Err)
	}
	if hub.Withdrawn != nil {
		t.Errorf("Withdrawn = %+v, want none when nothing recorded one", hub.Withdrawn)
	}
	if !contained(t, hub, "2.36.0") || hub.Latest != "2.37.0" || !hub.Newer {
		t.Fatalf("rows = %+v latest = %q, want the answer unspoiled", hub.Versions, hub.Latest)
	}
}
