package gowright

import (
	"fmt"
	"os/exec"
	"runtime"
)

// ============================================================================
// Driver — browser engine abstraction
// ============================================================================
//
// gowright natively uses Chromium via chromedp.
// This file provides detection helpers and stubs for multi-browser support,
// so tests can declare their preferred engine and skip gracefully when it is
// not available.

// BrowserEngine identifies the underlying browser engine.
type BrowserEngine string

const (
	EngineChromium BrowserEngine = "chromium"
	EngineFirefox  BrowserEngine = "firefox"
	EngineWebKit   BrowserEngine = "webkit"
)

// DriverInfo describes a detected browser installation.
type DriverInfo struct {
	Engine  BrowserEngine
	Path    string
	Version string
}

// chromiumCandidates returns common Chromium/Chrome executable names by OS.
func chromiumCandidates() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"chromium", "google-chrome",
		}
	case "windows":
		return []string{
			`C:\Program Files\Google\Chrome\Application\chrome.exe`,
			`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
			"chrome.exe",
		}
	default: // linux
		return []string{
			"google-chrome", "google-chrome-stable",
			"chromium-browser", "chromium",
			"/usr/bin/google-chrome", "/usr/bin/chromium-browser",
		}
	}
}

func firefoxCandidates() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{
			"/Applications/Firefox.app/Contents/MacOS/firefox",
			"firefox",
		}
	case "windows":
		return []string{
			`C:\Program Files\Mozilla Firefox\firefox.exe`,
			"firefox.exe",
		}
	default:
		return []string{"firefox", "/usr/bin/firefox"}
	}
}

func webkitCandidates() []string {
	// WebKit is only available on macOS natively via Safari/WebKitWebProcess.
	// On other platforms it requires playwright-specific webkit binaries.
	switch runtime.GOOS {
	case "darwin":
		return []string{"webkit2", "WebKitWebProcess"}
	default:
		return []string{"webkit2gtk-4.0"}
	}
}

func findExecutable(candidates []string) string {
	for _, c := range candidates {
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
		// Try the path directly if it looks absolute.
		if len(c) > 1 && (c[0] == '/' || c[1] == ':') {
			if _, err := exec.LookPath(c); err == nil {
				return c
			}
		}
	}
	return ""
}

// DetectBrowsers scans the system for available browser installations.
//
//	infos := gowright.DetectBrowsers()
//	for _, info := range infos {
//	    fmt.Printf("found %-10s → %s\n", info.Engine, info.Path)
//	}
func DetectBrowsers() []DriverInfo {
	var found []DriverInfo

	if p := findExecutable(chromiumCandidates()); p != "" {
		found = append(found, DriverInfo{Engine: EngineChromium, Path: p})
	}
	if p := findExecutable(firefoxCandidates()); p != "" {
		found = append(found, DriverInfo{Engine: EngineFirefox, Path: p})
	}
	if p := findExecutable(webkitCandidates()); p != "" {
		found = append(found, DriverInfo{Engine: EngineWebKit, Path: p})
	}
	return found
}

// RequireBrowser skips the test if the requested engine is not installed.
// This is a test-level guard so cross-browser tests degrade gracefully.
//
//	func TestFirefox(t *testing.T) {
//	    gowright.RequireBrowser(t, gowright.EngineFirefox)
//	    page := gowright.NewPage(t)
//	    // ...
//	}
func RequireBrowser(t interface {
	Skip(...interface{})
	Skipf(string, ...interface{})
}, engine BrowserEngine) {
	var candidates []string
	switch engine {
	case EngineChromium:
		candidates = chromiumCandidates()
	case EngineFirefox:
		candidates = firefoxCandidates()
	case EngineWebKit:
		candidates = webkitCandidates()
	default:
		t.Skipf("gowright: RequireBrowser: unknown engine %q", engine)
		return
	}
	if findExecutable(candidates) == "" {
		t.Skipf("gowright: RequireBrowser: %s not found on this system — skipping", engine)
	}
}

// LaunchWithEngine starts a browser using the given engine.
// Currently only EngineChromium is fully supported via chromedp.
// Firefox and WebKit return ErrEngineNotSupported — contributions welcome!
//
//	browser, err := gowright.LaunchWithEngine(gowright.EngineChromium, opts)
func LaunchWithEngine(engine BrowserEngine, opts ...LaunchOptions) (*Browser, error) {
	switch engine {
	case EngineChromium:
		return Launch(opts...)
	case EngineFirefox:
		return nil, fmt.Errorf(
			"gowright: LaunchWithEngine: Firefox support via geckodriver is not yet implemented. "+
				"Track progress at https://github.com/gowright/gowright/issues/firefox",
		)
	case EngineWebKit:
		return nil, fmt.Errorf(
			"gowright: LaunchWithEngine: WebKit support is not yet implemented. "+
				"Track progress at https://github.com/gowright/gowright/issues/webkit",
		)
	default:
		return nil, fmt.Errorf("gowright: LaunchWithEngine: unknown engine %q", engine)
	}
}
