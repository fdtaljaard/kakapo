package store

import (
	"context"
	"path/filepath"
	"testing"

	"sqlmonitor/internal/domain"
)

// The stored reads of one card of one database come back newest first, bounded, each with its own
// findings in the order they were stored, with the count of all of them; another database's reads,
// another card's and another server's never.
func TestCardReads(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, filepath.Join(t.TempDir(), "test.duckdb"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { st.Close() }()

	keep := func(server int64, db string, id domain.CardID, verdict string, objects ...string) {
		t.Helper()
		card := domain.Card{ID: id, Status: domain.StatusAmber, StatusText: "To do", Verdict: verdict, ToDo: len(objects)}
		findings := []domain.Finding{}
		for _, o := range objects {
			findings = append(findings, domain.Finding{CheckID: "BAK02", Severity: domain.SeverityHigh, Object: o, Finding: verdict})
		}
		if _, stored, err := st.KeepCardRead(ctx, server, db, card, findings, nil); err != nil || !stored {
			t.Fatalf("keep %s %s: %v %v", db, verdict, stored, err)
		}
	}
	keep(1, "Sales", domain.CardBackups, "first", "a")
	keep(1, "Sales", domain.CardBackups, "second", "b", "c")
	keep(1, "Sales", domain.CardBackups, "third")
	keep(1, "Stock", domain.CardBackups, "another database", "z")
	keep(1, "Sales", domain.CardSetup, "another card", "y")
	keep(2, "Sales", domain.CardBackups, "another server", "x")

	reads, total, err := st.CardReads(ctx, 1, "Sales", domain.CardBackups, 2)
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || len(reads) != 2 {
		t.Fatalf("total %d, %d reads, want 3 and 2", total, len(reads))
	}
	if reads[0].Card.Verdict != "third" || len(reads[0].Findings) != 0 || reads[0].Card.ID != domain.CardBackups {
		t.Errorf("newest: %+v", reads[0])
	}
	if r := reads[1]; r.Card.Verdict != "second" || len(r.Findings) != 2 || r.Findings[0].Object != "b" || r.Findings[1].Object != "c" ||
		r.Card.ToDo != 2 || r.CapturedAt.IsZero() || r.SeenAt.IsZero() {
		t.Errorf("second newest: %+v", r)
	}
	if reads, total, err := st.CardReads(ctx, 1, "sales", domain.CardBackups, 5); err != nil || total != 0 || len(reads) != 0 {
		t.Errorf("the name is compared exactly: %d reads of %d, %v", len(reads), total, err)
	}
}
