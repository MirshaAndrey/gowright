package gowright

import (
	"fmt"
	"time"

	"github.com/chromedp/chromedp"
)

// ============================================================================
// WaitForFunction
// ============================================================================

// WaitForFunctionOptions configures WaitForFunction behaviour.
type WaitForFunctionOptions struct {
	// Polling is the interval between evaluations (default: 100ms).
	Polling time.Duration

	// Timeout overrides the page-level timeout for this call.
	Timeout time.Duration
}

// WaitForFunction polls the given JavaScript expression until it returns a
// truthy value. The expression must evaluate to a boolean or a value that
// JavaScript coerces to true.
//
//	// Wait until an element has fully loaded its data
//	page.WaitForFunction(`document.querySelector("#results").children.length > 0`)
//
//	// With options
//	page.WaitForFunction(`window.appReady === true`,
//	    gowright.WaitForFunctionOptions{Polling: 200*time.Millisecond})
func (p *Page) WaitForFunction(jsExpr string, opts ...WaitForFunctionOptions) error {
	polling := 100 * time.Millisecond
	timeout := p.timeout

	if len(opts) > 0 {
		if opts[0].Polling > 0 {
			polling = opts[0].Polling
		}
		if opts[0].Timeout > 0 {
			timeout = opts[0].Timeout
		}
	}

	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		var result bool
		ctx, cancel := p.tctx()
		err := chromedp.Run(ctx, chromedp.Evaluate("!!("+jsExpr+")", &result))
		cancel()

		if err == nil && result {
			return nil
		}
		time.Sleep(polling)
	}

	return fmt.Errorf("gowright: WaitForFunction: timed out after %s — expression never became truthy:\n  %s",
		timeout, jsExpr)
}

// ============================================================================
// Poll — generic polling helper
// ============================================================================

// PollOptions configures Poll behaviour.
type PollOptions struct {
	// Interval between attempts (default: 250ms).
	Interval time.Duration

	// Timeout is the maximum time to wait (default: 30s).
	Timeout time.Duration

	// Message is included in the timeout error for easier debugging.
	Message string
}

// Poll repeatedly calls fn until it returns (true, nil) or the timeout
// expires. It is framework-agnostic and does not depend on a Page.
//
//	err := gowright.Poll(func() (bool, error) {
//	    resp, err := http.Get("https://myapi/health")
//	    if err != nil { return false, nil } // keep trying
//	    return resp.StatusCode == 200, nil
//	}, gowright.PollOptions{Interval: 500*time.Millisecond, Timeout: 10*time.Second})
func Poll(fn func() (bool, error), opts ...PollOptions) error {
	interval := 250 * time.Millisecond
	timeout := 30 * time.Second
	msg := ""

	if len(opts) > 0 {
		if opts[0].Interval > 0 {
			interval = opts[0].Interval
		}
		if opts[0].Timeout > 0 {
			timeout = opts[0].Timeout
		}
		msg = opts[0].Message
	}

	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		ok, err := fn()
		if err != nil {
			return fmt.Errorf("gowright: Poll: fn returned error: %w", err)
		}
		if ok {
			return nil
		}
		time.Sleep(interval)
	}

	if msg != "" {
		return fmt.Errorf("gowright: Poll: timeout after %s — %s", timeout, msg)
	}
	return fmt.Errorf("gowright: Poll: timeout after %s", timeout)
}

// PollPage is like Poll but the condition function receives the Page,
// making it convenient to query the DOM repeatedly.
//
//	err := gowright.PollPage(page, func(p *gowright.Page) (bool, error) {
//	    text, _ := p.Locator(".status").InnerText()
//	    return text == "Ready", nil
//	}, gowright.PollOptions{Interval: 200*time.Millisecond, Timeout: 5*time.Second})
func PollPage(page *Page, fn func(*Page) (bool, error), opts ...PollOptions) error {
	return Poll(func() (bool, error) { return fn(page) }, opts...)
}
