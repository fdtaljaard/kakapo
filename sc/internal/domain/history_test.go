package domain

import (
	"strings"
	"testing"
	"time"
)

// A stored read is said as the database page says a card, with when it was read and until when it
// was found the same; its findings as their blocks or their first lines, titled from their check.
func TestCardReadText(t *testing.T) {
	at := time.Date(2026, 12, 1, 7, 0, 0, 0, time.UTC)
	r := StoredCardRead{
		Card:       Card{ID: CardBackups, Status: "red", StatusText: "Needs attention", Verdict: "No log backup in 3 days.", ToDo: 1},
		CapturedAt: at,
		SeenAt:     at.Add(26 * time.Hour),
		Findings: []Finding{{CheckID: "BAK02", Severity: SeverityHigh, Owner: OwnerUs, Object: "Stock",
			Finding: "No log backup in 3 days.", DoThis: "Schedule log backups."}},
	}
	want := "Backups and data safety: Needs attention\nCould you lose data?\nNo log backup in 3 days.\n1 to do.\n" +
		"Read 2026-12-01 07:00 (UTC), and read the same until 2026-12-02 09:00 (UTC)"
	if got := CardReadHead(r, nil); got != want {
		t.Errorf("head:\n%s\nwant:\n%s", got, want)
	}
	// Seen only once: no "until".
	r.SeenAt = time.Time{}
	if got := CardReadHead(r, nil); strings.Contains(got, "until") {
		t.Errorf("a read seen once says until: %s", got)
	}

	c, _ := CheckByID("BAK02")
	heads := CardReadFindings(r, HandoverPlace{}, false)
	if len(heads) != 1 || heads[0] != "- "+c.Title+" (BAK02, High): Stock" {
		t.Errorf("heads: %q", heads)
	}
	blocks := CardReadFindings(r, HandoverPlace{}, true)
	if len(blocks) != 1 || blocks[0] != FindingHandover(Finding{CheckID: "BAK02", Title: c.Title, Severity: SeverityHigh, Owner: OwnerUs,
		Object: "Stock", Finding: "No log backup in 3 days.", DoThis: "Schedule log backups."}, HandoverPlace{}, at) {
		t.Errorf("blocks: %q", blocks)
	}
	if !strings.Contains(blocks[0], "As of 2026-12-01 07:00 (UTC)") {
		t.Errorf("a stored finding's block does not say when it was read: %s", blocks[0])
	}
	// The place's database is not repeated as the object.
	if heads := CardReadFindings(r, HandoverPlace{Database: "Stock"}, false); heads[0] != "- "+c.Title+" (BAK02, High) on Stock" {
		t.Errorf("with the database as the place: %q", heads)
	}
}

// A decision record is its decision's title and the line the decision row gives it.
func TestDecisionHistoryLine(t *testing.T) {
	c, _ := CheckByID("DEC01")
	r := DecisionRecord{Decision: DecisionRowVersioning, DecidedAt: time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC), Choice: ChoiceKeep,
		Verdict: DecisionNotNeeded, Reason: "The vendor has not said yes.", ReviewOn: "2027-01-31"}
	want := c.Title + ": Kept off on 2026-11-02: The vendor has not said yes; review by 2027-01-31"
	if got := DecisionHistoryLine(r); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	r.ReviewDue = true
	if got := DecisionHistoryLine(r); got != want+" (review due)" {
		t.Errorf("due: %q", got)
	}
	if got := DecisionHistoryLine(DecisionRecord{Decision: "something-else", Choice: ChoiceLater, DecidedAt: r.DecidedAt}); got != "something-else: Left for later on 2026-11-02" {
		t.Errorf("an unknown decision: %q", got)
	}
}
