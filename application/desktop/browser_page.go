package main

import (
	"fmt"

	"github.com/egoist/mygo"
)

func (a *app) ownsBrowser(s *session, view *mygo.WebView) bool {
	return !a.shuttingDown && s != nil && view != nil && s.browserTabs.View == view && a.sessionByID(s.ID) == s
}

func (a *app) invalidateBrowser() {
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *app) ensureBrowserView(s *session) (*mygo.WebView, error) {
	if a.shuttingDown || a.win == nil {
		return nil, fmt.Errorf("Browser is unavailable in this window")
	}
	if s.browserTabs.View != nil {
		return s.browserTabs.View, nil
	}
	view, err := createBrowserView(a.win)
	if err != nil {
		return nil, err
	}
	s.browserTabs.View = view
	page := view.Page()
	offNavigate := page.OnDidNavigate(func(rawURL string) {
		a.browserNavigated(s, view, rawURL)
	})
	offFail := page.OnDidFailLoad(func(err *mygo.LoadError) {
		a.browserLoadFailed(s, view, err)
	})
	offFinish := page.OnDidFinishLoad(func() {
		if a.ownsBrowser(s, view) {
			a.invalidateBrowser()
		}
	})
	s.browserTabs.dispose = func() {
		offNavigate()
		offFail()
		offFinish()
		view.Destroy()
	}
	return view, nil
}

func (a *app) browserNavigated(s *session, view *mygo.WebView, rawURL string) {
	if !a.ownsBrowser(s, view) || rawURL == "about:blank" || rawURL == "about:" {
		return
	}
	tabs := &s.browserTabs
	tabs.CommittedURL = rawURL
	tabs.HasPage = true
	tabs.Error = ""
	if !tabs.Editing {
		tabs.Address = rawURL
	}
	a.invalidateBrowser()
}

func (a *app) browserLoadFailed(s *session, view *mygo.WebView, err *mygo.LoadError) {
	if !a.ownsBrowser(s, view) || err == nil {
		return
	}
	s.browserTabs.Error = err.Error()
	a.invalidateBrowser()
}

func (a *app) navigateBrowser(s *session) {
	tabs := &s.browserTabs
	target, err := normalizeBrowserAddress(tabs.Address)
	if err != nil {
		tabs.Error = err.Error()
		return
	}
	view, err := a.ensureBrowserView(s)
	if err != nil {
		tabs.Error = err.Error()
		return
	}
	if err := view.Page().LoadURL(target); err != nil {
		tabs.Error = err.Error()
		return
	}
	tabs.Address = target
	tabs.HasPage = true
	tabs.Editing = false
	tabs.Error = ""
}

// Detach ownership before native teardown, so late events cannot revive a closed page.
func (a *app) closeBrowser(s *session) {
	if s == nil {
		return
	}
	tabs := &s.browserTabs
	dispose := tabs.dispose
	tabs.View, tabs.dispose = nil, nil
	tabs.Address, tabs.CommittedURL, tabs.Error = "", "", ""
	tabs.HasPage, tabs.Editing = false, false
	if dispose != nil {
		dispose()
	}
}

func (a *app) closeBrowsers() {
	for _, s := range a.sessions {
		a.closeBrowser(s)
	}
}

func createBrowserView(win *mygo.Window) (*mygo.WebView, error) {
	return win.NewWebView(mygo.WebViewOptions{
		Page:            mygo.PageOptions{Untrusted: true},
		BackgroundColor: "#ffffff",
	})
}
