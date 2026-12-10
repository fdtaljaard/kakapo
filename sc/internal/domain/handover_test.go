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

var handoverDecision = Decision{
	Decision: DecisionRowVersioning, CheckID: "DEC01", Title: "Row versioning (READ COMMITTED SNAPSHOT)",
	Question: "Should this database let readers use row versions instead of waiting for writers?",
	Verdict:  "worth-considering", Tag: "Worth considering", Tone: "amber",
	Sentence:    "Writes waited 1 h 10 min for reads.",
	Found:       []DecisionLine{{Label: "Writes waiting for reads", Text: "10 min a day.", Window: "last 7 days, kakapo's event session"}},
	Costs:       []DecisionLine{{Label: "Version store", Text: "0 MB in tempdb now."}},
	NotMeasured: "Cannot be read before it is on.",
	ThenCheck:   "After a few working days: the row says On.",
	Sources:     []string{"Microsoft Learn: Transaction locking and row versioning guide"},
	RecordLine:  "Kept off on 2026-11-06: vendor; review by 2027-02-04",
	ReviewDue:   true,
}

// A decision's row as a block (phase 5m). The wording is the one the browser wrote until the AI's page
// context (ROADMAP, the AI, item 3), with the same case as its test there, but for the "As of" line.
func TestDecisionHandover(t *testing.T) {
	want := strings.Join([]string{
		"Row versioning (READ COMMITTED SNAPSHOT) (DEC01): Worth considering on SQL01\\WMS / Stock\nAs of 2026-12-10 09:21 (UTC+2)",
		"Question\nShould this database let readers use row versions instead of waiting for writers?",
		"Verdict\nWrites waited 1 h 10 min for reads.",
		"What kakapo found\n- Writes waiting for reads: 10 min a day. (last 7 days, kakapo's event session)",
		"What it costs\n- Version store: 0 MB in tempdb now.\nCannot be read before it is on.",
		"Decision\nKept off on 2026-11-06: vendor; review by 2027-02-04 (review due)",
		"Then check\nAfter a few working days: the row says On.",
		"Sources\nMicrosoft Learn: Transaction locking and row versioning guide",
		"From kakapo build 2026.11.03-abc123",
	}, "\n\n")
	if got := DecisionHandover(handoverDecision, handoverPlace, handoverAsOf); got != want {
		t.Errorf("got:\n%s\n\nwant:\n%s", got, want)
	}

	// What must be done first and the facts under the costs each get their lines; no record, no time
	// and no place leave their parts out.
	d := handoverDecision
	d.DoFirst = []DecisionStep{{Text: "Give tempdb room first."}, {Text: "Then read the week's blocking."}}
	d.Facts = []DecisionLine{{Label: "tempdb", Text: "2 GB free."}}
	d.NotMeasured, d.RecordLine, d.ReviewDue, d.Sources = "", "", true, nil
	want = strings.Join([]string{
		"Row versioning (READ COMMITTED SNAPSHOT) (DEC01): Worth considering",
		"Question\nShould this database let readers use row versions instead of waiting for writers?",
		"Verdict\nWrites waited 1 h 10 min for reads.",
		"What kakapo found\n- Writes waiting for reads: 10 min a day. (last 7 days, kakapo's event session)",
		"Do first\n- Give tempdb room first.\n- Then read the week's blocking.",
		"What it costs\n- Version store: 0 MB in tempdb now.\n- tempdb: 2 GB free.",
		"Then check\nAfter a few working days: the row says On.",
	}, "\n\n")
	if got := DecisionHandover(d, HandoverPlace{}, time.Time{}); got != want {
		t.Errorf("got:\n%s\n\nwant:\n%s", got, want)
	}
}

// The database page's answer carries every decision's text, as of the page's read; the decisions given
// are left as they are. A record made after the read has its own part for the row's Copy to add.
func TestOverviewWithHandover(t *testing.T) {
	given := []Decision{handoverDecision}
	out := Overview{Decisions: given, CheckedAt: handoverAsOf}.WithHandover(handoverPlace)
	if got := out.Decisions[0].Handover; got != DecisionHandover(handoverDecision, handoverPlace, handoverAsOf) {
		t.Errorf("the decision is sent with %q", got)
	}
	if given[0].Handover != "" {
		t.Error("the decision given was changed")
	}
	if got := (Overview{}).WithHandover(handoverPlace); got.Decisions != nil || got.Handover != "" {
		t.Errorf("an answer without decisions or cards gained some, or a text: %q", got.Handover)
	}
	if got, want := RecordHandover(DecisionRecord{Line: "Kept off on 2026-12-10: still the vendor's call; review by 2027-03-10"}),
		"Decided since\nKept off on 2026-12-10: still the vendor's call; review by 2027-03-10"; got != want {
		t.Errorf("a record made since: %q", got)
	}
	if got := RecordHandover(DecisionRecord{}); got != "" {
		t.Errorf("a record without a line: %q", got)
	}
}

// The plan's words, pinned with the same cases as the Maintenance plan row on screen
// (web/scripts/handover.test.ts, "the maintenance plan's words").
func TestPlanWords(t *testing.T) {
	for status, want := range map[string]string{
		PlanInPlace: "in place", PlanOtherJob: "in place (another job)", PlanNeverRan: "not run yet", PlanMissing: "missing",
		PlanDisabled: "disabled", PlanFailing: "failing", PlanNotNeeded: "not needed", PlanOptional: "optional",
		PlanUnknown: "not read", PlanOverdue: "not run", "something-new": "something-new",
	} {
		if got := PlanStatusWord(status); got != want {
			t.Errorf("status %q: %q, want %q", status, got, want)
		}
	}
	for want, p := range map[string]PlanPiece{
		"kakapo: Shop full backup, daily 22:00; last run 2026-11-03 22:00 (succeeded, 4 min); next 2026-11-04 22:00": {
			Job: "kakapo: Shop full backup", Schedule: "daily 22:00", LastRun: "2026-11-03 22:00", LastOutcome: "succeeded", LastDuration: "4 min", NextRun: "2026-11-04 22:00"},
		"Nightly; last run 2026-11-03 01:00 (failed)": {Job: "Nightly", LastRun: "2026-11-03 01:00", LastOutcome: "failed"},
		"Nightly; last run 2026-11-03 01:00":          {Job: "Nightly", LastRun: "2026-11-03 01:00"},
		"Nightly, Sunday 01:00; not run yet":          {Job: "Nightly", Schedule: "Sunday 01:00"},
	} {
		if got := PlanJobWords(p); got != want {
			t.Errorf("job words: %q, want %q", got, want)
		}
	}
}

// The whole plan as a block: the table padded by characters, a piece without a job says why not, the
// sources once for each kind of piece.
func TestPlanHandover(t *testing.T) {
	plan := MaintenancePlan{
		Note:  "msdb could not be read.",
		Order: "Backups first, then the check.",
		Pieces: []PlanPiece{
			{ID: PieceFullBackup, Title: "Full backup", Cadence: "daily 22:00", Status: PlanInPlace, Job: "kakapo: Stock full backup",
				Schedule: "daily 22:00", LastRun: "2026-12-09 22:00", LastOutcome: "succeeded", LastDuration: "4 min", NextRun: "2026-12-10 22:00",
				Source: "Microsoft Learn: Back up and restore."},
			{ID: PieceIndexes, Title: "Índices", Cadence: "Sunday 03:00", Status: PlanOptional, Note: "Offered, not counted.", Source: "Ola Hallengren."},
			{ID: PieceIndexes, Title: "Índices (archive)", Cadence: "Sunday 04:00", Status: "new-status", Source: "Ola Hallengren."},
		},
	}
	want := strings.Join([]string{
		"Maintenance plan for SQL01\\WMS / Stock\nAs of 2026-12-10 09:21 (UTC+2)",
		"msdb could not be read.",
		strings.Join([]string{
			"Piece             | Status     | Proposed     | Job, or why not",
			"------------------|------------|--------------|----------------",
			"Full backup       | in place   | daily 22:00  | kakapo: Stock full backup, daily 22:00; last run 2026-12-09 22:00 (succeeded, 4 min); next 2026-12-10 22:00",
			"Índices           | optional   | Sunday 03:00 | Offered, not counted.",
			"Índices (archive) | new-status | Sunday 04:00 |",
		}, "\n"),
		"Why these times\nBackups first, then the check.",
		"Sources\n- Full backup (daily 22:00): Microsoft Learn: Back up and restore.\n- Índices (Sunday 03:00): Ola Hallengren.",
		"From kakapo build 2026.11.03-abc123",
	}, "\n\n")
	if got := PlanHandover(plan, handoverPlace, handoverAsOf); got != want {
		t.Errorf("got:\n%s\n\nwant:\n%s", got, want)
	}

	// The card's answer carries it, as of the card's read, and the plan given is left as it is: the
	// read was stored before, so the case file keeps no text.
	at := handoverAsOf
	d := CardDetail{Card: Card{ID: CardUpkeep, AsOf: &at}, MaintenancePlan: &plan}
	out := d.WithHandover(handoverPlace)
	if out.MaintenancePlan.Handover != want || plan.Handover != "" || d.MaintenancePlan.Handover != "" {
		t.Errorf("the card's plan: sent %q, kept %q", out.MaintenancePlan.Handover, plan.Handover)
	}
}

// The blocking page's text ends with when it was read and the build; the query and tuning pages' with
// the build. An unknown build leaves its line out.
func TestPageTextsEndWithWhenAndTheBuild(t *testing.T) {
	tree := BlockingTree{CapturedAt: handoverAsOf, Handover: "Blocking chain on SQL01\n\nNothing is blocked."}
	if got, want := tree.WithHandover(handoverPlace).Handover,
		"Blocking chain on SQL01\n\nNothing is blocked.\n\nAs of 2026-12-10 09:21 (UTC+2)\nFrom kakapo build 2026.11.03-abc123"; got != want {
		t.Errorf("the blocking text: %q", got)
	}
	if got, want := tree.WithHandover(HandoverPlace{Zone: handoverZone}).Handover,
		"Blocking chain on SQL01\n\nNothing is blocked.\n\nAs of 2026-12-10 09:21 (UTC+2)"; got != want {
		t.Errorf("the blocking text without a build: %q", got)
	}
	if got := WithBuildLine("Query 0xAB in Stock", "2026.11.03-abc123"); got != "Query 0xAB in Stock\n\nFrom kakapo build 2026.11.03-abc123" {
		t.Errorf("with the build line: %q", got)
	}
	if got := WithBuildLine("Query 0xAB in Stock", ""); got != "Query 0xAB in Stock" {
		t.Errorf("without a build: %q", got)
	}
}

// The database page as text: what the page hands the assistant when the person asks about it.
func TestOverviewHandover(t *testing.T) {
	o := Overview{
		Database:  DatabaseStatus{Name: "Sales", State: "ONLINE", ReadOnly: true},
		CheckedAt: handoverAsOf,
		RedFlags:  RedFlags{Flags: []RedFlag{{Sentence: "No full backup in 9 days."}}, Rest: []RedFlag{{Sentence: "CHECKDB has never run."}}},
		Cards: []Card{
			{Title: "Backups and data safety", Question: "Could we get the data back?", StatusText: "Act now", Verdict: "No full backup in 9 days.", ToDo: 3, ForClientIT: 2, Fixable: 1},
			{Title: "Design", Question: "Is the design sound?", StatusText: "Not read yet"},
		},
		MaintenancePlan: &PlanStatus{Status: "amber", Text: "2 of 7 pieces in place"},
	}
	want := strings.Join([]string{
		"Database Sales on SQL01\\WMS",
		"As of " + handoverTime(handoverAsOf, handoverPlace.Zone),
		"",
		"The database is read-only.",
		"",
		"Needs attention now",
		"- No full backup in 9 days.",
		"- CHECKDB has never run.",
		"",
		"Backups and data safety: Act now",
		"Could we get the data back?",
		"No full backup in 9 days.",
		"3 to do, 2 for the client's IT, 1 can be applied from kakapo.",
		"",
		"Design: Not read yet",
		"Is the design sound?",
		"",
		"Maintenance plan",
		"2 of 7 pieces in place",
		"",
		handoverBuild(handoverPlace.Version),
	}, "\n")
	if got := o.WithHandover(handoverPlace).Handover; got != want {
		t.Errorf("the database page as text:\n%s\nwant:\n%s", got, want)
	}
	// With a decision: its block under a line of dashes, and the build line once, from that block.
	o.Decisions = []Decision{handoverDecision}
	got := o.WithHandover(handoverPlace).Handover
	block := DecisionHandover(handoverDecision, handoverPlace, handoverAsOf)
	if !strings.HasSuffix(got, "2 of 7 pieces in place\n\n"+handoverDashes+"\n\n"+block) || strings.Count(got, "From kakapo build") != 1 {
		t.Errorf("the database page with a decision:\n%s", got)
	}
}
