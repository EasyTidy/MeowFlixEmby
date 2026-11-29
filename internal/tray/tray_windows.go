//go:build windows

package tray

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"fyne.io/systray"

	"github.com/EasyTidy/MeowFlixEmby/internal/i18n"
)

var used atomic.Bool

type winTray struct {
	tooltip string

	mu      sync.Mutex
	status  *systray.MenuItem
	install *systray.MenuItem
	version string                       // shown in the install item
	labels  map[*systray.MenuItem]string // item -> Chinese label (i18n key)
	closed  bool
}

// Start shows the tray icon. The systray message loop runs on its own locked
// OS thread, so Start returns once the menu is built.
func Start(opts Options) (Tray, error) {
	if used.Swap(true) {
		return nil, ErrRestartRequired
	}
	t := &winTray{tooltip: opts.Tooltip}
	ready := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		systray.Run(func() { t.build(opts); close(ready) }, nil)
	}()
	select {
	case <-ready:
	case <-time.After(10 * time.Second):
		// The message loop never came up (e.g. no interactive desktop).
		systray.Quit()
		return nil, errTimeout
	}
	return t, nil
}

var errTimeout = errors.New("tray: timed out creating the tray icon")

func (t *winTray) build(opts Options) {
	systray.SetIcon(Icon(opts.Icon))
	systray.SetTitle(opts.Tooltip)
	systray.SetTooltip(opts.Tooltip)

	t.status = systray.AddMenuItem(opts.Tooltip, "")
	t.status.Disable()
	systray.AddSeparator()

	t.labels = map[*systray.MenuItem]string{}
	lang := i18n.Default()
	add := func(title string, fn func()) *systray.MenuItem {
		if fn == nil {
			return nil
		}
		item := systray.AddMenuItem(i18n.T(lang, title), "")
		t.labels[item] = title
		go func() {
			for range item.ClickedCh {
				fn()
			}
		}()
		return item
	}
	add("打开设置", opts.OnOpenSettings)
	t.install = add("安装新版本", opts.OnInstallUpdate)
	if t.install != nil {
		t.install.Hide()
	}
	add("检查更新", opts.OnCheckUpdate)
	add("重新加载配置", opts.OnReload)
	add("打开日志", opts.OnOpenLog)
	systray.AddSeparator()
	add("退出", opts.OnQuit)

	if fn := opts.OnOpenSettings; fn != nil {
		// Runs on the message-loop thread: never block it.
		systray.SetOnTapped(func() { go fn() })
	}
}

func (t *winTray) SetStatus(status string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	t.status.SetTitle(status)
	systray.SetTooltip(t.tooltip + " - " + status)
}

func (t *winTray) SetUpdate(version string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || t.install == nil {
		return
	}
	if version == "" {
		t.install.Hide()
		return
	}
	t.version = version
	t.install.SetTitle(i18n.T(i18n.Default(), "安装新版本 %s", version))
	t.install.Show()
}

func (t *winTray) Relabel(lang string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	for item, zh := range t.labels {
		if item == t.install && t.version != "" {
			item.SetTitle(i18n.T(lang, "安装新版本 %s", t.version))
			continue
		}
		item.SetTitle(i18n.T(lang, zh))
	}
}

func (t *winTray) SetIcon(style string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.closed {
		systray.SetIcon(Icon(style))
	}
}

func (t *winTray) Close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	t.closed = true
	systray.Quit()
}
