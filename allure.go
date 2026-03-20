package gowright

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// ============================================================================
// Allure Reporter
// ============================================================================
// Generates Allure-compatible result files in allure-results/ that can be
// visualised with:
//   allure serve allure-results
//   allure generate allure-results --clean -o allure-report

// AllureStatus mirrors Allure status values.
type AllureStatus string

const (
	AllureStatusPassed  AllureStatus = "passed"
	AllureStatusFailed  AllureStatus = "failed"
	AllureStatusBroken  AllureStatus = "broken"
	AllureStatusSkipped AllureStatus = "skipped"
	AllureStatusUnknown AllureStatus = "unknown"
)

// AllureLabel is a key/value metadata tag (e.g. suite, feature, story).
type AllureLabel struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// AllureAttachment links a file to a test result.
type AllureAttachment struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Type   string `json:"type"`
}

// AllureStep is a named sub-step within a test.
type AllureStep struct {
	Name        string            `json:"name"`
	Status      AllureStatus      `json:"status"`
	Start       int64             `json:"start"`
	Stop        int64             `json:"stop"`
	Attachments []AllureAttachment `json:"attachments,omitempty"`
}

// AllureParameter is a key/value pair shown in the Allure UI.
type AllureParameter struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// AllureResult is the JSON structure written to allure-results/{uuid}-result.json.
type AllureResult struct {
	UUID        string             `json:"uuid"`
	HistoryID   string             `json:"historyId,omitempty"`
	Name        string             `json:"name"`
	FullName    string             `json:"fullName"`
	Status      AllureStatus       `json:"status"`
	Start       int64              `json:"start"`
	Stop        int64              `json:"stop"`
	Labels      []AllureLabel      `json:"labels,omitempty"`
	Parameters  []AllureParameter  `json:"parameters,omitempty"`
	Steps       []AllureStep       `json:"steps,omitempty"`
	Attachments []AllureAttachment `json:"attachments,omitempty"`
	StatusDetails *AllureStatusDetails `json:"statusDetails,omitempty"`
}

// AllureStatusDetails holds failure message and trace.
type AllureStatusDetails struct {
	Message string `json:"message,omitempty"`
	Trace   string `json:"trace,omitempty"`
}

// AllureReporter writes Allure-compatible result files.
//
//	ar := gowright.NewAllureReporter("allure-results")
//	ar.Labels = []gowright.AllureLabel{{Name: "suite", Value: "Smoke"}}
//	// wire into Suite or call WrapTest manually
type AllureReporter struct {
	Dir    string
	Labels []AllureLabel // default labels applied to every result

	mu sync.Mutex
}

// NewAllureReporter creates a reporter that writes to dir.
func NewAllureReporter(dir string) *AllureReporter {
	return &AllureReporter{Dir: dir}
}

// WrapTest records the test outcome as an Allure result file.
// Pass page to attach a failure screenshot automatically.
//
//	ar.WrapTest(t, page, func() {
//	    page.Goto("https://example.com")
//	    gowright.ExpectPage(t, page).ToHaveTitle("Example Domain")
//	})
func (ar *AllureReporter) WrapTest(t testing.TB, page *Page, fn func()) {
	t.Helper()
	start := time.Now()
	startMs := start.UnixMilli()

	result := &AllureResult{
		UUID:     newUUID(),
		Name:     t.Name(),
		FullName: t.Name(),
		Start:    startMs,
		Labels:   append([]AllureLabel{}, ar.Labels...),
		Status:   AllureStatusUnknown,
	}

	fn()

	result.Stop = time.Now().UnixMilli()

	switch {
	case t.Failed():
		result.Status = AllureStatusFailed
		result.StatusDetails = &AllureStatusDetails{
			Message: fmt.Sprintf("Test %s failed", t.Name()),
		}
		if page != nil {
			if path, err := ar.attachScreenshot(result, page, t.Name()); err == nil {
				result.Attachments = append(result.Attachments, AllureAttachment{
					Name:   "failure screenshot",
					Source: filepath.Base(path),
					Type:   "image/png",
				})
			}
		}
	case t.Skipped():
		result.Status = AllureStatusSkipped
	default:
		result.Status = AllureStatusPassed
	}

	if err := ar.write(result); err != nil {
		t.Logf("gowright: AllureReporter: write failed: %v", err)
	}
}

// AddStep appends a step to an existing result file by UUID.
// Useful for manual step tracking inside tests.
func (ar *AllureReporter) AddStep(result *AllureResult, name string, status AllureStatus) {
	start := time.Now().UnixMilli()
	result.Steps = append(result.Steps, AllureStep{
		Name:   name,
		Status: status,
		Start:  start,
		Stop:   start + 1,
	})
}

// write serialises the result to allure-results/{uuid}-result.json.
func (ar *AllureReporter) write(result *AllureResult) error {
	if err := os.MkdirAll(ar.Dir, 0o755); err != nil {
		return fmt.Errorf("gowright: AllureReporter: mkdir: %w", err)
	}
	path := filepath.Join(ar.Dir, result.UUID+"-result.json")
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return fmt.Errorf("gowright: AllureReporter: marshal: %w", err)
	}
	return os.WriteFile(path, data, 0o644)
}

func (ar *AllureReporter) attachScreenshot(result *AllureResult, page *Page, name string) (string, error) {
	if err := os.MkdirAll(ar.Dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(ar.Dir, sanitiseName(name)+"-"+result.UUID+"-screenshot.png")
	if err := page.Screenshot(path); err != nil {
		return "", err
	}
	return path, nil
}

// ────────────────────────────────────────────
// minimal UUID v4 without external dependency
// ────────────────────────────────────────────

func newUUID() string {
	// RFC 4122 v4 UUID generated from crypto/rand.
	var b [16]byte
	f, _ := os.Open("/dev/urandom")
	if f != nil {
		_, _ = f.Read(b[:])
		f.Close()
	} else {
		// fallback: use timestamp + nanoseconds
		n := time.Now().UnixNano()
		for i := range b {
			b[i] = byte(n >> (uint(i) * 8))
		}
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
