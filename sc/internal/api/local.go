package api

import (
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"

	"sqlmonitor/internal/service"
)

// App is the whole of what the exe serves: the routes, the event stream, and the guard around both.
// main serves this and nothing else, so nothing answers a request the guard has not let in.
func App(svc *service.Service, assistant *service.AI, ui fs.FS, p *Presence) http.Handler {
	return LocalOnly(WithEvents(Handler(svc, assistant, ui), p))
}

// LocalOnly is the guard on who may call kakapo (docs/architecture-review-2026-12-09.md, 5.1). Listening
// on 127.0.0.1 keeps other machines out; it does not keep out a web page open in a browser on this
// machine, which can send requests here too. So a request is let in only when:
//
//   - it was addressed to this machine by a loopback name (its Host header). A page that reaches the
//     port through a name of its own (DNS rebinding) carries that name, and is refused.
//   - for /api/, it comes from kakapo's own page: an Origin header, when there is one, names the same
//     host and port as the request, and the browser's Sec-Fetch-Site, when there is one, is
//     same-origin or none (typed into the address bar). Another site's page fails both.
//
// A program with no browser behind it (curl, the DuckDB-side tools, a second kakapo asking
// /api/health) sends neither header and is let in: it already runs as the user.
func LocalOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := localRequest(r); err != nil {
			log.Printf("refused %s %s: %v", r.Method, r.URL.Path, err)
			writeError(w, http.StatusForbidden, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// localRequest says why a request is not let in; nil when it is.
func localRequest(r *http.Request) error {
	if !loopbackHost(r.Host) {
		return errors.New("kakapo answers only on this machine: open it as 127.0.0.1 or localhost")
	}
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		return nil
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || !strings.EqualFold(u.Host, r.Host) {
			return errors.New("this request comes from another page, not from kakapo's own")
		}
	}
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
	default:
		return errors.New("this request comes from another site, not from kakapo's own page")
	}
	return nil
}

// loopbackHost says whether a Host header names this machine: 127.0.0.1, localhost or ::1, with or
// without a port.
func loopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.ToLower(strings.Trim(host, "[]"))
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}
