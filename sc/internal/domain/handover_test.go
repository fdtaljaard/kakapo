package domain

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

var (
	handoverZone  = time.FixedZone("", 2*60*60)
	handoverPlace = HandoverPlace{Server: `SQL01\WMS`, Database: "Stock", Version: "2026.11.03-abc123", Zone: handoverZone}
	handoverAsOf  = time.Date(2026, 12, 10, 7, 21, 40, 0, time.UTC)
	handoverBak02 = Finding{
		CheckID: "BAK02", Title: "Transaction log backups", Severity: SeverityHigh, Owner: OwnerClientIT, When: "Online",
		Effort: "Quick win", Object: "Stock",
		Finding:   "Database uses FULL recovery but its log has never been backed up.",
		Why:       "The log keeps growing until it is backed up.",
		DoThis:    "Schedule log backups every 15 minutes.",
		ThenCheck: "Re-run: BAK02 gone.",
		Evidence:  "Log file size: 18432 MB.",
	}
)

// A finding's block, every section. The wording is the one the browser wrote until review step 6, but
// for the "As of" line, which now gives the date, the time and its clock.
func TestFindingHandover(t *testing.T) {
	want := strings.Join([]string{
		`Transaction log backups (BAK02, High) on SQL01\WMS / Stock`,
		"As of 2026-12-10 09:21 (UTC+2)",
		"",
		"What was found",
		"Database uses FULL recovery but its log has never been backed up.",
		"",
		"Why it matters",
		"The log keeps growing until it is backed up.",
		"",
		"What to do (the infrastructure team; Online; Quick win)",
		"Schedule log backups every 15 minutes.",
		"",
		"Then check",
		"Re-run: BAK02 gone.",
		"",
		"Evidence",
		"Log file size: 18432 MB.",
		"",
		"From kakapo build 2026.11.03-abc123",
	}, "\n")
	if got := FindingHandover(handoverBak02, handoverPlace, handoverAsOf); got != want {
		t.Errorf("got:\n%s\n\nwant:\n%s", got, want)
	}
}

// Empty sections, None and an empty place are left out; "Query:" stays in Evidence.
func TestFindingHandoverLeavesOutWhatIsEmpty(t *testing.T) {
	f := handoverBak02
	f.Severity, f.Owner, f.When, f.Effort, f.Why, f.ThenCheck = SeverityInfo, OwnerUs, "None", "None", "", "  "
	f.Evidence = "Reads 41,880. Query: SELECT 1"
	want := strings.Join([]string{
		"Transaction log backups (BAK02, Info): Stock",
		"",
		"What was found",
		f.Finding,
		"",
		"What to do (ours)",
		f.DoThis,
		"",
		"Evidence",
		"Reads 41,880. Query: SELECT 1",
	}, "\n")
	if got := FindingHandover(f, HandoverPlace{}, time.Time{}); got != want {
		t.Errorf("got:\n%s\n\nwant:\n%s", got, want)
	}
	// An owner the list does not know is said as it is, and with nothing to say the line has no brackets.
	f.Owner = "The DBA"
	if got := FindingHandover(f, HandoverPlace{}, time.Time{}); !strings.Contains(got, "\n\nWhat to do (The DBA)\n") {
		t.Errorf("an unknown owner: %s", got)
	}
	f.Owner = ""
	if got := FindingHandover(f, HandoverPlace{}, time.Time{}); !strings.Contains(got, "\n\nWhat to do\n") {
		t.Errorf("no owner, window or effort: %s", got)
	}
}

// The finding's object is named in the header unless it repeats the database or the server. The same
// cases pin findingObject in web/scripts/handover.test.ts, which the finding card on screen uses.
func TestHandoverObject(t *testing.T) {
	heap := handoverBak02
	heap.CheckID, heap.Title, heap.Severity, heap.Object = "IDX06", "Heaps", SeverityMedium, "[dbo].[DocumentLog]"
	head, _, _ := strings.Cut(FindingHandover(heap, handoverPlace, handoverAsOf), "\n")
	if want := `Heaps (IDX06, Medium): [dbo].[DocumentLog] on SQL01\WMS / Stock`; head != want {
		t.Errorf("header %q, want %q", head, want)
	}
	for object, want := range map[string]string{
		"[Stock]": "", `sql01\wms`: "", "": "", "  ": "", "tempdb": "tempdb", " [dbo].[Bin] ": "[dbo].[Bin]",
	} {
		if got := HandoverObject(object, handoverPlace.Server, handoverPlace.Database); got != want {
			t.Errorf("object %q: got %q, want %q", object, got, want)
		}
	}
}

// A step done on the SQL Server machine names the machine in "What to do". The same cases pin
// machineWords in web/scripts/handover.test.ts, which the finding card's label uses.
func TestFindingHandoverNamesTheMachine(t *testing.T) {
	ifi := handoverBak02
	ifi.CheckID, ifi.DoThis = "INS07", "Grant the right."
	onMachine := handoverPlace
	onMachine.Machine = "SQL01"
	if got := FindingHandover(ifi, onMachine, handoverAsOf); !strings.Contains(got, "\n\nWhat to do on the SQL Server machine, SQL01 (the infrastructure team; ") {
		t.Errorf("with the machine's name: %s", got)
	}
	if got := FindingHandover(ifi, handoverPlace, handoverAsOf); !strings.Contains(got, "\n\nWhat to do on the SQL Server machine (the infrastructure team; ") {
		t.Errorf("without the machine's name: %s", got)
	}
	if got := FindingHandover(handoverBak02, onMachine, handoverAsOf); strings.Contains(got, "SQL Server machine") {
		t.Errorf("a step done from anywhere names no machine: %s", got)
	}
}

// The "As of" line is written on the clock it is given, and says which.
func TestHandoverTime(t *testing.T) {
	for _, c := range []struct {
		zone *time.Location
		want string
	}{
		{handoverZone, "2026-12-10 09:21 (UTC+2)"},
		{nil, "2026-12-10 07:21 (UTC)"},
		{time.FixedZone("", -(3*60+30)*60), "2026-12-10 03:51 (UTC-3:30)"},
	} {
		if got := handoverTime(handoverAsOf, c.zone); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}

// Every finding an answer carries gets its text: the list's as of the card's read, each stored
// report's as of its own. The findings given are left as they are, and a text already there (one read
// back from somewhere) is written again.
func TestCardDetailWithHandover(t *testing.T) {
	cardAt := handoverAsOf
	reportAt := handoverAsOf.Add(-26 * time.Hour)
	historyAt := handoverAsOf.Add(-50 * time.Hour)
	roomAt := handoverAsOf.Add(-74 * time.Hour)
	stale := handoverBak02
	stale.Handover = "an older text"
	given := []Finding{stale}
	d := CardDetail{
		Card:        Card{ID: CardPerformance, AsOf: &cardAt},
		Findings:    given,
		Deadlocks:   &DeadlockReport{CapturedAt: reportAt, Findings: []Finding{handoverBak02}},
		Blocking:    &BlockingHistory{CapturedAt: historyAt, Findings: []Finding{handoverBak02}},
		CheckdbRoom: &CheckdbRoom{CapturedAt: roomAt, Finding: handoverBak02},
	}
	before := *d.Deadlocks
	out := d.WithHandover(handoverPlace)

	for name, c := range map[string]struct {
		f    Finding
		asOf string
	}{
		"the list":             {out.Findings[0], "2026-12-10 09:21"},
		"the deadlock report":  {out.Deadlocks.Findings[0], "2026-12-09 07:21"},
		"the blocking history": {out.Blocking.Findings[0], "2026-12-08 07:21"},
		"the CHECKDB room":     {out.CheckdbRoom.Finding, "2026-12-07 07:21"},
	} {
		if !strings.Contains(c.f.Handover, "\nAs of "+c.asOf+" (UTC+2)\n") {
			t.Errorf("%s: its text does not say when it was read (%s): %q", name, c.asOf, c.f.Handover)
		}
	}
	if given[0].Handover != "an older text" || before.Findings[0].Handover != "" || d.Deadlocks.Findings[0].Handover != "" ||
		d.Blocking.Findings[0].Handover != "" || d.CheckdbRoom.Finding.Handover != "" {
		t.Error("the findings given were changed: a stored read would keep a hand-over text")
	}

	// A grey card has no as-of, and its findings say none.
	grey := CardDetail{Findings: []Finding{handoverBak02}}.WithHandover(handoverPlace)
	if strings.Contains(grey.Findings[0].Handover, "As of") {
		t.Errorf("a card that was not read says when: %q", grey.Findings[0].Handover)
	}
	// No findings stays no findings (null stays null on the wire).
	if got := (CardDetail{}).WithHandover(handoverPlace); got.Findings != nil || got.Deadlocks != nil {
		t.Error("an empty detail gained something")
	}
}

// The text is on the wire and not in what makes a read a change: two reads that differ only in it
// are the same read, so the "As of" line never makes the case file grow.
func TestHandoverIsSentAndNotCompared(t *testing.T) {
	with := handoverBak02
	with.Handover = FindingHandover(with, handoverPlace, handoverAsOf)
	raw, err := json.Marshal(with)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	if wire["handover"] != with.Handover {
		t.Errorf("the finding is sent without its text: %s", raw)
	}
	if raw, _ := json.Marshal(handoverBak02); strings.Contains(string(raw), "handover") {
		t.Errorf("a finding without a text sends an empty one: %s", raw)
	}
	card := Card{ID: CardBackups}
	if CardReadFingerprint(card, []Finding{with}, nil) != CardReadFingerprint(card, []Finding{handoverBak02}, nil) {
		t.Error("the hand-over text changes the fingerprint of a read")
	}
}
