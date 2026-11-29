// Package update checks GitHub Releases for a newer MeowFlixEmby build and
// installs it in place of the running executable.
//
// Release assets follow the naming used by .github/workflows/release.yml:
// meowflix_<tag>_<goos>_<goarch>.zip (Windows) or .tar.gz (others), plus a
// SHA256SUMS.txt covering every asset. Downloads can go through a mirror
// (GitHub proxy) for networks where github.com is slow or blocked; the
// checksum file is always verified, so a mirror cannot swap the binary.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"
)

// ChecksumsAsset is the checksum file published with every release.
const ChecksumsAsset = "SHA256SUMS.txt"

// DefaultAPIBase is the public GitHub REST API.
const DefaultAPIBase = "https://api.github.com"

const userAgent = "MeowFlixEmby-updater"

// Options configures a check or install.
type Options struct {
	Repo           string // owner/name
	APIBase        string // GitHub API base; empty = DefaultAPIBase
	Mirror         string // download URL prefix or template with {url}; empty = direct
	Prerelease     bool   // consider pre-releases
	CurrentVersion string // running version, e.g. v1.2.3
	Client         *http.Client
	GOOS, GOARCH   string // target platform; empty = runtime values
	ExePath        string // executable to replace; empty = os.Executable()
}

func (o *Options) defaults() {
	if o.APIBase == "" {
		o.APIBase = DefaultAPIBase
	}
	o.APIBase = strings.TrimRight(o.APIBase, "/")
	if o.Client == nil {
		o.Client = &http.Client{Timeout: 10 * time.Minute}
	}
	if o.GOOS == "" {
		o.GOOS = runtime.GOOS
	}
	if o.GOARCH == "" {
		o.GOARCH = runtime.GOARCH
	}
}

// Result describes the outcome of a check.
type Result struct {
	Current     string    `json:"current"`
	Latest      string    `json:"latest"`
	Available   bool      `json:"available"`   // Latest is newer than Current
	Installable bool      `json:"installable"` // Available, running a release build, and an asset exists
	Reason      string    `json:"reason,omitempty"`
	Notes       string    `json:"notes,omitempty"`
	PageURL     string    `json:"page_url,omitempty"`
	PublishedAt time.Time `json:"published_at,omitempty"`
	AssetName   string    `json:"asset_name,omitempty"`
	CheckedAt   time.Time `json:"checked_at"`

	assetURL     string
	checksumsURL string
}

// release is the subset of the GitHub release object we use.
type release struct {
	TagName     string    `json:"tag_name"`
	Body        string    `json:"body"`
	HTMLURL     string    `json:"html_url"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	PublishedAt time.Time `json:"published_at"`
	Assets      []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// AssetName returns the release archive name for a tag and platform.
func AssetName(tag, goos, goarch string) string {
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	return fmt.Sprintf("meowflix_%s_%s_%s%s", tag, goos, goarch, ext)
}

// MirrorURL rewrites a github.com download URL through mirror. A mirror
// containing "{url}" is a template; otherwise it is a prefix, the scheme used
// by common GitHub proxies (https://proxy.example/https://github.com/...).
func MirrorURL(mirror, rawURL string) string {
	mirror = strings.TrimSpace(mirror)
	if mirror == "" {
		return rawURL
	}
	if strings.Contains(mirror, "{url}") {
		return strings.ReplaceAll(mirror, "{url}", rawURL)
	}
	return strings.TrimRight(mirror, "/") + "/" + rawURL
}

// Check looks up the newest release and compares it with the running version.
func Check(ctx context.Context, opts Options) (*Result, error) {
	opts.defaults()
	if strings.Count(opts.Repo, "/") != 1 {
		return nil, fmt.Errorf("update: repo must be owner/name, got %q", opts.Repo)
	}
	rel, err := latestFromAPI(ctx, opts)
	if err != nil && !opts.Prerelease {
		// The API is often unreachable where github.com downloads need a
		// mirror; the /releases/latest redirect still reveals the tag.
		var ferr error
		if rel, ferr = latestFromRedirect(ctx, opts); ferr != nil {
			return nil, fmt.Errorf("update: %w (fallback: %v)", err, ferr)
		}
		err = nil
	}
	if err != nil {
		return nil, fmt.Errorf("update: %w", err)
	}
	return buildResult(opts, rel), nil
}

func buildResult(opts Options, rel *release) *Result {
	res := &Result{
		Current:     opts.CurrentVersion,
		Latest:      rel.TagName,
		Notes:       rel.Body,
		PageURL:     rel.HTMLURL,
		PublishedAt: rel.PublishedAt,
		CheckedAt:   time.Now(),
		AssetName:   AssetName(rel.TagName, opts.GOOS, opts.GOARCH),
	}
	if res.PageURL == "" {
		res.PageURL = fmt.Sprintf("https://github.com/%s/releases/tag/%s", opts.Repo, rel.TagName)
	}
	cmp, ok := compareVersions(rel.TagName, opts.CurrentVersion)
	release := IsReleaseVersion(opts.CurrentVersion)
	switch {
	case !release:
		res.Reason = "running a development build; updates must be installed manually"
		res.Available = ok && cmp > 0
	case !ok:
		res.Reason = fmt.Sprintf("cannot compare versions %q and %q", rel.TagName, opts.CurrentVersion)
	default:
		res.Available = cmp > 0
	}

	base := fmt.Sprintf("https://github.com/%s/releases/download/%s/", opts.Repo, rel.TagName)
	res.assetURL = base + url.PathEscape(res.AssetName)
	res.checksumsURL = base + ChecksumsAsset
	if len(rel.Assets) > 0 {
		// Release listed by the API: require the platform asset to exist.
		res.assetURL, res.checksumsURL = "", ""
		for _, a := range rel.Assets {
			switch a.Name {
			case res.AssetName:
				res.assetURL = a.URL
			case ChecksumsAsset:
				res.checksumsURL = a.URL
			}
		}
	}
	switch {
	case !res.Available || !release:
	case res.assetURL == "":
		res.Reason = fmt.Sprintf("release %s has no asset for %s/%s", rel.TagName, opts.GOOS, opts.GOARCH)
	case res.checksumsURL == "":
		res.Reason = fmt.Sprintf("release %s has no %s", rel.TagName, ChecksumsAsset)
	default:
		res.Installable = true
	}
	return res
}

func latestFromAPI(ctx context.Context, opts Options) (*release, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/releases/latest", opts.APIBase, opts.Repo)
	if opts.Prerelease {
		endpoint = fmt.Sprintf("%s/repos/%s/releases?per_page=20", opts.APIBase, opts.Repo)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := opts.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("query releases: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("query releases: %s", resp.Status)
	}
	body := io.LimitReader(resp.Body, 8<<20)
	if !opts.Prerelease {
		var rel release
		if err := json.NewDecoder(body).Decode(&rel); err != nil {
			return nil, fmt.Errorf("decode release: %w", err)
		}
		if rel.TagName == "" {
			return nil, errors.New("decode release: empty tag_name")
		}
		return &rel, nil
	}
	var rels []release
	if err := json.NewDecoder(body).Decode(&rels); err != nil {
		return nil, fmt.Errorf("decode releases: %w", err)
	}
	for i := range rels {
		if !rels[i].Draft && rels[i].TagName != "" {
			return &rels[i], nil
		}
	}
	return nil, errors.New("no published releases")
}

// latestFromRedirect resolves the latest tag via the
// github.com/<repo>/releases/latest redirect, optionally through the mirror.
func latestFromRedirect(ctx context.Context, opts Options) (*release, error) {
	target := MirrorURL(opts.Mirror, fmt.Sprintf("https://github.com/%s/releases/latest", opts.Repo))
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := opts.Client.Do(req)
	if err != nil {
		return nil, err
	}
	resp.Body.Close()
	const marker = "/releases/tag/"
	final := resp.Request.URL.Path
	i := strings.LastIndex(final, marker)
	if i < 0 {
		return nil, fmt.Errorf("%s did not redirect to a release tag (status %s)", target, resp.Status)
	}
	tag, err := url.PathUnescape(final[i+len(marker):])
	if err != nil || tag == "" || strings.Contains(tag, "/") {
		return nil, fmt.Errorf("unexpected release URL %q", final)
	}
	return &release{TagName: tag}, nil
}
