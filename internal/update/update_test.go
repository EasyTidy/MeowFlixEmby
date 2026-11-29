package update

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v1.2.3", "v1.2.3", 0},
		{"v1.2.4", "v1.2.3", 1},
		{"v1.10.0", "v1.9.9", 1},
		{"v2.0.0", "v10.0.0", -1},
		{"v1.2.3", "v1.2.3-rc.1", 1},
		{"v1.2.3-rc.2", "v1.2.3-rc.10", -1},
		{"v1.2.3-beta", "v1.2.3-alpha", 1},
		{"1.2", "v1.2.0", 0},
		{"v1.0.2.0725", "v1.0.1.0725", 1},
		{"v1.0.2.0801", "v1.0.2.0725", 1},
		{"v1.0.3", "v1.0.2.0725", 1},
		{"v1.0.2.0725", "v1.0.2", 1},
	}
	for _, c := range cases {
		got, ok := compareVersions(c.a, c.b)
		if !ok || got != c.want {
			t.Errorf("compare(%q,%q) = %d,%v want %d", c.a, c.b, got, ok, c.want)
		}
	}
	if _, ok := compareVersions("dev", "v1.0.0"); ok {
		t.Error("dev should not parse")
	}
}

func TestIsReleaseVersion(t *testing.T) {
	for v, want := range map[string]bool{
		"v1.2.3": true, "v1.2.3-rc.1": true, "v1.0.2.0725": true, "dev": false, "abc1234": false,
		"v1.2.3-4-gabc1234": false, "v1.2.3-4-gabc1234-dirty": false, "v1.2.3-dirty": false,
	} {
		if got := IsReleaseVersion(v); got != want {
			t.Errorf("IsReleaseVersion(%q) = %v want %v", v, got, want)
		}
	}
}

func TestMirrorURL(t *testing.T) {
	u := "https://github.com/o/r/releases/download/v1/a.zip"
	cases := map[string]string{
		"":                                  u,
		"https://proxy.example":             "https://proxy.example/" + u,
		"https://proxy.example/":            "https://proxy.example/" + u,
		"https://m.example/get?u={url}&x=1": "https://m.example/get?u=" + u + "&x=1",
	}
	for mirror, want := range cases {
		if got := MirrorURL(mirror, u); got != want {
			t.Errorf("MirrorURL(%q) = %q want %q", mirror, got, want)
		}
	}
}

// fakeGitHub serves a release API plus assets. Download URLs point at
// github.com; the test mirror template rewrites them onto the server.
func fakeGitHub(t *testing.T, tag string, archive []byte, sum string) *httptest.Server {
	t.Helper()
	asset := AssetName(tag, "windows", "amd64")
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/repos/o/r/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"tag_name":%q,"body":"notes","html_url":"https://github.com/o/r/releases/tag/%s","assets":[
			{"name":%q,"browser_download_url":"https://github.com/o/r/releases/download/%s/%s"},
			{"name":"SHA256SUMS.txt","browser_download_url":"https://github.com/o/r/releases/download/%s/SHA256SUMS.txt"}]}`,
			tag, tag, asset, tag, asset, tag)
	})
	mux.HandleFunc("/mirror", func(w http.ResponseWriter, r *http.Request) {
		u := r.URL.Query().Get("u")
		switch {
		case strings.HasSuffix(u, "/"+asset):
			w.Write(archive)
		case strings.HasSuffix(u, "/SHA256SUMS.txt"):
			fmt.Fprintf(w, "%s  %s\n%s  other.tar.gz\n", sum, asset, strings.Repeat("0", 64))
		default:
			http.NotFound(w, r)
		}
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func zipWith(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	w.Write(content)
	zw.Close()
	return buf.Bytes()
}

func sha(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func TestCheckAndInstall(t *testing.T) {
	smokeTestFn = func(context.Context, string) error { return nil }
	t.Cleanup(func() { smokeTestFn = smokeTest })

	archive := zipWith(t, "meowflix_v1.1.0_windows_amd64/meowflix.exe", []byte("NEW"))
	srv := fakeGitHub(t, "v1.1.0", archive, sha(archive))

	dir := t.TempDir()
	exe := filepath.Join(dir, "meowflix.exe")
	if err := os.WriteFile(exe, []byte("OLD"), 0o755); err != nil {
		t.Fatal(err)
	}
	opts := Options{
		Repo: "o/r", APIBase: srv.URL, Mirror: srv.URL + "/mirror?u={url}",
		CurrentVersion: "v1.0.0", GOOS: "windows", GOARCH: "amd64", ExePath: exe,
	}
	res, err := Check(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Available || !res.Installable || res.Latest != "v1.1.0" {
		t.Fatalf("unexpected result %+v", res)
	}
	if err := Install(context.Background(), opts, res); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "NEW" {
		t.Fatalf("exe = %q, want NEW", got)
	}
}

func TestInstallRejectsChecksumMismatch(t *testing.T) {
	smokeTestFn = func(context.Context, string) error { return nil }
	t.Cleanup(func() { smokeTestFn = smokeTest })

	archive := zipWith(t, "meowflix.exe", []byte("EVIL"))
	srv := fakeGitHub(t, "v1.1.0", archive, strings.Repeat("a", 64))
	dir := t.TempDir()
	exe := filepath.Join(dir, "meowflix.exe")
	os.WriteFile(exe, []byte("OLD"), 0o755)
	opts := Options{
		Repo: "o/r", APIBase: srv.URL, Mirror: srv.URL + "/mirror?u={url}",
		CurrentVersion: "v1.0.0", GOOS: "windows", GOARCH: "amd64", ExePath: exe,
	}
	res, err := Check(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := Install(context.Background(), opts, res); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("want checksum mismatch, got %v", err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "OLD" {
		t.Fatalf("exe replaced despite bad checksum: %q", got)
	}
}

func TestCheckDevBuildNotInstallable(t *testing.T) {
	srv := fakeGitHub(t, "v1.1.0", nil, "")
	res, err := Check(context.Background(), Options{Repo: "o/r", APIBase: srv.URL, CurrentVersion: "dev", GOOS: "windows", GOARCH: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Installable || res.Reason == "" {
		t.Fatalf("dev build should not be installable: %+v", res)
	}
}

func TestCheckFallsBackToRedirect(t *testing.T) {
	// A plain handler: ServeMux would clean the "//" inside mirrored URLs.
	mux := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/releases/latest":
			http.Error(w, "rate limited", http.StatusForbidden)
		case "/https://github.com/o/r/releases/latest":
			http.Redirect(w, r, "/https://github.com/o/r/releases/tag/v2.0.0", http.StatusFound)
		case "/https://github.com/o/r/releases/tag/v2.0.0":
		default:
			http.NotFound(w, r)
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	res, err := Check(context.Background(), Options{Repo: "o/r", APIBase: srv.URL, Mirror: srv.URL, CurrentVersion: "v1.0.0", GOOS: "linux", GOARCH: "arm64"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Latest != "v2.0.0" || !res.Installable {
		t.Fatalf("unexpected %+v", res)
	}
	if want := "https://github.com/o/r/releases/download/v2.0.0/meowflix_v2.0.0_linux_arm64.tar.gz"; res.assetURL != want {
		t.Fatalf("asset url %q want %q", res.assetURL, want)
	}
}
