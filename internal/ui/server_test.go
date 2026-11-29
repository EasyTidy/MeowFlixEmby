package ui

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/EasyTidy/MeowFlixEmby/internal/install"
	"github.com/EasyTidy/MeowFlixEmby/internal/update"
	"github.com/EasyTidy/MeowFlixEmby/pkg/mediaserver"
)

type fakeBackend struct {
	path    string
	reloads atomic.Int32
}

func (f *fakeBackend) Status(string) Status { return Status{State: "running"} }
func (f *fakeBackend) ConfigPath() string { return f.path }
func (f *fakeBackend) Reload()            { f.reloads.Add(1) }
func (f *fakeBackend) CheckUpdate(context.Context) (*update.Result, error) {
	return &update.Result{}, nil
}
func (f *fakeBackend) InstallUpdate(context.Context) error { return nil }
func (f *fakeBackend) Library() mediaserver.Browser        { return nil }
func (f *fakeBackend) Player() Player                      { return nil }
func (f *fakeBackend) InstallStatus() install.Status       { return install.Status{} }
func (f *fakeBackend) IsService() bool                     { return false }
func (f *fakeBackend) InstallAction(context.Context, string, string) (string, error) {
	return "", nil
}

var client *http.Client

// startTest starts a server and logs the shared test client in.
func startTest(t *testing.T) (*Server, *fakeBackend) {
	t.Helper()
	b := &fakeBackend{path: filepath.Join(t.TempDir(), "meowflix.yaml")}
	s, err := Start("127.0.0.1:0", b, NewAuth(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	jar, _ := cookiejar.New(nil)
	client = &http.Client{Jar: jar}
	if code, _ := do(t, "GET", s.LoginURL(), "", nil); code != 200 {
		t.Fatalf("login: %d", code)
	}
	return s, b
}

func do(t *testing.T, method, url, body string, hdr map[string]string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	for k, v := range hdr {
		if k == "Host" {
			req.Host = v
		} else {
			req.Header.Set(k, v)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestGuard(t *testing.T) {
	s, b := startTest(t)
	api := s.URL() + "api/reload"
	json := map[string]string{"Content-Type": "application/json"}

	if code, _ := do(t, "GET", s.URL(), "", nil); code != 200 {
		t.Errorf("index: %d", code)
	}
	if code, _ := do(t, "GET", s.URL()+"api/status", "", map[string]string{"Host": "attacker.example"}); code != 403 {
		t.Errorf("foreign Host header: %d, want 403", code)
	}
	if code, _ := do(t, "POST", api, "{}", map[string]string{"Content-Type": "application/json", "Origin": "http://attacker.example"}); code != 403 {
		t.Errorf("cross-origin POST: %d, want 403", code)
	}
	if code, _ := do(t, "POST", api, "{}", map[string]string{"Content-Type": "application/json", "Sec-Fetch-Site": "cross-site"}); code != 403 {
		t.Errorf("cross-site POST: %d, want 403", code)
	}
	if code, _ := do(t, "POST", api, "{}", map[string]string{"Content-Type": "text/plain"}); code != 415 {
		t.Errorf("text/plain POST: %d, want 415", code)
	}
	if b.reloads.Load() != 0 {
		t.Fatal("rejected requests must not reach the backend")
	}
	if code, _ := do(t, "POST", api, "{}", json); code != 200 || b.reloads.Load() != 1 {
		t.Errorf("same-origin POST: %d reloads=%d", code, b.reloads.Load())
	}
}

func TestPutConfig(t *testing.T) {
	s, b := startTest(t)
	hdr := map[string]string{"Content-Type": "application/json"}

	code, body := do(t, "PUT", s.URL()+"api/config", `{"server":{"type":"emby","address":"ftp://x"}}`, hdr)
	if code != 422 || !strings.Contains(body, "server.address") {
		t.Fatalf("invalid config: %d %s", code, body)
	}
	if _, err := os.Stat(b.path); !os.IsNotExist(err) {
		t.Fatal("invalid config must not be written")
	}

	valid := `{"server":{"type":"emby","address":"http://emby:8096","api_key":"k"},"players":{"default":"mpv"},
		"ui":{"enabled":true,"listen":"127.0.0.1:18096"},"update":{"enabled":true,"interval_hours":24}}`
	if code, body = do(t, "PUT", s.URL()+"api/config", valid, hdr); code != 200 {
		t.Fatalf("valid config: %d %s", code, body)
	}
	raw, err := os.ReadFile(b.path)
	if err != nil || !strings.Contains(string(raw), "address: http://emby:8096") {
		t.Fatalf("config not written: %v %s", err, raw)
	}
	if b.reloads.Load() != 1 {
		t.Fatal("save should trigger a reload")
	}

	if code, _ = do(t, "PUT", s.URL()+"api/config/raw", `{"yaml":"server: [broken"}`, hdr); code != 422 {
		t.Fatalf("broken raw yaml: %d", code)
	}
}

func TestStartRejectsNonLoopback(t *testing.T) {
	if _, err := Start("0.0.0.0:0", &fakeBackend{}, NewAuth(), slog.Default()); err == nil {
		t.Fatal("non-loopback listen should be refused")
	}
}

func TestPageRequiresLogin(t *testing.T) {
	s, b := startTest(t)
	anon := &http.Client{}
	get := func(c *http.Client, url string) int {
		resp, err := c.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := get(anon, s.URL()); code != 403 {
		t.Errorf("page without session: %d, want 403", code)
	}
	if code := get(anon, s.URL()+"api/config"); code != 401 {
		t.Errorf("api without session: %d, want 401", code)
	}
	if code := get(anon, s.URL()+"icons/classic.png"); code != 200 {
		t.Errorf("locked page assets should load: %d", code)
	}

	// A login link works exactly once.
	link := s.LoginURL()
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	if code := get(c, link); code != 200 {
		t.Fatalf("first login: %d", code)
	}
	if code := get(c, s.URL()+"api/status"); code != 200 {
		t.Fatalf("api with session: %d", code)
	}
	if code := get(&http.Client{}, link); code != 403 {
		t.Errorf("reused ticket: %d, want 403", code)
	}
	if b.reloads.Load() != 0 {
		t.Fatal("unexpected backend call")
	}
}

func TestLaunchKey(t *testing.T) {
	auth := NewAuth()
	s, err := Start("127.0.0.1:0", &fakeBackend{}, auth, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	launch := func(key string) (int, string) {
		req, _ := http.NewRequest("POST", s.URL()+"api/launch", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(LaunchKeyHeader, key)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	if code, _ := launch("wrong"); code != 403 {
		t.Errorf("wrong key: %d, want 403", code)
	}
	code, body := launch(auth.Key())
	if code != 200 || !strings.Contains(body, "/login?t=") {
		t.Fatalf("launch: %d %s", code, body)
	}
}

func TestSafeFragment(t *testing.T) {
	for in, want := range map[string]string{
		"#/settings": "#/settings", "#/item/82827": "#/item/82827",
		"": "", "//evil.example": "", "https://evil.example": "", "#evil": "", "/x": "",
	} {
		if got := safeFragment(in); got != want {
			t.Errorf("safeFragment(%q) = %q, want %q", in, got, want)
		}
	}
}
