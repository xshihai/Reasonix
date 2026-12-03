package update

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func ghReleases(body string) []IndexEntry {
	idx := GitHubIndex(mustReleases(body))
	return idx.Versions
}

func mustReleases(body string) []githubRelease {
	r, err := parseReleases(body)
	if err != nil {
		panic(err)
	}
	return r
}

// parseReleases is FetchReleases without the network, so a test writes the
// release list the API would answer.
func parseReleases(body string) ([]githubRelease, error) {
	var releases []githubRelease
	if err := json.Unmarshal([]byte(body), &releases); err != nil {
		return nil, err
	}
	return releases, nil
}

// The repository also publishes the CLI line under bare v* tags, and a draft is
// not published at all. Neither is Studio, and neither may reach the panel.
func TestGitHubIndexKeepsOnlyThisLinesPublishedReleases(t *testing.T) {
	rows := ghReleases(`[
	 {"tag_name":"v2.61.0","published_at":"2026-03-03T00:00:00Z","body":"cli"},
	 {"tag_name":"studio-v2.62.0-draft","draft":true,"body":"draft"},
	 {"tag_name":"studio-v2.60.0","published_at":"2026-03-01T00:00:00Z","body":"older"},
	 {"tag_name":"studio-v2.62.0","published_at":"2026-03-02T00:00:00Z","body":"newest"},
	 {"tag_name":"studio-v2.62.0-rc.1","prerelease":true,"published_at":"2026-03-04T00:00:00Z","body":"candidate"},
	 {"tag_name":"studio-next","published_at":"2026-03-05T00:00:00Z","body":"not a version"}
	]`)
	if len(rows) != 2 || rows[0].Version != "2.62.0" || rows[1].Version != "2.60.0" {
		t.Fatalf("rows = %+v, want 2.62.0 then 2.60.0", rows)
	}
	for _, r := range rows {
		if r.Tag == "v2.61.0" {
			t.Errorf("a CLI release reached the Studio catalog: %+v", r)
		}
	}
}

// A candidate was never published as a version: its tag carries a prerelease
// segment, and the catalog lists only releases.
func TestGitHubIndexSkipsCandidates(t *testing.T) {
	idx := GitHubIndex(mustReleases(`[
	 {"tag_name":"studio-v2.37.0","published_at":"2026-02-10T00:00:00Z","body":"the fix"},
	 {"tag_name":"studio-v2.38.0-rc.1","published_at":"2026-02-11T00:00:00Z","body":"candidate"},
	 {"tag_name":"studio-v2.36.0","published_at":"2026-02-09T00:00:00Z","body":"older"}
	]`))
	if len(idx.Versions) != 2 || idx.Versions[0].Version != "2.37.0" || idx.Versions[1].Version != "2.36.0" {
		t.Fatalf("versions = %+v, want the released versions only", idx.Versions)
	}
	if len(idx.Withdrawn) != 0 {
		t.Fatalf("withdrawn = %+v, want none inferred from the release list", idx.Withdrawn)
	}
}

// Withdrawal is the publisher's record, not a field GitHub carries: applying it
// takes the release out of the list and keeps the reason for the panel.
func TestMergeWithdrawnTakesAPulledReleaseOutOfTheList(t *testing.T) {
	idx := GitHubIndex(mustReleases(`[
	 {"tag_name":"studio-v2.37.0","body":"the fix"},
	 {"tag_name":"studio-v2.36.0","body":"blank window"}
	]`))
	catalog := &Index{
		Versions: []IndexEntry{{Version: "2.37.0"}},
		Withdrawn: []WithdrawnEntry{{
			IndexEntry: IndexEntry{Version: "2.36.0"},
			Reason:     "blank window on a fresh folder",
		}},
	}
	mergeWithdrawn(idx, catalog)
	if len(idx.Versions) != 1 || idx.Versions[0].Version != "2.37.0" {
		t.Fatalf("versions = %+v, want the pulled release gone", idx.Versions)
	}
	w, gone := idx.WithdrawnVersion("2.36.0")
	if !gone || w.Reason != "blank window on a fresh folder" {
		t.Fatalf("withdrawn = %+v, want 2.36.0 with its reason", w)
	}
}

// The changelog is the release body, so a row says it has notes exactly when
// the body is not blank.
func TestGitHubIndexSaysWhichReleasesCarryNotes(t *testing.T) {
	rows := ghReleases(`[
	 {"tag_name":"studio-v2.2.0","body":"## 新增\n- x"},
	 {"tag_name":"studio-v2.1.0","body":"  \n"}
	]`)
	if rows[0].Notes == "" || rows[1].Notes != "" {
		t.Fatalf("notes = %q, %q; want a marker then none", rows[0].Notes, rows[1].Notes)
	}
	if got := rows[0].Notes; got != githubAPIBase+"/releases/tags/studio-v2.2.0" {
		t.Fatalf("notes marker = %q, want the release that carries the body", got)
	}
}

// A release that ships its own manifest answers with that address; otherwise
// the mirror publishes it under the release's tag, which is where the catalog
// has always pointed.
func TestGitHubIndexNamesEachReleasesManifest(t *testing.T) {
	rows := ghReleases(`[
	 {"tag_name":"studio-v2.4.0","assets":[{"name":"latest.json","browser_download_url":"https://github.com/x/releases/download/studio-v2.4.0/latest.json"}]},
	 {"tag_name":"studio-v2.3.0","assets":[{"name":"ReasonixStudio-windows-amd64-installer.exe"}]}
	]`)
	if got := rows[0].Manifest; got != "https://github.com/x/releases/download/studio-v2.4.0/latest.json" {
		t.Fatalf("manifest = %q, want the release's own latest.json", got)
	}
	if got := rows[1].Manifest; got != StudioMirror+"/studio-v2.3.0/latest.json" {
		t.Fatalf("manifest = %q, want the mirror copy under the tag", got)
	}
}

type releaseAnswer struct {
	asked []*http.Request
	body  string
}

func (a *releaseAnswer) RoundTrip(r *http.Request) (*http.Response, error) {
	a.asked = append(a.asked, r)
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(a.body)),
		Header:     http.Header{"Content-Type": {"application/json"}},
		Request:    r,
	}, nil
}

// The list is read as the build names itself and as the JSON media type the API
// documents. GitHub answers Go's default user agent with a refusal.
func TestFetchReleasesNamesTheCallerAndTheMediaType(t *testing.T) {
	a := &releaseAnswer{body: "[]"}
	if _, err := FetchReleases(context.Background(), &http.Client{Transport: a}, UserAgent("2.62.0")); err != nil {
		t.Fatalf("FetchReleases: %v", err)
	}
	if len(a.asked) != 1 {
		t.Fatalf("read %d times, want 1", len(a.asked))
	}
	got := a.asked[0]
	if got.URL.String() != GitHubReleasesURL {
		t.Errorf("fetched %s, want %s", got.URL, GitHubReleasesURL)
	}
	if ua := got.Header.Get("User-Agent"); !strings.HasPrefix(ua, "Reasonix-Studio/2.62.0 (") {
		t.Errorf("User-Agent = %q", ua)
	}
	if accept := got.Header.Get("Accept"); accept != "application/vnd.github+json" {
		t.Errorf("Accept = %q", accept)
	}
}
