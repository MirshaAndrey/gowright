package gowright_test

import (
	"os"
	"testing"
	"time"

	"github.com/gowright/gowright"
)

var (
	suite    *gowright.Suite
	reporter *gowright.HTMLReporter
	allure   *gowright.AllureReporter
)

func TestMain(m *testing.M) {
	cfg, err := gowright.LoadConfig("")
	if err != nil {
		panic(err)
	}

	suite = gowright.NewSuiteFromConfig(cfg)

	if cfg.Reporters.HTML.Enabled {
		reporter = gowright.NewHTMLReporter(cfg.Reporters.HTML.Output, cfg.Reporters.HTML.Title)
		suite.UseHTMLReporter(reporter)
	}
	if cfg.Reporters.Allure.Enabled {
		allure = gowright.NewAllureReporter(cfg.Reporters.Allure.OutputDir)
		allure.Labels = []gowright.AllureLabel{
			{Name: "suite", Value: "E2E"},
			{Name: "framework", Value: "gowright"},
		}
		suite.UseAllureReporter(allure)
	}

	suite.BeforeEach(func(t testing.TB, page *gowright.Page) {
		_ = page // add common setup here, e.g. inject auth token
	})

	suite.AfterEach(func(t testing.TB, page *gowright.Page) {
		if url, err := page.URL(); err == nil {
			t.Logf("final URL: %s", url)
		}
	})

	code := m.Run()
	suite.TearDown()
	os.Exit(code)
}

func TestNetworkCapture(t *testing.T) {
	page := suite.NewPage(t)
	cap := page.CaptureNetwork()
	if err := page.Goto("https://example.com"); err != nil {
		t.Fatal(err)
	}
	entries := cap.FilterByURL("example.com")
	if len(entries) == 0 {
		t.Fatal("expected network entries")
	}
	t.Logf("captured %d request(s)", len(entries))
	_ = cap.SaveHAR("testdata/example.har")
}

func TestNetworkIdle(t *testing.T) {
	page := suite.NewPage(t)
	if err := page.Goto("https://example.com"); err != nil {
		t.Fatal(err)
	}
	if err := page.WaitForNetworkIdle(500 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	gowright.ExpectPage(t, page).ToHaveTitle("Example Domain")
}

func TestWaitForFunction(t *testing.T) {
	page := suite.NewPage(t)
	if err := page.Goto("https://example.com"); err != nil {
		t.Fatal(err)
	}
	err := page.WaitForFunction(
		`document.readyState === "complete"`,
		gowright.WaitForFunctionOptions{Polling: 100 * time.Millisecond},
	)
	if err != nil {
		t.Fatal(err)
	}
}

func TestPoll(t *testing.T) {
	page := suite.NewPage(t)
	if err := page.Goto("https://example.com"); err != nil {
		t.Fatal(err)
	}
	err := gowright.PollPage(page, func(p *gowright.Page) (bool, error) {
		count, err := p.Locator("h1").Count()
		return count > 0, err
	}, gowright.PollOptions{Interval: 200 * time.Millisecond, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
}

func TestVideoRecording(t *testing.T) {
	page := suite.NewPage(t)
	rec, err := page.StartRecording("testdata/recordings/example")
	if err != nil {
		t.Fatal(err)
	}
	if err := page.Goto("https://example.com"); err != nil {
		rec.Stop()
		t.Fatal(err)
	}
	page.WaitForTimeout(500 * time.Millisecond)
	frames, err := rec.Stop()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("recorded %d frames → combine with: ffmpeg -r 10 -i frame_%%04d.png output.mp4", len(frames))
}

func TestElementScreenshot(t *testing.T) {
	page := suite.NewPage(t)
	if err := page.Goto("https://example.com"); err != nil {
		t.Fatal(err)
	}
	_ = os.MkdirAll("testdata/screenshots", 0o755)
	if err := page.Locator("h1").Screenshot("testdata/screenshots/h1.png"); err != nil {
		t.Fatal(err)
	}
}

func TestSnapshot(t *testing.T) {
	page := suite.NewPage(t)
	if err := page.Goto("https://example.com"); err != nil {
		t.Fatal(err)
	}
	gowright.SnapshotMatch(t, "example-home", page, gowright.SnapshotOptions{Threshold: 0.5})
}

func TestFlakyWithRetry(t *testing.T) {
	gowright.RetryWithPage(t, suite, func(t testing.TB, page *gowright.Page) {
		if err := page.Goto("https://example.com"); err != nil {
			t.Fatalf("navigation failed: %v", err)
		}
		gowright.ExpectLocator(t, page.Locator("h1")).ToHaveText("Example Domain")
	}, gowright.RetryOptions{MaxAttempts: 3, Delay: 500 * time.Millisecond})
}

func TestParallel(t *testing.T) {
	pool, err := gowright.NewBrowserPool(3, gowright.LaunchOptions{Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	for i := 0; i < 3; i++ {
		t.Run("worker", func(t *testing.T) {
			t.Parallel()
			page := pool.AcquireWithTest(t)
			if err := page.Goto("https://example.com"); err != nil {
				t.Fatal(err)
			}
			gowright.ExpectPage(t, page).ToHaveTitle("Example Domain")
		})
	}
}

// Page Object Model example.
type ExamplePage struct{ gowright.BasePage }

func NewExamplePage(page *gowright.Page) *ExamplePage {
	return &ExamplePage{BasePage: gowright.NewBasePage(page, "https://example.com")}
}
func (ep *ExamplePage) Heading() *gowright.Locator    { return ep.Locator("h1") }
func (ep *ExamplePage) MoreInfoLink() *gowright.Locator { return ep.Locator("a") }

func TestPageObjectModel(t *testing.T) {
	page := suite.NewPage(t)
	ex := NewExamplePage(page)
	if err := ex.Open(); err != nil {
		t.Fatal(err)
	}
	gowright.ExpectLocator(t, ex.Heading()).ToHaveText("Example Domain")
	gowright.ExpectLocator(t, ex.MoreInfoLink()).ToBeVisible()
}

func TestDetectBrowsers(t *testing.T) {
	browsers := gowright.DetectBrowsers()
	if len(browsers) == 0 {
		t.Fatal("no browsers detected")
	}
	for _, b := range browsers {
		t.Logf("found %-10s → %s", b.Engine, b.Path)
	}
}
