package gowright

import (
	"testing"
)

// ============================================================================
// Hooks — BeforeEach / AfterEach for Suite
// ============================================================================
//
// Hooks run around every page created by Suite.NewPage().
// They are useful for common setup (e.g. login, seeding data) and teardown
// (e.g. clearing caches, logging timings).
//
//	suite := gowright.NewSuite()
//
//	suite.BeforeEach(func(t testing.TB, page *gowright.Page) {
//	    page.FillLoginForm("admin@example.com", "secret", gowright.LoginFormOptions{
//	        URL: "https://example.com/login",
//	    })
//	})
//
//	suite.AfterEach(func(t testing.TB, page *gowright.Page) {
//	    t.Logf("test finished — current URL: %s", mustURL(page))
//	})

// HookFn is a function called before or after each test page.
type HookFn func(t testing.TB, page *Page)

// BeforeEach registers a function that is called after a new page is created
// but before the test body runs.
// Multiple calls append hooks; they run in registration order.
func (s *Suite) BeforeEach(fn HookFn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.beforeEach = append(s.beforeEach, fn)
}

// AfterEach registers a function that is called when the test ends
// (via t.Cleanup), before the page is closed.
// Multiple calls append hooks; they run in registration order.
func (s *Suite) AfterEach(fn HookFn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.afterEach = append(s.afterEach, fn)
}

// ClearHooks removes all registered before/after hooks.
func (s *Suite) ClearHooks() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.beforeEach = nil
	s.afterEach = nil
}

// runBeforeEach executes all beforeEach hooks in order.
func (s *Suite) runBeforeEach(t testing.TB, page *Page) {
	s.mu.Lock()
	hooks := make([]HookFn, len(s.beforeEach))
	copy(hooks, s.beforeEach)
	s.mu.Unlock()

	for _, fn := range hooks {
		fn(t, page)
	}
}

// runAfterEach executes all afterEach hooks in order.
func (s *Suite) runAfterEach(t testing.TB, page *Page) {
	s.mu.Lock()
	hooks := make([]HookFn, len(s.afterEach))
	copy(hooks, s.afterEach)
	s.mu.Unlock()

	for _, fn := range hooks {
		fn(t, page)
	}
}
