package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sqlmonitor/internal/domain"
)

// The fix routes take an optional {"options": {...}} body (docs/phase3g-contract.md); a malformed
// one is 400 before anything is dialled, a good one reaches the service like no body does.
func TestFixRoutesOptionsBody(t *testing.T) {
	h, id := cardsHandler(t, domain.ServerInput{Name: "local", Host: "nowhere.invalid", Auth: domain.AuthSQL, Username: "m"})
	post := func(path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(rec, req)
		return rec
	}
	for _, action := range []string{"preview", "apply"} {
		path := fmt.Sprintf("/api/servers/%d/databases/WarehouseLive/fixes/backup-schedule/%s", id, action)
		type bodyCase struct {
			body string
			code int
		}
		cases := []bodyCase{
			{`{"options": {"folder": "X:\\nowhere", "runNow": "false"}}`, 502}, // reaches the dial
			{``, 502},
			{`   `, 502},
			{`{}`, 502},
			{`{"options": {"folder": 5}}`, 400},
			{`{"folder": "X:\\nowhere"}`, 400}, // options go under "options"
			{`not json`, 400},
		}
		if action == "apply" {
			// An apply reaches the dial only with the token of the preview it was shown with
			// (docs/architecture-review-2026-12-09.md, 5.2).
			cases = []bodyCase{
				{`{"options": {"folder": "X:\\nowhere", "runNow": "false"}, "token": "t"}`, 502},
				{`{"token": "t"}`, 502},
				{`{"options": {"folder": "X:\\nowhere", "runNow": "false"}}`, 400},
				{``, 400},
				{`{}`, 400},
				{`{"token": 5}`, 400},
				{`{"options": {"folder": 5}, "token": "t"}`, 400},
				{`{"folder": "X:\\nowhere", "token": "t"}`, 400},
				{`not json`, 400},
			}
		}
		for _, c := range cases {
			rec := post(path, c.body)
			if rec.Code != c.code || !strings.Contains(rec.Body.String(), `"error"`) {
				t.Errorf("POST %s %q: %d %s, want %d", path, c.body, rec.Code, rec.Body.String(), c.code)
			}
		}
		// The remove fix and an unknown server: 404 as for every fix.
		if rec := post(fmt.Sprintf("/api/servers/99/databases/WarehouseLive/fixes/remove-backup-schedule/%s", action), `{"token": "t"}`); rec.Code != 404 {
			t.Errorf("unknown server: %d %s", rec.Code, rec.Body.String())
		}
	}
}
