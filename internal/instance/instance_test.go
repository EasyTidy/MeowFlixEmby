package instance

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"testing"

	"github.com/EasyTidy/MeowFlixEmby/internal/ui"
	"github.com/EasyTidy/MeowFlixEmby/internal/update"
)

func TestRecordRoundTrip(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "meowflix.yaml")
	if _, err := Read(cfg); err == nil {
		t.Fatal("no record expected yet")
	}
	rec := Record{PID: 4242, URL: "http://127.0.0.1:1/", Key: "k", Config: cfg}
	if err := Write(cfg, rec); err != nil {
		t.Fatal(err)
	}
	got, err := Read(cfg)
	if err != nil || got.PID != 4242 || got.Key != "k" {
		t.Fatalf("read back %+v, %v", got, err)
	}
	Remove(cfg, 1) // someone else's pid: kept
	if _, err := Read(cfg); err != nil {
		t.Fatal("record of another pid must be kept")
	}
	Remove(cfg, 4242)
	if _, err := os.Stat(Path(cfg)); !os.IsNotExist(err) {
		t.Fatal("record should be removed")
	}
}

func TestOpenSettingsStaleRecord(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "meowflix.yaml")
	if err := OpenSettings(context.Background(), cfg); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("no record: %v", err)
	}
	// A pid that cannot exist: the record is stale.
	_ = Write(cfg, Record{PID: 1 << 30, URL: "http://127.0.0.1:1/", Key: "k"})
	if err := OpenSettings(context.Background(), cfg); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("stale record: %v", err)
	}
	if !Alive(os.Getpid()) {
		t.Fatal("own process should be alive")
	}
}

type nopBackend struct{ path string }

func (b nopBackend) Status() ui.Status                                   { return ui.Status{} }
func (b nopBackend) ConfigPath() string                                  { return b.path }
func (b nopBackend) Reload()                                             {}
func (b nopBackend) CheckUpdate(context.Context) (*update.Result, error) { return nil, nil }
func (b nopBackend) InstallUpdate(context.Context) error                 { return nil }

// The double-clicked exe reads the record and trades the key for a login
// link that the running daemon's settings server accepts.
func TestRequestLoginAgainstServer(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "meowflix.yaml")
	auth := ui.NewAuth()
	srv, err := ui.Start("127.0.0.1:0", nopBackend{cfg}, auth, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	if err := Write(cfg, Record{PID: os.Getpid(), URL: srv.URL(), Key: auth.Key()}); err != nil {
		t.Fatal(err)
	}
	rec, err := Read(cfg)
	if err != nil {
		t.Fatal(err)
	}
	link, err := requestLogin(context.Background(), rec)
	if err != nil {
		t.Fatal(err)
	}
	jar, _ := cookiejar.New(nil)
	resp, err := (&http.Client{Jar: jar}).Get(link)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || resp.Request.URL.Path != "/" {
		t.Fatalf("login link: %d %s", resp.StatusCode, resp.Request.URL)
	}

	rec.Key = "forged"
	if _, err := requestLogin(context.Background(), rec); err == nil {
		t.Fatal("a wrong key must not yield a login link")
	}
}

func TestOpenSettingsDeadListenerMeansNotRunning(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "meowflix.yaml")
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	url := "http://" + ln.Addr().String() + "/"
	ln.Close() // nothing listens any more
	// Our own parent process is alive but is not a daemon.
	_ = Write(cfg, Record{PID: os.Getppid(), URL: url, Key: "k"})
	if err := OpenSettings(context.Background(), cfg); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("want ErrNotRunning, got %v", err)
	}
}
