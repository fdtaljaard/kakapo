package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// What the exe serves has the guard around all of it: the routes and the event stream.
func TestAppIsGuarded(t *testing.T) {
	h := App(nil, nil, fstest.MapFS{"index.html": {Data: []byte("<html></html>")}}, &Presence{})
	get := func(host, path string) int {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := get("127.0.0.1:7331", "/api/health"); code != http.StatusOK {
		t.Errorf("the app's own address: %d, want 200", code)
	}
	for _, path := range []string{"/api/health", "/api/events", "/api/servers", "/"} {
		if code := get("elsewhere.example:7331", path); code != http.StatusForbidden {
			t.Errorf("GET %s under another name: %d, want 403", path, code)
		}
	}
	// The AI's routes are behind the same guard: the ask spends the user's key, and the key route
	// replaces it (docs/architecture-review-2026-12-09.md, 5.1). Another site's page is refused before
	// the AI is reached (it is nil here: reaching it would panic).
	for _, c := range []struct{ method, path string }{
		{http.MethodPost, "/api/agent/ask"},
		{http.MethodPost, "/api/agent/ask/stream"},
		{http.MethodPut, "/api/ai/key"},
		{http.MethodPut, "/api/ai/access"},
		{http.MethodGet, "/api/ai"},
	} {
		req := httptest.NewRequest(c.method, c.path, strings.NewReader(`{"question":"hi","key":"k"}`))
		req.Host = "127.0.0.1:7331"
		req.Header.Set("Origin", "https://elsewhere.example")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s %s from another site: %d, want 403", c.method, c.path, rec.Code)
		}
	}
}

// The guard lets in kakapo's own page and programs on this machine, and refuses a page of another site,
// with or without a name of its own for this port (docs/architecture-review-2026-12-09.md, 5.1).
func TestLocalOnly(t *testing.T) {
	reached := false
	h := LocalOnly(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, c := range []struct {
		name          string
		method, path  string
		host          string
		origin, fetch string
		wantLetIn     bool
	}{
		{"the app's own page reads", "GET", "/api/servers", "127.0.0.1:7331", "", "same-origin", true},
		{"the app's own page applies", "POST", "/api/servers/1/databases/d/fixes/maxdop/apply", "127.0.0.1:7331", "http://127.0.0.1:7331", "same-origin", true},
		{"opened as localhost", "POST", "/api/servers", "localhost:7331", "http://localhost:7331", "same-origin", true},
		{"opened over IPv6", "GET", "/api/health", "[::1]:7331", "", "", true},
		{"the dev server's proxy keeps its own host", "POST", "/api/servers", "localhost:5173", "http://localhost:5173", "same-origin", true},
		{"a program, no browser", "GET", "/api/health", "127.0.0.1:7331", "", "", true},
		{"typed into the address bar", "GET", "/api/health", "127.0.0.1:7331", "", "none", true},
		{"a link from another site opens the page", "GET", "/", "127.0.0.1:7331", "", "cross-site", true},

		{"another site posts blind", "POST", "/api/servers/1/databases/d/fixes/maxdop/apply", "127.0.0.1:7331", "https://elsewhere.example", "cross-site", false},
		{"another site, an old browser without Sec-Fetch", "POST", "/api/agent/ask", "127.0.0.1:7331", "https://elsewhere.example", "", false},
		{"another site reads blind, no Origin on a GET", "GET", "/api/servers/1/databases/d/overview", "127.0.0.1:7331", "", "cross-site", false},
		{"another program's page on this machine", "POST", "/api/servers", "127.0.0.1:7331", "http://127.0.0.1:3000", "same-site", false},
		{"a sandboxed frame", "POST", "/api/servers", "127.0.0.1:7331", "null", "", false},
		{"a name of its own for this port, the API", "GET", "/api/servers", "elsewhere.example:7331", "", "same-origin", false},
		{"a name of its own for this port, the page", "GET", "/", "elsewhere.example:7331", "", "", false},
		{"a name that only starts like ours", "GET", "/api/servers", "127.0.0.1.elsewhere.example:7331", "", "", false},
	} {
		reached = false
		req := httptest.NewRequest(c.method, c.path, nil)
		req.Host = c.host
		if c.origin != "" {
			req.Header.Set("Origin", c.origin)
		}
		if c.fetch != "" {
			req.Header.Set("Sec-Fetch-Site", c.fetch)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		switch {
		case c.wantLetIn && (!reached || rec.Code != http.StatusNoContent):
			t.Errorf("%s: refused (%d %s), want let in", c.name, rec.Code, rec.Body.String())
		case !c.wantLetIn && (reached || rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"error"`)):
			t.Errorf("%s: let in (%d %s), want 403 with an error", c.name, rec.Code, rec.Body.String())
		}
	}
}
