package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// Open opens a URL or file with the desktop's default handler.
func Open(target string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		// url.dll avoids cmd.exe, so target is never parsed by a shell.
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", target)
	case "darwin":
		cmd = exec.Command("open", target)
	default:
		cmd = exec.Command("xdg-open", target)
	}
	return startDetached(cmd)
}

// OpenApp opens url in a standalone app window without an address bar
// (Chromium --app mode: Edge, which every Windows 10/11 has, or Chrome /
// Chromium). It falls back to the default browser when none is found.
func OpenApp(url string) error {
	if browser := findChromium(); browser != "" {
		cmd := exec.Command(browser, "--app="+url, "--window-size=1280,860", "--no-first-run")
		if err := startDetached(cmd); err == nil {
			return nil
		}
	}
	return Open(url)
}

func startDetached(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// findChromium returns the path of a Chromium-based browser, or "".
func findChromium() string {
	switch runtime.GOOS {
	case "windows":
		var candidates []string
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
			base := os.Getenv(env)
			if base == "" {
				continue
			}
			candidates = append(candidates,
				filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"),
				filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"),
			)
		}
		for _, c := range candidates {
			if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
				return c
			}
		}
	case "darwin":
		for _, c := range []string{
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		} {
			if _, err := os.Stat(c); err == nil {
				return c
			}
		}
	default:
		for _, name := range []string{"microsoft-edge", "google-chrome", "google-chrome-stable", "chromium", "chromium-browser"} {
			if p, err := exec.LookPath(name); err == nil {
				return p
			}
		}
	}
	return ""
}
