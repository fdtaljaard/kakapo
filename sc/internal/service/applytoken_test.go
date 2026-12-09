package service

import (
	"context"
	"errors"
	"testing"

	"sqlmonitor/internal/domain"
)

// An apply that names its preview runs only the change that preview showed
// (docs/architecture-review-2026-12-09.md, 5.2).
func TestCheckPreviewToken(t *testing.T) {
	shown := domain.FixPreview{Database: "Shop", Statement: "KILL 53;"}
	token := domain.PreviewToken("kill-session", shown)

	if err := checkPreviewToken("kill-session", shown, &token); err != nil {
		t.Errorf("the change that was shown: %v", err)
	}
	// An apply that was not asked to check (ApplyFixWithOptions).
	if err := checkPreviewToken("kill-session", shown, nil); err != nil {
		t.Errorf("no token to check: %v", err)
	}
	// The session that blocked is gone and another has its number's place: the statement differs.
	now := domain.FixPreview{Database: "Shop", Statement: "KILL 61;"}
	err := checkPreviewToken("kill-session", now, &token)
	var se *Error
	if !errors.As(err, &se) || se.Kind != KindConflict {
		t.Fatalf("a different statement: %v, want KindConflict", err)
	}
	// The same statement under another fix is not the change that was shown either.
	if err := checkPreviewToken("evict-plan", shown, &token); err == nil {
		t.Error("another fix with the same statement was let through")
	}
}

// Without a token nothing is looked up, read or run: the refusal comes before the server is found.
func TestApplyPreviewedFixNeedsAToken(t *testing.T) {
	s := &Service{} // no store: reaching it would panic
	for _, token := range []string{"", "   "} {
		_, err := s.ApplyPreviewedFix(context.Background(), 1, "Shop", "kill-session", map[string]string{"sessionId": "53"}, token)
		var se *Error
		if !errors.As(err, &se) || se.Kind != KindInvalid {
			t.Errorf("token %q: %v, want KindInvalid", token, err)
		}
	}
}
