package gowright

import (
	"encoding/base64"
	"fmt"

	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/chromedp"
)

// ============================================================================
// Basic HTTP Authentication
// ============================================================================

// BasicAuth configures HTTP Basic Authentication for all requests made by
// the page. Call this before navigating to a protected resource.
//
//	page.BasicAuth("admin", "secret")
//	page.Goto("https://staging.example.com")
func (p *Page) BasicAuth(username, password string) error {
	creds := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))

	chromedp.ListenTarget(p.ctx, func(ev interface{}) {
		e, ok := ev.(*fetch.EventAuthRequired)
		if !ok {
			return
		}
		go func() {
			_ = chromedp.Run(p.ctx,
				fetch.ContinueWithAuth(e.RequestID, &fetch.AuthChallengeResponse{
					Response: fetch.AuthChallengeResponseResponseProvideCredentials,
					Username: username,
					Password: password,
				}),
			)
		}()
		_ = creds // keep reference alive
	})

	ctx, cancel := p.tctx()
	defer cancel()
	if err := chromedp.Run(ctx, fetch.Enable().WithHandleAuthRequests(true)); err != nil {
		return fmt.Errorf("gowright: BasicAuth: %w", err)
	}
	return nil
}

// ============================================================================
// Form Authentication
// ============================================================================

// LoginFormOptions describes the login form structure.
type LoginFormOptions struct {
	// URL to navigate to before filling the form.
	// If empty, assumes the page is already on the login page.
	URL string

	// UsernameSelector is the CSS selector for the username/email field.
	// Default: `input[name="username"], input[name="email"], input[type="email"]`
	UsernameSelector string

	// PasswordSelector is the CSS selector for the password field.
	// Default: `input[name="password"], input[type="password"]`
	PasswordSelector string

	// SubmitSelector is the CSS selector for the submit button.
	// Default: `button[type="submit"], input[type="submit"]`
	SubmitSelector string

	// WaitAfterSubmit is the selector to wait for after form submission,
	// confirming a successful login (e.g. a nav element or dashboard header).
	WaitAfterSubmit string
}

// FillLoginForm navigates to the login page (if URL is set), fills in the
// credentials, submits, and optionally waits for a post-login element.
//
//	page.FillLoginForm("admin@example.com", "secret", gowright.LoginFormOptions{
//	    URL:             "https://example.com/login",
//	    WaitAfterSubmit: ".dashboard-header",
//	})
func (p *Page) FillLoginForm(username, password string, opts LoginFormOptions) error {
	userSel := opts.UsernameSelector
	if userSel == "" {
		userSel = `input[name="username"], input[name="email"], input[type="email"]`
	}
	passSel := opts.PasswordSelector
	if passSel == "" {
		passSel = `input[name="password"], input[type="password"]`
	}
	submitSel := opts.SubmitSelector
	if submitSel == "" {
		submitSel = `button[type="submit"], input[type="submit"]`
	}

	if opts.URL != "" {
		if err := p.Goto(opts.URL); err != nil {
			return fmt.Errorf("gowright: FillLoginForm: goto: %w", err)
		}
	}

	if err := p.Locator(userSel).Fill(username); err != nil {
		return fmt.Errorf("gowright: FillLoginForm: fill username: %w", err)
	}
	if err := p.Locator(passSel).Fill(password); err != nil {
		return fmt.Errorf("gowright: FillLoginForm: fill password: %w", err)
	}

	done := p.WaitForNavigation()

	if err := p.Locator(submitSel).Click(); err != nil {
		return fmt.Errorf("gowright: FillLoginForm: submit: %w", err)
	}

	if err := <-done; err != nil {
		return fmt.Errorf("gowright: FillLoginForm: navigation: %w", err)
	}

	if opts.WaitAfterSubmit != "" {
		if err := p.WaitForSelector(opts.WaitAfterSubmit); err != nil {
			return fmt.Errorf("gowright: FillLoginForm: wait after submit: %w", err)
		}
	}
	return nil
}
