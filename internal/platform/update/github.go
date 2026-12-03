package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// Studio's catalog is the release list it publishes on GitHub: the same page a
// person reads, so offering a version and publishing it are one act. The
// repository is a constant, because a catalog that could be pointed elsewhere
// would offer to update Studio into a different product.
const (
	GitHubRepo         = "xshihai/Reasonix"
	githubAPIBase      = "https://api.github.com/repos/" + GitHubRepo
	githubDownloadBase = "https://github.com/" + GitHubRepo + "/releases/download"
	// GitHubReleasesURL lists the newest releases this repository published,
	// drafts included: what belongs in the catalog is decided by GitHubIndex.
	GitHubReleasesURL = githubAPIBase + "/releases?per_page=100"
	// catalogTag is a release that carries the rollback catalog and nothing a
	// person downloads. It is a release rather than a page because that is the
	// one place this repository can still publish a file: the mirror domain it
	// used to be served from is retired.
	catalogTag = "studio-catalog"
	// studioTagPrefix is this line's tag namespace. The repository also tags
	// the CLI line bare v1.2.3, and those releases are not Studio.
	studioTagPrefix = "studio-v"
	// releasesMaxBytes bounds one release read. A body is carried inside every
	// release, so an answer that is not a release list is refused before it can
	// spend memory on being one.
	releasesMaxBytes = 8 << 20
	// manifestAsset is a manifest shipped as a release asset, which answers for
	// the release itself instead of a per-tag copy somewhere else.
	manifestAsset = "latest.json"
)

// GitHubReleaseFile is where one of a release's own files lives. Every address
// the updater reads is built here, so a release and the updater agree about
// what was published by construction rather than by a mirror keeping up.
func GitHubReleaseFile(tag, name string) string {
	return githubDownloadBase + "/" + url.PathEscape(tag) + "/" + url.PathEscape(name)
}

// githubRelease is the part of GitHub's release object this package reads.
// Drafts and bodies come back too because the list carries them anyway.
type githubRelease struct {
	TagName     string        `json:"tag_name"`
	Draft       bool          `json:"draft"`
	PublishedAt string        `json:"published_at"`
	Body        string        `json:"body"`
	Assets      []githubAsset `json:"assets"`
}

// githubAsset is one file attached to a release.
type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
	Digest             string `json:"digest"`
}

// FetchReleases reads the published release list. Nothing is filtered here: a
// draft and a CLI release are still releases, and GitHubIndex decides which of
// them this product may offer.
func FetchReleases(ctx context.Context, c *http.Client, userAgent string) ([]githubRelease, error) {
	body, err := fetchGitHub(ctx, c, GitHubReleasesURL, userAgent, releasesMaxBytes)
	if err != nil {
		return nil, err
	}
	var releases []githubRelease
	if err := json.Unmarshal(body, &releases); err != nil {
		return nil, fmt.Errorf("update: parse %s: %w", GitHubReleasesURL, err)
	}
	return releases, nil
}

// GitHubIndex turns the release list into the catalog the hub reads: one row
// per published Studio release, newest first. A tag with a prerelease segment
// is a candidate that was never in the catalog, so it is skipped. Withdrawal is
// read from the release body, which is where the publisher records it now that
// no catalog file carries that field.
func GitHubIndex(releases []githubRelease) *Index {
	idx := &Index{SchemaVersion: 1}
	seen := make(map[string]bool, len(releases))
	for _, r := range releases {
		if r.Draft {
			continue
		}
		version, ok := studioVersion(r.TagName)
		if !ok || strings.Contains(version, "-") || seen[strings.ToLower(version)] {
			continue
		}
		seen[strings.ToLower(version)] = true
		entry := IndexEntry{
			Version:     version,
			Tag:         r.TagName,
			Channel:     "studio",
			PublishedAt: r.PublishedAt,
			Manifest:    releaseManifest(r),
			Notes:       notesMarker(version, r.Body),
		}
		if reason, pulled := withdrawalReason(r.Body); pulled {
			idx.Withdrawn = append(idx.Withdrawn, WithdrawnEntry{IndexEntry: entry, Reason: reason})
			continue
		}
		idx.Versions = append(idx.Versions, entry)
	}
	sort.SliceStable(idx.Versions, func(i, j int) bool {
		return CompareVersions(idx.Versions[i].Version, idx.Versions[j].Version) > 0
	})
	return idx
}

// studioVersion is the release version a tag publishes, or false for a tag
// outside this line.
func studioVersion(tag string) (string, bool) {
	rest, ok := strings.CutPrefix(tag, studioTagPrefix)
	if !ok {
		return "", false
	}
	version, err := notesVersion(rest)
	if err != nil {
		return "", false
	}
	return version, true
}

// notesMarker says whether a release carries notes at all. The body itself is
// not kept in the catalog: the panel reads one document at a time, and the
// catalog only has to say which rows have one.
func notesMarker(version, body string) string {
	if strings.TrimSpace(body) == "" {
		return ""
	}
	return notesURL(version)
}

// releaseManifest is where the release's immutable manifest lives, or "" for a
// release that did not publish one. A manifest is a release asset because that
// is what the release can still serve for itself: there is no mirror left to
// publish a second copy under the release's tag.
func releaseManifest(r githubRelease) string {
	for _, a := range r.Assets {
		if a.Name == manifestAsset && strings.TrimSpace(a.BrowserDownloadURL) != "" {
			return a.BrowserDownloadURL
		}
	}
	return ""
}

// withdrawnMarker is how a release is pulled now that no catalog carries the
// record: an HTML comment in the body. It renders as nothing on the release
// page, and it travels in the release list every client already reads, so
// withdrawing is one edit and costs the reader no extra request.
//
//	<!-- reasonix:withdrawn reason="blank window on a fresh folder" -->
var withdrawnMarker = regexp.MustCompile(`(?i)<!--\s*reasonix:withdrawn(?:\s+reason="([^"]*)")?\s*-->`)

// withdrawalReason is the publisher's note that a release must not be
// installed, and why. An empty reason is a withdrawal that says nothing.
func withdrawalReason(body string) (string, bool) {
	match := withdrawnMarker.FindStringSubmatch(body)
	if match == nil {
		return "", false
	}
	return strings.TrimSpace(match[1]), true
}

// fetchRelease reads one release by tag, so a version the panel already listed
// can be resolved without fetching the whole catalog again.
func fetchRelease(ctx context.Context, c *http.Client, tag, userAgent string) (githubRelease, error) {
	address := githubAPIBase + "/releases/tags/" + url.PathEscape(tag)
	body, err := fetchGitHub(ctx, c, address, userAgent, releasesMaxBytes)
	if err != nil {
		return githubRelease{}, err
	}
	var r githubRelease
	if err := json.Unmarshal(body, &r); err != nil {
		return githubRelease{}, fmt.Errorf("update: parse %s: %w", address, err)
	}
	return r, nil
}

// fetchGitHub reads one GitHub API object, naming the caller as userAgent and
// asking for the JSON media type the API documents. It bounds both the declared
// and the streamed size, because a wrong address that answers a page instead of
// an object is otherwise read in full before being refused.
func fetchGitHub(ctx context.Context, c *http.Client, address, userAgent string, limit int64) ([]byte, error) {
	if c == nil {
		c = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if userAgent != "" {
		req.Header.Set("User-Agent", userAgent)
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("update: %s: %s%s", address, resp.Status, githubQuota(resp))
	}
	if resp.ContentLength > limit {
		return nil, fmt.Errorf("update: %s answered %d bytes, over the %d this read allows", address, resp.ContentLength, limit)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("update: %s answered more than the %d bytes this read allows", address, limit)
	}
	return body, nil
}

// githubQuota says when a refusal was the anonymous rate limit rather than a
// missing release. The two ask for different next moves: wait, or fix the
// address.
func githubQuota(resp *http.Response) string {
	if resp.Header.Get("X-RateLimit-Remaining") != "0" {
		return ""
	}
	return " (GitHub API rate limit reached)"
}
