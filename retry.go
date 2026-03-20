package gowright

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// ============================================================================
// Retry — flaky test mitigation
// ============================================================================

// RetryOptions configures retry behaviour.
type RetryOptions struct {
	// MaxAttempts is the total number of tries including the first (default: 3).
	MaxAttempts int

	// Delay between attempts (default: 500ms).
	Delay time.Duration

	// ResetPage creates a fresh page before each retry attempt when true.
	// Requires a Suite; ignored when used with standalone Retry().
	ResetPage bool
}

// Retry runs fn up to opts.MaxAttempts times until it does not call t.Fail()
// or t.Fatal(). On final failure the original error is propagated.
//
// This is a test-level helper — it does NOT use subtests so the outer test
// will be marked as failed only if all attempts fail.
//
//	gowright.Retry(t, func(t testing.TB) {
//	    page := suite.NewPage(t)
//	    page.Goto("https://flaky-service.example.com")
//	    gowright.ExpectPage(t, page).ToHaveTitle("Dashboard")
//	})
func Retry(t testing.TB, fn func(t testing.TB), opts ...RetryOptions) {
	t.Helper()

	o := RetryOptions{MaxAttempts: 3, Delay: 500 * time.Millisecond}
	if len(opts) > 0 {
		if opts[0].MaxAttempts > 0 {
			o.MaxAttempts = opts[0].MaxAttempts
		}
		if opts[0].Delay > 0 {
			o.Delay = opts[0].Delay
		}
	}

	var lastErrors []string

	for attempt := 1; attempt <= o.MaxAttempts; attempt++ {
		// Use a sub-recorder to capture failures without propagating immediately.
		rec := &failRecorder{TB: t, name: fmt.Sprintf("%s#attempt%d", t.Name(), attempt)}

		_retryInner(fn, rec)

		if !rec.failed {
			if attempt > 1 {
				t.Logf("gowright: Retry: passed on attempt %d/%d", attempt, o.MaxAttempts)
			}
			return
		}

		msg := strings.Join(rec.messages, "; ")
		lastErrors = append(lastErrors, fmt.Sprintf("[attempt %d] %s", attempt, msg))
		t.Logf("gowright: Retry: attempt %d/%d failed: %s", attempt, o.MaxAttempts, msg)

		if attempt < o.MaxAttempts {
			time.Sleep(o.Delay)
		}
	}

	// All attempts failed — propagate to the real test.
	t.Fatalf("gowright: Retry: all %d attempts failed:\n  %s",
		o.MaxAttempts, strings.Join(lastErrors, "\n  "))
}

// RetryWithPage is like Retry but creates a fresh page before each attempt
// via the provided Suite, so state doesn't leak between retries.
//
//	gowright.RetryWithPage(t, suite, func(t testing.TB, page *gowright.Page) {
//	    page.Goto("https://flaky-service.example.com")
//	    gowright.ExpectPage(t, page).ToHaveTitle("Dashboard")
//	}, gowright.RetryOptions{MaxAttempts: 3})
func RetryWithPage(t testing.TB, suite *Suite, fn func(t testing.TB, page *Page), opts ...RetryOptions) {
	t.Helper()
	Retry(t, func(inner testing.TB) {
		page := suite.NewPage(inner)
		fn(inner, page)
	}, opts...)
}

// ============================================================================
// failRecorder — a thin testing.TB wrapper that records failures
// ============================================================================

type failRecorder struct {
	testing.TB
	name     string
	failed   bool
	messages []string
}

func (r *failRecorder) Helper() { r.TB.Helper() }
func (r *failRecorder) Name() string { return r.name }

func (r *failRecorder) Fail() {
	r.failed = true
}

func (r *failRecorder) FailNow() {
	r.failed = true
	// We can't actually stop execution without panic; use a sentinel panic
	// that Retry recovers from.
	panic(retryAbort{})
}

func (r *failRecorder) Fatal(args ...interface{}) {
	r.messages = append(r.messages, fmt.Sprint(args...))
	r.FailNow()
}

func (r *failRecorder) Fatalf(format string, args ...interface{}) {
	r.messages = append(r.messages, fmt.Sprintf(format, args...))
	r.FailNow()
}

func (r *failRecorder) Error(args ...interface{}) {
	r.messages = append(r.messages, fmt.Sprint(args...))
	r.Fail()
}

func (r *failRecorder) Errorf(format string, args ...interface{}) {
	r.messages = append(r.messages, fmt.Sprintf(format, args...))
	r.Fail()
}

func (r *failRecorder) Log(args ...interface{})                 { r.TB.Log(args...) }
func (r *failRecorder) Logf(f string, args ...interface{})      { r.TB.Logf(f, args...) }
func (r *failRecorder) Skip(args ...interface{})                { r.TB.Skip(args...) }
func (r *failRecorder) Skipf(f string, args ...interface{})     { r.TB.Skipf(f, args...) }
func (r *failRecorder) SkipNow()                                { r.TB.SkipNow() }
func (r *failRecorder) Skipped() bool                           { return r.TB.Skipped() }
func (r *failRecorder) Failed() bool                            { return r.failed }
func (r *failRecorder) Cleanup(fn func())                       { r.TB.Cleanup(fn) }
func (r *failRecorder) TempDir() string                         { return r.TB.TempDir() }

// retryAbort is a sentinel panic value used by FailNow to abort a test attempt.
type retryAbort struct{}

// wrapRetry wraps fn to recover retryAbort panics.
func init() {
	// Patch Retry to recover panics from FailNow.
	_retryInner = func(fn func(testing.TB), rec *failRecorder) {
		defer func() {
			if r := recover(); r != nil {
				if _, ok := r.(retryAbort); !ok {
					panic(r) // re-raise genuine panics
				}
			}
		}()
		fn(rec)
	}
}

var _retryInner func(func(testing.TB), *failRecorder)
