package gowright

import (
	"encoding/base64"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// ============================================================================
// HTMLReporter — generates a self-contained HTML test report
// ============================================================================

// TestResult stores the outcome of a single test case.
type TestResult struct {
	Name       string
	Status     string // "pass" | "fail" | "skip"
	Duration   time.Duration
	Error      string
	Screenshot string // path to screenshot (embedded as base64 in the report)
	StartedAt  time.Time
}

// HTMLReporter collects test results and generates an HTML report.
// Wire it into a Suite via suite.UseReporter(r) or call r.Record() manually.
//
//	reporter := gowright.NewHTMLReporter("testdata/report.html")
//	// … wire into suite …
//	reporter.Generate()
type HTMLReporter struct {
	mu       sync.Mutex
	results  []TestResult
	outputPath string
	title    string
}

// NewHTMLReporter creates a reporter that will write the HTML to outputPath.
func NewHTMLReporter(outputPath string, title ...string) *HTMLReporter {
	t := "gowright Test Report"
	if len(title) > 0 && title[0] != "" {
		t = title[0]
	}
	return &HTMLReporter{outputPath: outputPath, title: t}
}

// Record adds a TestResult to the report. Thread-safe.
func (r *HTMLReporter) Record(result TestResult) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.results = append(r.results, result)
}

// WrapTest is a helper that records the result of a test function, including
// an optional page screenshot on failure.
//
//	reporter.WrapTest(t, page, func() {
//	    page.Goto("https://example.com")
//	    gowright.ExpectPage(t, page).ToHaveTitle("Example Domain")
//	})
func (r *HTMLReporter) WrapTest(t testing.TB, page *Page, fn func()) {
	t.Helper()
	start := time.Now()
	var screenshotPath string
	var errMsg string

	defer func() {
		status := "pass"
		if t.Failed() {
			status = "fail"
			if page != nil {
				dir := filepath.Dir(r.outputPath)
				_ = os.MkdirAll(filepath.Join(dir, "screenshots"), 0o755)
				screenshotPath = filepath.Join(dir, "screenshots", sanitiseName(t.Name())+".png")
				_ = page.Screenshot(screenshotPath)
			}
		}
		if t.Skipped() {
			status = "skip"
		}
		r.Record(TestResult{
			Name:       t.Name(),
			Status:     status,
			Duration:   time.Since(start),
			Error:      errMsg,
			Screenshot: screenshotPath,
			StartedAt:  start,
		})
	}()

	fn()
}

// Generate writes the HTML report to the configured output path.
func (r *HTMLReporter) Generate() error {
	r.mu.Lock()
	results := make([]TestResult, len(r.results))
	copy(results, r.results)
	r.mu.Unlock()

	pass, fail, skip := 0, 0, 0
	for _, res := range results {
		switch res.Status {
		case "pass":
			pass++
		case "fail":
			fail++
		case "skip":
			skip++
		}
	}

	type templateResult struct {
		TestResult
		ScreenshotB64 string
		DurationMs    int64
	}
	var tResults []templateResult
	for _, res := range results {
		tr := templateResult{TestResult: res, DurationMs: res.Duration.Milliseconds()}
		if res.Screenshot != "" {
			if data, err := os.ReadFile(res.Screenshot); err == nil {
				tr.ScreenshotB64 = base64.StdEncoding.EncodeToString(data)
			}
		}
		tResults = append(tResults, tr)
	}

	data := struct {
		Title     string
		Generated string
		Pass      int
		Fail      int
		Skip      int
		Total     int
		Results   []templateResult
	}{
		Title:     r.title,
		Generated: time.Now().Format("2006-01-02 15:04:05"),
		Pass:      pass, Fail: fail, Skip: skip,
		Total:   pass + fail + skip,
		Results: tResults,
	}

	tmpl := template.Must(template.New("report").Parse(htmlReportTemplate))

	if err := os.MkdirAll(filepath.Dir(r.outputPath), 0o755); err != nil {
		return fmt.Errorf("gowright: HTMLReporter: mkdir: %w", err)
	}
	f, err := os.Create(r.outputPath)
	if err != nil {
		return fmt.Errorf("gowright: HTMLReporter: create: %w", err)
	}
	defer f.Close()

	if err := tmpl.Execute(f, data); err != nil {
		return fmt.Errorf("gowright: HTMLReporter: render: %w", err)
	}
	return nil
}

func sanitiseName(name string) string {
	out := make([]byte, 0, len(name))
	for _, c := range []byte(name) {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' {
			out = append(out, c)
		} else {
			out = append(out, '_')
		}
	}
	return string(out)
}

const htmlReportTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.Title}}</title>
<style>
  :root{--pass:#22c55e;--fail:#ef4444;--skip:#f59e0b;--bg:#0f172a;--surface:#1e293b;--border:#334155;--text:#e2e8f0;--muted:#94a3b8}
  *{box-sizing:border-box;margin:0;padding:0}
  body{background:var(--bg);color:var(--text);font-family:'Segoe UI',system-ui,sans-serif;font-size:14px;padding:32px}
  h1{font-size:22px;font-weight:700;margin-bottom:4px}
  .meta{color:var(--muted);font-size:12px;margin-bottom:24px}
  .summary{display:flex;gap:12px;margin-bottom:24px}
  .badge{padding:8px 20px;border-radius:8px;font-weight:700;font-size:16px}
  .badge.pass{background:rgba(34,197,94,.15);color:var(--pass);border:1px solid rgba(34,197,94,.3)}
  .badge.fail{background:rgba(239,68,68,.15);color:var(--fail);border:1px solid rgba(239,68,68,.3)}
  .badge.skip{background:rgba(245,158,11,.15);color:var(--skip);border:1px solid rgba(245,158,11,.3)}
  .badge small{display:block;font-weight:400;font-size:11px;opacity:.8}
  table{width:100%;border-collapse:collapse}
  thead th{text-align:left;padding:10px 12px;background:var(--surface);border-bottom:2px solid var(--border);font-size:11px;text-transform:uppercase;letter-spacing:.05em;color:var(--muted)}
  tbody tr{border-bottom:1px solid var(--border)}
  tbody tr:hover{background:var(--surface)}
  td{padding:10px 12px;vertical-align:middle}
  .dot{display:inline-block;width:8px;height:8px;border-radius:50%;margin-right:6px}
  .dot.pass{background:var(--pass)}.dot.fail{background:var(--fail)}.dot.skip{background:var(--skip)}
  .dur{color:var(--muted);font-size:12px}
  .thumb{width:120px;height:70px;object-fit:cover;border-radius:4px;border:1px solid var(--border);cursor:pointer}
  dialog{background:var(--surface);border:1px solid var(--border);border-radius:12px;padding:0;max-width:90vw}
  dialog img{max-width:85vw;max-height:85vh;display:block}
  dialog::backdrop{background:rgba(0,0,0,.8)}
</style>
</head>
<body>
<h1>{{.Title}}</h1>
<p class="meta">Generated {{.Generated}} &middot; {{.Total}} tests</p>
<div class="summary">
  <div class="badge pass">{{.Pass}}<small>passed</small></div>
  <div class="badge fail">{{.Fail}}<small>failed</small></div>
  <div class="badge skip">{{.Skip}}<small>skipped</small></div>
</div>
<table>
<thead><tr><th>Status</th><th>Test</th><th>Duration</th><th>Screenshot</th></tr></thead>
<tbody>
{{range .Results}}
<tr>
  <td><span class="dot {{.Status}}"></span>{{.Status}}</td>
  <td>{{.Name}}{{if .Error}}<br><small style="color:#ef4444">{{.Error}}</small>{{end}}</td>
  <td class="dur">{{.DurationMs}}ms</td>
  <td>{{if .ScreenshotB64}}<img class="thumb" src="data:image/png;base64,{{.ScreenshotB64}}"
    onclick="document.getElementById('dlg').querySelector('img').src=this.src;document.getElementById('dlg').showModal()">{{end}}</td>
</tr>
{{end}}
</tbody>
</table>
<dialog id="dlg" onclick="this.close()"><img src="" alt="screenshot"></dialog>
</body></html>`
