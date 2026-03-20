package gowright

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

// ============================================================================
// BrowserPool — parallel browser management
// ============================================================================

// BrowserPool manages a fixed set of browser instances for parallel tests.
// Each worker goroutine acquires a *Page from the pool, runs its test, then
// releases the page back.
//
// Usage with t.Parallel():
//
//	pool := gowright.NewBrowserPool(4, gowright.LaunchOptions{Headless: true})
//	defer pool.Close()
//
//	tests := []struct{ name, url string }{...}
//	for _, tc := range tests {
//	    tc := tc
//	    t.Run(tc.name, func(t *testing.T) {
//	        t.Parallel()
//	        page := pool.Acquire(t)
//	        defer pool.Release(page)
//	        page.Goto(tc.url)
//	        gowright.ExpectPage(t, page).ToHaveTitle(tc.name)
//	    })
//	}
type BrowserPool struct {
	browsers []*Browser
	pages    chan *poolPage
	mu       sync.Mutex
	opts     LaunchOptions
	size     int
}

type poolPage struct {
	page    *Page
	browser *Browser
}

// NewBrowserPool creates a pool with size parallel browser instances.
// Each browser is pre-warmed and ready to accept pages immediately.
func NewBrowserPool(size int, opts ...LaunchOptions) (*BrowserPool, error) {
	o := defaultLaunchOptions()
	if len(opts) > 0 {
		o = opts[0]
	}

	pool := &BrowserPool{
		opts:  o,
		size:  size,
		pages: make(chan *poolPage, size),
	}

	for i := 0; i < size; i++ {
		b, err := Launch(o)
		if err != nil {
			pool.Close()
			return nil, fmt.Errorf("gowright: BrowserPool: launch browser %d: %w", i, err)
		}
		pool.browsers = append(pool.browsers, b)

		p, err := b.NewPage()
		if err != nil {
			pool.Close()
			return nil, fmt.Errorf("gowright: BrowserPool: new page %d: %w", i, err)
		}
		pool.pages <- &poolPage{page: p, browser: b}
	}

	return pool, nil
}

// Acquire checks out a page from the pool, blocking until one is available.
// Always pair with Release or use AcquireWithTest for automatic cleanup.
//
// Timeout is the maximum time to wait for an available page (default: 60s).
func (pool *BrowserPool) Acquire(timeout ...time.Duration) (*Page, error) {
	t := 60 * time.Second
	if len(timeout) > 0 {
		t = timeout[0]
	}
	select {
	case pp := <-pool.pages:
		return pp.page, nil
	case <-time.After(t):
		return nil, fmt.Errorf("gowright: BrowserPool.Acquire: timeout after %s — no page available", t)
	}
}

// AcquireWithTest checks out a page and registers a Cleanup to release it
// when the test ends. The page is also reset (navigated to about:blank)
// between tests to avoid state leakage.
//
//	page := pool.AcquireWithTest(t)
//	page.Goto("https://example.com")
func (pool *BrowserPool) AcquireWithTest(t testing.TB) *Page {
	t.Helper()
	page, err := pool.Acquire()
	if err != nil {
		t.Fatalf("gowright: BrowserPool.AcquireWithTest: %v", err)
	}
	t.Cleanup(func() {
		// Reset state before returning to pool.
		_ = page.Goto("about:blank")
		pool.returnPage(page)
	})
	return page
}

// Release returns a page to the pool. The caller must not use the page after calling Release.
func (pool *BrowserPool) Release(page *Page) {
	pool.returnPage(page)
}

func (pool *BrowserPool) returnPage(page *Page) {
	// Find which browser owns this page and push it back.
	pool.pages <- &poolPage{page: page}
}

// Close shuts down all browsers in the pool.
func (pool *BrowserPool) Close() {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	// Drain pending pages first (non-blocking).
	for {
		select {
		case <-pool.pages:
		default:
			goto done
		}
	}
done:
	for _, b := range pool.browsers {
		b.Close()
	}
	pool.browsers = nil
}

// Size returns the number of browser slots in the pool.
func (pool *BrowserPool) Size() int { return pool.size }

// Available returns the number of pages currently available (not checked out).
func (pool *BrowserPool) Available() int { return len(pool.pages) }
