package gowright

// ============================================================================
// Page Object Model (POM)
// ============================================================================
//
// The POM pattern keeps selectors and page interactions in dedicated structs,
// making tests more readable and selectors easy to maintain in one place.
//
// Usage:
//
//	type LoginPage struct {
//	    gowright.BasePage
//	}
//
//	func NewLoginPage(page *gowright.Page) *LoginPage {
//	    return &LoginPage{BasePage: gowright.NewBasePage(page, "/login")}
//	}
//
//	func (lp *LoginPage) Login(username, password string) *DashboardPage {
//	    lp.Locator("#email").Fill(username)
//	    lp.Locator("#password").Fill(password)
//	    lp.Locator(`button[type="submit"]`).Click()
//	    return NewDashboardPage(lp.Page())
//	}
//
//	func TestLogin(t *testing.T) {
//	    page := gowright.NewPage(t)
//	    login := NewLoginPage(page)
//	    login.Open()
//	    dashboard := login.Login("user@example.com", "secret")
//	    dashboard.AssertWelcome(t)
//	}

// BasePage is embedded in all Page Object structs to provide a consistent
// API for navigation and element access.
type BasePage struct {
	page *Page
	path string // URL path used by Open(), e.g. "/login"
}

// NewBasePage constructs a BasePage wrapping the given page.
// path is the URL path this page lives at (used by Open).
func NewBasePage(page *Page, path string) BasePage {
	return BasePage{page: page, path: path}
}

// Page returns the underlying *Page — useful for assertions.
func (b *BasePage) Page() *Page { return b.page }

// Open navigates to this page's path. Requires the base URL to be set via
// BasePage.WithBaseURL or directly by passing a full path.
//
//	login := NewLoginPage(page)
//	login.Open()   // navigates to "/login"
func (b *BasePage) Open() error {
	return b.page.Goto(b.path)
}

// OpenAt navigates to baseURL + b.path.
//
//	login.OpenAt("https://staging.example.com")
func (b *BasePage) OpenAt(baseURL string) error {
	return b.page.Goto(baseURL + b.path)
}

// Locator is a shorthand for page.Locator on the underlying page.
func (b *BasePage) Locator(selector string) *Locator {
	return b.page.Locator(selector)
}

// WaitForSelector is a shorthand for page.WaitForSelector.
func (b *BasePage) WaitForSelector(selector string) error {
	return b.page.WaitForSelector(selector)
}

// Screenshot captures the full page.
func (b *BasePage) Screenshot(path string) error {
	return b.page.Screenshot(path)
}

// ============================================================================
// PageObject interface — optional, for collections of heterogeneous pages
// ============================================================================

// PageObject is an optional interface that all POM structs may implement.
// It enables writing helpers that work with any page object.
type PageObject interface {
	// Page returns the underlying browser page.
	Page() *Page

	// Open navigates to the page's configured path.
	Open() error
}
