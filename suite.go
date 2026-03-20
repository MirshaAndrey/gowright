package gowright

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// ----------------------------------------------------------------------------
// TestOptions
// ----------------------------------------------------------------------------

// TestOptions configures a test suite.
type TestOptions struct {
	Headless            bool
	Timeout             time.Duration
	SlowMo              time.Duration
	ScreenshotOnFailure bool
	ScreenshotDir       string
}

func defaultTestOptions() TestOptions {
	headless := true
	if os.Getenv("GOWRIGHT_HEADLESS") == "false" {
		headless = false
	}
	return TestOptions{
		Headless:            headless,
		Timeout:             30 * time.Second,
		ScreenshotOnFailure: true,
		ScreenshotDir:       "testdata/screenshots",
	}
}

// ----------------------------------------------------------------------------
// Suite
// ----------------------------------------------------------------------------

// Suite manages a shared browser instance across multiple test cases.
// Hooks, reporters, and retry settings are attached here.
//
//	var suite *gowright.Suite
//
//	func TestMain(m *testing.M) {
//	    suite = gowright.NewSuite()
//	    suite.BeforeEach(func(t testing.TB, page *gowright.Page) { /* login */ })
//	    suite.UseHTMLReporter(gowright.NewHTMLReporter("testdata/report.html"))
//	    code := m.Run()
//	    suite.TearDown()
//	    os.Exit(code)
//	}
type Suite struct {
	opts       TestOptions
	browser    *Browser
	mu         sync.Mutex
	beforeEach []HookFn
	afterEach  []HookFn
	reporter   *HTMLReporter
	allure     *AllureReporter
}

// NewSuite creates a Suite with the given options (or sensible defaults).
func NewSuite(opts ...TestOptions) *Suite {
	o := defaultTestOptions()
	if len(opts) > 0 {
		o = opts[0]
	}
	browser, err := Launch(LaunchOptions{
		Headless: o.Headless,
		Timeout:  o.Timeout,
		SlowMo:   o.SlowMo,
	})
	if err != nil {
		panic("gowright.NewSuite: " + err.Error())
	}
	return &Suite{opts: o, browser: browser}
}

// UseHTMLReporter attaches an HTMLReporter; call reporter.Generate() in TearDown.
func (s *Suite) UseHTMLReporter(r *HTMLReporter) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reporter = r
}

// UseAllureReporter attaches an Allure reporter.
func (s *Suite) UseAllureReporter(r *AllureReporter) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.allure = r
}

// NewPage opens a fresh page, runs BeforeEach hooks, and registers cleanup
// (AfterEach hooks + reporters + screenshot on failure + page.Close).
func (s *Suite) NewPage(t testing.TB) *Page {
	t.Helper()

	page, err := s.browser.NewPage()
	if err != nil {
		t.Fatalf("gowright: Suite.NewPage: %v", err)
	}

	start := time.Now()
	s.runBeforeEach(t, page)

	t.Cleanup(func() {
		s.runAfterEach(t, page)

		status := "pass"
		screenshotPath := ""
		if t.Failed() {
			status = "fail"
			if s.opts.ScreenshotOnFailure {
				screenshotPath = s.captureFailureScreenshot(t, page)
			}
		} else if t.Skipped() {
			status = "skip"
		}

		s.mu.Lock()
		rep := s.reporter
		allure := s.allure
		s.mu.Unlock()

		if rep != nil {
			rep.Record(TestResult{
				Name:       t.Name(),
				Status:     status,
				Duration:   time.Since(start),
				Screenshot: screenshotPath,
				StartedAt:  start,
			})
		}

		if allure != nil {
			res := &AllureResult{
				UUID:     newUUID(),
				Name:     t.Name(),
				FullName: t.Name(),
				Start:    start.UnixMilli(),
				Stop:     time.Now().UnixMilli(),
				Labels:   append([]AllureLabel{}, allure.Labels...),
				Status:   AllureStatusPassed,
			}
			switch status {
			case "fail":
				res.Status = AllureStatusFailed
				if screenshotPath != "" {
					res.Attachments = append(res.Attachments, AllureAttachment{
						Name:   "failure screenshot",
						Source: filepath.Base(screenshotPath),
						Type:   "image/png",
					})
				}
			case "skip":
				res.Status = AllureStatusSkipped
			}
			_ = allure.write(res)
		}

		page.Close()
	})

	return page
}

// TearDown shuts down the browser. Call from TestMain after m.Run().
// If an HTMLReporter is attached, it generates the report automatically.
func (s *Suite) TearDown() {
	s.mu.Lock()
	rep := s.reporter
	s.mu.Unlock()

	if rep != nil {
		if err := rep.Generate(); err != nil {
			// Best-effort — don't panic in teardown.
			_ = err
		}
	}
	s.browser.Close()
}

func (s *Suite) captureFailureScreenshot(t testing.TB, page *Page) string {
	dir := s.opts.ScreenshotDir
	if dir == "" {
		dir = "testdata/screenshots"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ""
	}
	path := filepath.Join(dir, sanitiseName(t.Name())+".png")
	_ = page.Screenshot(path)
	t.Logf("gowright: screenshot saved → %s", path)
	return path
}

// ----------------------------------------------------------------------------
// Standalone NewPage (no shared Suite)
// ----------------------------------------------------------------------------

// NewPage launches a dedicated browser, opens a page, and registers t.Cleanup.
// Suitable for tests that don't need a shared browser instance.
//
//	func TestLogin(t *testing.T) {
//	    page := gowright.NewPage(t)
//	    page.Goto("https://myapp.com/login")
//	}
func NewPage(t testing.TB, opts ...TestOptions) *Page {
	t.Helper()
	o := defaultTestOptions()
	if len(opts) > 0 {
		o = opts[0]
	}
	browser, err := Launch(LaunchOptions{
		Headless: o.Headless,
		Timeout:  o.Timeout,
		SlowMo:   o.SlowMo,
	})
	if err != nil {
		t.Fatalf("gowright.NewPage: launch: %v", err)
	}
	page, err := browser.NewPage()
	if err != nil {
		browser.Close()
		t.Fatalf("gowright.NewPage: new page: %v", err)
	}
	t.Cleanup(func() {
		if t.Failed() && o.ScreenshotOnFailure {
			dir := o.ScreenshotDir
			if dir == "" {
				dir = "testdata/screenshots"
			}
			_ = os.MkdirAll(dir, 0o755)
			path := filepath.Join(dir, sanitiseName(t.Name())+".png")
			_ = page.Screenshot(path)
			t.Logf("gowright: screenshot saved → %s", path)
		}
		page.Close()
		browser.Close()
	})
	return page
}
