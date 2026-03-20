package gowright

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chromedp/cdproto/network"
	cdppage "github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// ============================================================================
// HAR (HTTP Archive) capture
// ============================================================================

// HARCreator describes the tool that created the archive.
type HARCreator struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// HARRequest holds HTTP request data.
type HARRequest struct {
	Method      string            `json:"method"`
	URL         string            `json:"url"`
	HTTPVersion string            `json:"httpVersion"`
	Headers     []HARNameValue    `json:"headers"`
	QueryString []HARNameValue    `json:"queryString"`
	PostData    *HARPostData      `json:"postData,omitempty"`
	HeadersSize int               `json:"headersSize"`
	BodySize    int               `json:"bodySize"`
}

// HARResponse holds HTTP response data.
type HARResponse struct {
	Status      int            `json:"status"`
	StatusText  string         `json:"statusText"`
	HTTPVersion string         `json:"httpVersion"`
	Headers     []HARNameValue `json:"headers"`
	Content     HARContent     `json:"content"`
	RedirectURL string         `json:"redirectURL"`
	HeadersSize int            `json:"headersSize"`
	BodySize    int64          `json:"bodySize"`
}

// HARContent describes the response body.
type HARContent struct {
	Size     int64  `json:"size"`
	MimeType string `json:"mimeType"`
}

// HARTimings holds phase timing in milliseconds.
type HARTimings struct {
	Send    float64 `json:"send"`
	Wait    float64 `json:"wait"`
	Receive float64 `json:"receive"`
}

// HARNameValue is a generic key/value pair.
type HARNameValue struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// HARPostData holds POST body data.
type HARPostData struct {
	MimeType string `json:"mimeType"`
	Text     string `json:"text"`
}

// HAREntry is a single request/response pair.
type HAREntry struct {
	StartedDateTime string      `json:"startedDateTime"`
	Time            float64     `json:"time"`
	Request         HARRequest  `json:"request"`
	Response        HARResponse `json:"response"`
	Timings         HARTimings  `json:"timings"`
}

// HARLog is the top-level HAR log object.
type HARLog struct {
	Version string     `json:"version"`
	Creator HARCreator `json:"creator"`
	Entries []HAREntry `json:"entries"`
}

// HAR is the root HAR document.
type HAR struct {
	Log HARLog `json:"log"`
}

// NetworkCapture attaches to a page and records all HTTP traffic.
// Obtain one via page.CaptureNetwork().
type NetworkCapture struct {
	mu       sync.Mutex
	entries  []HAREntry
	pending  map[network.RequestID]*HAREntry
	pendingMu sync.Mutex
}

// CaptureNetwork enables network recording for the page.
// Call before navigating to capture all traffic.
//
//	cap := page.CaptureNetwork()
//	page.Goto("https://example.com")
//	har := cap.HAR()
//	cap.SaveHAR("trace.har")
func (p *Page) CaptureNetwork() *NetworkCapture {
	cap := &NetworkCapture{
		pending: make(map[network.RequestID]*HAREntry),
	}

	chromedp.ListenTarget(p.ctx, func(ev interface{}) {
		switch e := ev.(type) {

		case *network.EventRequestWillBeSent:
			entry := &HAREntry{
				StartedDateTime: time.Now().UTC().Format(time.RFC3339Nano),
				Request: HARRequest{
					Method:      e.Request.Method,
					URL:         e.Request.URL,
					HTTPVersion: "HTTP/1.1",
					BodySize:    -1,
					HeadersSize: -1,
				},
			}
			for k, v := range e.Request.Headers {
				entry.Request.Headers = append(entry.Request.Headers,
					HARNameValue{Name: k, Value: fmt.Sprintf("%v", v)})
			}
			if e.Request.PostData != "" {
				entry.Request.PostData = &HARPostData{Text: e.Request.PostData}
			}
			cap.pendingMu.Lock()
			cap.pending[e.RequestID] = entry
			cap.pendingMu.Unlock()

		case *network.EventResponseReceived:
			cap.pendingMu.Lock()
			entry, ok := cap.pending[e.RequestID]
			cap.pendingMu.Unlock()
			if !ok {
				return
			}
			entry.Response = HARResponse{
				Status:      int(e.Response.Status),
				StatusText:  e.Response.StatusText,
				HTTPVersion: "HTTP/1.1",
				HeadersSize: -1,
				BodySize:    -1,
				Content: HARContent{
					MimeType: e.Response.MimeType,
				},
			}
			for k, v := range e.Response.Headers {
				entry.Response.Headers = append(entry.Response.Headers,
					HARNameValue{Name: k, Value: fmt.Sprintf("%v", v)})
			}

		case *network.EventLoadingFinished:
			cap.pendingMu.Lock()
			entry, ok := cap.pending[e.RequestID]
			delete(cap.pending, e.RequestID)
			cap.pendingMu.Unlock()
			if !ok {
				return
			}
			entry.Response.BodySize = int64(e.EncodedDataLength)
			entry.Response.Content.Size = int64(e.EncodedDataLength)
			cap.mu.Lock()
			cap.entries = append(cap.entries, *entry)
			cap.mu.Unlock()
		}
	})

	// Enable network events.
	_ = chromedp.Run(p.ctx, network.Enable())
	return cap
}

// Entries returns a snapshot of captured entries so far.
func (c *NetworkCapture) Entries() []HAREntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]HAREntry, len(c.entries))
	copy(out, c.entries)
	return out
}

// HAR builds the HAR document from captured traffic.
func (c *NetworkCapture) HAR() HAR {
	return HAR{
		Log: HARLog{
			Version: "1.2",
			Creator: HARCreator{Name: "gowright", Version: "1.0"},
			Entries: c.Entries(),
		},
	}
}

// SaveHAR serialises the captured traffic to a HAR file.
//
//	cap.SaveHAR("testdata/trace.har")
func (c *NetworkCapture) SaveHAR(path string) error {
	data, err := json.MarshalIndent(c.HAR(), "", "  ")
	if err != nil {
		return fmt.Errorf("gowright: SaveHAR: marshal: %w", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("gowright: SaveHAR: write %q: %w", path, err)
	}
	return nil
}

// FilterByURL returns only entries whose URL contains the given substring.
func (c *NetworkCapture) FilterByURL(sub string) []HAREntry {
	var out []HAREntry
	for _, e := range c.Entries() {
		if strings.Contains(e.Request.URL, sub) {
			out = append(out, e)
		}
	}
	return out
}

// ============================================================================
// Navigation waits
// ============================================================================

// WaitForNavigation waits for a full page load event after a user action
// (e.g. clicking a link). Set up the listener BEFORE triggering navigation.
//
//	done := page.WaitForNavigation()
//	page.Locator("a.next").Click()
//	if err := <-done; err != nil { t.Fatal(err) }
func (p *Page) WaitForNavigation() <-chan error {
	ch := make(chan error, 1)

	chromedp.ListenTarget(p.ctx, func(ev interface{}) {
		if _, ok := ev.(*cdppage.EventLoadEventFired); ok {
			select {
			case ch <- nil:
			default:
			}
		}
	})

	go func() {
		select {
		case <-ch:
			// already sent
		case <-time.After(p.timeout):
			select {
			case ch <- fmt.Errorf("gowright: WaitForNavigation: timeout after %s", p.timeout):
			default:
			}
		}
	}()

	return ch
}

// ============================================================================
// Network idle
// ============================================================================

// WaitForNetworkIdle waits until no network requests are in-flight for at
// least the given idle duration.
//
//	page.Goto("https://example.com")
//	page.WaitForNetworkIdle(500 * time.Millisecond)
func (p *Page) WaitForNetworkIdle(idle time.Duration) error {
	var inflight int64

	type activityTime struct {
		mu sync.Mutex
		t  time.Time
	}
	last := &activityTime{t: time.Now()}

	chromedp.ListenTarget(p.ctx, func(ev interface{}) {
		switch ev.(type) {
		case *network.EventRequestWillBeSent:
			atomic.AddInt64(&inflight, 1)
			last.mu.Lock()
			last.t = time.Now()
			last.mu.Unlock()

		case *network.EventLoadingFinished, *network.EventLoadingFailed:
			if n := atomic.AddInt64(&inflight, -1); n < 0 {
				atomic.StoreInt64(&inflight, 0)
			}
			last.mu.Lock()
			last.t = time.Now()
			last.mu.Unlock()
		}
	})

	if err := chromedp.Run(p.ctx, network.Enable()); err != nil {
		return fmt.Errorf("gowright: WaitForNetworkIdle: enable network: %w", err)
	}

	deadline := time.Now().Add(p.timeout)
	for time.Now().Before(deadline) {
		last.mu.Lock()
		since := time.Since(last.t)
		last.mu.Unlock()

		if atomic.LoadInt64(&inflight) == 0 && since >= idle {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("gowright: WaitForNetworkIdle: timeout after %s", p.timeout)
}

// ============================================================================
// Wait for specific response
// ============================================================================

// WaitForResponse waits for an HTTP response whose URL contains urlMatch.
// Set up the listener BEFORE triggering the request.
//
//	resp := page.WaitForResponse("/api/user")
//	page.Locator("button#save").Click()
//	entry, err := <-resp
func (p *Page) WaitForResponse(urlMatch string) <-chan HAREntry {
	ch := make(chan HAREntry, 1)

	chromedp.ListenTarget(p.ctx, func(ev interface{}) {
		e, ok := ev.(*network.EventResponseReceived)
		if !ok {
			return
		}
		if !strings.Contains(e.Response.URL, urlMatch) {
			return
		}
		entry := HAREntry{
			StartedDateTime: time.Now().UTC().Format(time.RFC3339Nano),
			Request:         HARRequest{URL: e.Response.URL, Method: "GET"},
			Response: HARResponse{
				Status:     int(e.Response.Status),
				StatusText: e.Response.StatusText,
				Content:    HARContent{MimeType: e.Response.MimeType},
			},
		}
		select {
		case ch <- entry:
		default:
		}
	})

	if err := chromedp.Run(p.ctx, network.Enable()); err != nil {
		close(ch)
	}
	return ch
}
