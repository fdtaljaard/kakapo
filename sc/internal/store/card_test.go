package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"sqlmonitor/internal/domain"
)

// A card read is stored when it differs from the card's last stored read, and only then
// (docs/architecture-review-2026-12-09.md, 5.4): the same read again moves seen_at and stores nothing.
func TestKeepCardRead(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.duckdb")
	st, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { st.Close() }()

	card := domain.Card{ID: domain.CardBackups, Status: domain.StatusAmber, StatusText: "1 thing to do",
		Verdict: "Database uses FULL recovery but its log has never been backed up.", ToDo: 1}
	findings := []domain.Finding{
		{CheckID: "BAK02", Severity: domain.SeverityHigh, Owner: domain.OwnerClientIT, When: domain.WhenOnline,
			Effort: domain.EffortQuickWin, Object: "WarehouseLive", Finding: card.Verdict, Why: "w", DoThis: "d",
			ThenCheck: "t", Evidence: "Log file size: 512 MB."},
		{CheckID: "BAK05", Severity: domain.SeverityInfo, Owner: domain.OwnerClientIT, When: domain.WhenNone,
			Effort: domain.EffortNone, Object: "WarehouseLive", Finding: "You could lose up to 24 hours of data."},
	}
	checks := []domain.CheckStatus{{CheckID: "BAK02", Status: domain.CheckFinding},
		{CheckID: "BAK03", Status: domain.CheckSkipped, Note: "not on this version"}}
	count := func(table string) int {
		t.Helper()
		var n int
		if err := st.db.QueryRowContext(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	times := func(id int64) (captured, seen time.Time) {
		t.Helper()
		if err := st.db.QueryRowContext(ctx, `SELECT captured_at, seen_at FROM card_read WHERE id = ?`, id).Scan(&captured, &seen); err != nil {
			t.Fatal(err)
		}
		return asUTC(captured), asUTC(seen)
	}

	// The first read is stored, whole.
	id, stored, err := st.KeepCardRead(ctx, 7, "WarehouseLive", card, findings, checks)
	if err != nil || id != 1 || !stored {
		t.Fatalf("first read: id %d, stored %v, %v", id, stored, err)
	}
	var status, verdict, cardID, fingerprint string
	var toDo int
	if err := st.db.QueryRowContext(ctx, `SELECT card, status, verdict, to_do, fingerprint FROM card_read WHERE id = 1`).
		Scan(&cardID, &status, &verdict, &toDo, &fingerprint); err != nil {
		t.Fatal(err)
	}
	captured, seen := times(1)
	if cardID != "backups" || status != "amber" || verdict != card.Verdict || toDo != 1 ||
		fingerprint != domain.CardReadFingerprint(card, findings, checks) ||
		time.Since(captured) > time.Minute || time.Since(captured) < 0 || !seen.Equal(captured) {
		t.Errorf("card_read: %s %s %q %d %s, captured %v, seen %v (want UTC now, both)", cardID, status, verdict, toDo, fingerprint, captured, seen)
	}
	var when, evidence string
	if err := st.db.QueryRowContext(ctx, `SELECT when_, evidence FROM finding WHERE card_read_id = 1 AND check_id = 'BAK02'`).
		Scan(&when, &evidence); err != nil || when != "Online" || evidence != "Log file size: 512 MB." {
		t.Errorf("finding row: %q %q %v", when, evidence, err)
	}
	var note *string
	if err := st.db.QueryRowContext(ctx, `SELECT note FROM check_status WHERE card_read_id = 1 AND check_id = 'BAK02'`).Scan(&note); err != nil || note != nil {
		t.Errorf("passed check note should be NULL: %v %v", note, err)
	}

	// The same read again stores nothing: the row it matches is seen later, and that is all.
	time.Sleep(5 * time.Millisecond)
	id, stored, err = st.KeepCardRead(ctx, 7, "WarehouseLive", card, findings, checks)
	if err != nil || id != 1 || stored {
		t.Fatalf("the same read again: id %d, stored %v, %v", id, stored, err)
	}
	capturedAgain, seenAgain := times(1)
	if !capturedAgain.Equal(captured) || !seenAgain.After(seen) {
		t.Errorf("after the same read: captured %v (was %v), seen %v (was %v)", capturedAgain, captured, seenAgain, seen)
	}
	if count("card_read") != 1 || count("finding") != 2 || count("check_status") != 2 {
		t.Errorf("rows after the same read: %d reads, %d findings, %d checks", count("card_read"), count("finding"), count("check_status"))
	}

	// It holds after the file is closed and opened again: the update was written, and the next same
	// read still matches.
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if st, err = Open(ctx, path); err != nil {
		t.Fatal(err)
	}
	if _, seenReopened := times(1); !seenReopened.Equal(seenAgain) {
		t.Errorf("seen_at after reopening: %v, want %v", seenReopened, seenAgain)
	}
	if id, stored, err = st.KeepCardRead(ctx, 7, "WarehouseLive", card, findings, checks); err != nil || id != 1 || stored {
		t.Fatalf("the same read after reopening: id %d, stored %v, %v", id, stored, err)
	}

	// Anything the store keeps that differs is a change, and is stored: a word of evidence, a check's
	// status, the card's status.
	changed := append([]domain.Finding{}, findings...)
	changed[0].Evidence = "Log file size: 513 MB."
	if id, stored, err = st.KeepCardRead(ctx, 7, "WarehouseLive", card, changed, checks); err != nil || id != 2 || !stored {
		t.Fatalf("changed evidence: id %d, stored %v, %v", id, stored, err)
	}
	passed := []domain.CheckStatus{{CheckID: "BAK02", Status: domain.CheckFinding}, {CheckID: "BAK03", Status: domain.CheckPassed}}
	if id, stored, err = st.KeepCardRead(ctx, 7, "WarehouseLive", card, changed, passed); err != nil || id != 3 || !stored {
		t.Fatalf("changed check: id %d, stored %v, %v", id, stored, err)
	}
	green := card
	green.Status = domain.StatusGreen
	if id, stored, err = st.KeepCardRead(ctx, 7, "WarehouseLive", green, changed, passed); err != nil || id != 4 || !stored {
		t.Fatalf("changed status: id %d, stored %v, %v", id, stored, err)
	}
	// Back to what was read first: that is a change from the last read, so it is stored again. The
	// history shows it went away and came back.
	if id, stored, err = st.KeepCardRead(ctx, 7, "WarehouseLive", card, findings, checks); err != nil || id != 5 || !stored {
		t.Fatalf("back to the first: id %d, stored %v, %v", id, stored, err)
	}

	// Another database, another card and another server each have their own last read.
	if id, stored, err = st.KeepCardRead(ctx, 7, "Archive", card, findings, checks); err != nil || !stored {
		t.Fatalf("another database: id %d, stored %v, %v", id, stored, err)
	}
	other := card
	other.ID = domain.CardStorage
	if id, stored, err = st.KeepCardRead(ctx, 7, "WarehouseLive", other, findings, checks); err != nil || !stored {
		t.Fatalf("another card: id %d, stored %v, %v", id, stored, err)
	}
	if id, stored, err = st.KeepCardRead(ctx, 8, "WarehouseLive", card, findings, checks); err != nil || !stored {
		t.Fatalf("another server: id %d, stored %v, %v", id, stored, err)
	}

	// A grey read with no findings is kept too, once.
	grey := domain.Card{ID: domain.CardBackups, Status: domain.StatusGrey, StatusText: "Could not be read"}
	for i, want := range []bool{true, false} {
		if _, stored, err := st.KeepCardRead(ctx, 9, "Archive", grey, []domain.Finding{}, nil); err != nil || stored != want {
			t.Fatalf("grey read %d: stored %v, %v", i+1, stored, err)
		}
	}
	if n := count("card_read"); n != 9 {
		t.Errorf("card reads: %d, want 9", n)
	}
}

// A read stored before reads were fingerprinted has no fingerprint: the next read of that card is
// stored once, whatever it holds, and from then on only changes are.
func TestKeepCardReadAfterAnOlderRead(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, filepath.Join(t.TempDir(), "test.duckdb"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.db.ExecContext(ctx, `INSERT INTO card_read (server_id, db_name, card, captured_at, status, status_text, to_do)
		VALUES (7, 'Shop', 'design', ?, 'green', 'No problem found', 0)`, time.Now().UTC().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	card := domain.Card{ID: domain.CardDesign, Status: domain.StatusGreen, StatusText: "No problem found"}
	for i, want := range []bool{true, false} {
		if _, stored, err := st.KeepCardRead(ctx, 7, "Shop", card, nil, nil); err != nil || stored != want {
			t.Fatalf("read %d after an older row: stored %v, %v", i+1, stored, err)
		}
	}
}

// Migration 16 on a case file that already holds card reads: the old reads stay as they are, the card's
// last findings are still read from them, the next read of the card is stored once and the one after it
// is not.
func TestMigration16KeepsOlderCardReads(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.duckdb")
	raw, err := sql.Open("duckdb", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.ExecContext(ctx, `CREATE TABLE schema_version (version INTEGER NOT NULL, applied_at TIMESTAMP NOT NULL DEFAULT current_timestamp)`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 15; i++ {
		if _, err := raw.ExecContext(ctx, migrations[i]); err != nil {
			t.Fatalf("migration %d: %v", i+1, err)
		}
		if _, err := raw.ExecContext(ctx, `INSERT INTO schema_version (version) VALUES (?)`, i+1); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Now().UTC().Add(-24 * time.Hour)
	var old int64
	if err := raw.QueryRowContext(ctx, `INSERT INTO card_read (server_id, db_name, card, captured_at, status, status_text, verdict, to_do)
		VALUES (7, 'Shop', 'design', ?, 'amber', '1 thing to do', 'IX_B is a copy of IX_A.', 1) RETURNING id`, at).Scan(&old); err != nil {
		t.Fatal(err)
	}
	if _, err := raw.ExecContext(ctx, `INSERT INTO finding (card_read_id, check_id, severity, owner, when_, effort, object, finding, why, do_this, then_check, evidence)
		VALUES (?, 'IDX04', 'Medium', 'Us', 'Online', 'Quick win', '[dbo].[Orders]', 'IX_B is a copy of IX_A.', 'w', 'd', 't', 'e')`, old); err != nil {
		t.Fatal(err)
	}
	if _, err := raw.ExecContext(ctx, `INSERT INTO check_status (card_read_id, check_id, status) VALUES (?, 'IDX04', 'finding')`, old); err != nil {
		t.Fatal(err)
	}
	raw.Close()

	st, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var reads, findings, checks int
	var fingerprint, seen sql.NullString
	if err := st.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM card_read), (SELECT count(*) FROM finding), (SELECT count(*) FROM check_status)`).
		Scan(&reads, &findings, &checks); err != nil || reads != 1 || findings != 1 || checks != 1 {
		t.Fatalf("after the migration: %d reads, %d findings, %d checks, %v", reads, findings, checks, err)
	}
	if err := st.db.QueryRowContext(ctx, `SELECT fingerprint, CAST(seen_at AS VARCHAR) FROM card_read WHERE id = ?`, old).
		Scan(&fingerprint, &seen); err != nil || fingerprint.Valid || seen.Valid {
		t.Errorf("the older read should have no fingerprint and no seen_at: %v %v %v", fingerprint, seen, err)
	}
	if fs, err := st.LastFindings(ctx, 7, "Shop", domain.CardDesign, "IDX04"); err != nil || len(fs) != 1 || fs[0].Object != "[dbo].[Orders]" {
		t.Errorf("last findings from the older read: %+v %v", fs, err)
	}

	// The same content as the older read: stored once all the same, since the older read cannot be compared.
	card := domain.Card{ID: domain.CardDesign, Status: domain.StatusAmber, StatusText: "1 thing to do", Verdict: "IX_B is a copy of IX_A.", ToDo: 1}
	now := []domain.Finding{{CheckID: "IDX04", Severity: domain.SeverityMedium, Owner: domain.OwnerUs, When: domain.WhenOnline,
		Effort: domain.EffortQuickWin, Object: "[dbo].[Orders]", Finding: "IX_B is a copy of IX_A.", Why: "w", DoThis: "d", ThenCheck: "t", Evidence: "e"}}
	status := []domain.CheckStatus{{CheckID: "IDX04", Status: domain.CheckFinding}}
	for i, want := range []bool{true, false} {
		id, stored, err := st.KeepCardRead(ctx, 7, "Shop", card, now, status)
		if err != nil || stored != want || id == old {
			t.Fatalf("read %d after the migration: id %d, stored %v, %v", i+1, id, stored, err)
		}
	}
	if err := st.db.QueryRowContext(ctx, `SELECT count(*) FROM card_read`).Scan(&reads); err != nil || reads != 2 {
		t.Errorf("card reads: %d %v, want 2", reads, err)
	}
	// The older read was not touched by the reads after it.
	if err := st.db.QueryRowContext(ctx, `SELECT fingerprint, CAST(seen_at AS VARCHAR) FROM card_read WHERE id = ?`, old).
		Scan(&fingerprint, &seen); err != nil || fingerprint.Valid || seen.Valid {
		t.Errorf("the older read changed: %v %v %v", fingerprint, seen, err)
	}
}

// LastFindings reads one check's findings from the latest read of a card (docs/phase5o-contract.md,
// section 5): an older read and other cards are not read.
func TestLastFindings(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, filepath.Join(t.TempDir(), "test.duckdb"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if fs, err := st.LastFindings(ctx, 7, "Shop", domain.CardDesign, "IDX04"); err != nil || len(fs) != 0 {
		t.Fatalf("never read: %+v %v", fs, err)
	}
	card := domain.Card{ID: domain.CardDesign, Status: domain.StatusAmber}
	old := domain.Finding{CheckID: "IDX04", Severity: domain.SeverityLow, Object: "[dbo].[Old]", Evidence: "Safe to disable: [IX_O] (kept in [IX_P])."}
	if _, _, err := st.KeepCardRead(ctx, 7, "Shop", card, []domain.Finding{old}, nil); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	now := []domain.Finding{
		{CheckID: "IDX14", Severity: domain.SeverityLow, Object: "[dbo].[Lines]"},
		{CheckID: "IDX04", Severity: domain.SeverityMedium, Owner: domain.OwnerUs, When: domain.WhenOnline, Effort: domain.EffortQuickWin,
			Object: "[dbo].[Orders]", Finding: "IX_B is a copy of IX_A.", Evidence: "Safe to disable: [IX_B] (kept in [IX_A])."},
	}
	if _, _, err := st.KeepCardRead(ctx, 7, "Shop", card, now, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.KeepCardRead(ctx, 7, "Shop", domain.Card{ID: domain.CardStorage, Status: domain.StatusGreen}, nil, nil); err != nil {
		t.Fatal(err)
	}
	fs, err := st.LastFindings(ctx, 7, "Shop", domain.CardDesign, "IDX04")
	if err != nil || len(fs) != 1 || fs[0].Object != "[dbo].[Orders]" || fs[0].Severity != domain.SeverityMedium || fs[0].Effort != domain.EffortQuickWin ||
		fs[0].Evidence != "Safe to disable: [IX_B] (kept in [IX_A])." || fs[0].Finding != "IX_B is a copy of IX_A." {
		t.Errorf("last IDX04 findings %+v %v", fs, err)
	}
	if fs, _ := st.LastFindings(ctx, 8, "Shop", domain.CardDesign, "IDX04"); len(fs) != 0 {
		t.Errorf("another server's findings %+v", fs)
	}
	// The same read again is not stored, and the last findings are still what the card shows now.
	if _, stored, err := st.KeepCardRead(ctx, 7, "Shop", card, now, nil); err != nil || stored {
		t.Fatalf("the same read again: stored %v, %v", stored, err)
	}
	if fs, err := st.LastFindings(ctx, 7, "Shop", domain.CardDesign, "IDX04"); err != nil || len(fs) != 1 || fs[0].Object != "[dbo].[Orders]" {
		t.Errorf("last IDX04 findings after the same read again %+v %v", fs, err)
	}
}
