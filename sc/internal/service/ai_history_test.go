package service

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"sqlmonitor/internal/ai"
	"sqlmonitor/internal/domain"
	"sqlmonitor/internal/store"
)

// historyFixture fills a case file with the history of two databases of one server, Sales and Stock,
// and a little that is server-wide. Everything of Stock carries the word "Stock", so a test can tell
// that none of it was read for a question about Sales.
func historyFixture(t *testing.T, st *store.Store) int64 {
	t.Helper()
	ctx := context.Background()
	srv, err := st.InsertServer(ctx, domain.ServerInput{Name: "A", Host: "a.invalid", Auth: domain.AuthWindows}, domain.ConnectionInfo{})
	if err != nil {
		t.Fatal(err)
	}
	id := srv.ID
	t0 := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	text := func(s string) *string { return &s }

	// The settings, read twice: each database's recovery model and the server's memory cap changed between.
	for i, items := range []map[string]*string{
		{"db/Sales/present": text("yes"), "db/Sales/recovery_model": text("SIMPLE"), "db/Stock/present": text("yes"),
			"db/Stock/recovery_model": text("SIMPLE"), domain.ItemMaxServerMemory: text("4096")},
		{"db/Sales/present": text("yes"), "db/Sales/recovery_model": text("FULL"), "db/Stock/present": text("yes"),
			"db/Stock/recovery_model": text("BULK_LOGGED"), domain.ItemMaxServerMemory: text("8192")},
	} {
		if _, _, err := st.RecordBaseline(ctx, id, domain.BaselineFacts{Items: items}, t0.Add(time.Duration(i)*time.Hour), domain.BaselineRead, ""); err != nil {
			t.Fatal(err)
		}
	}
	// kakapo's own log: an index on each database.
	for _, db := range []string{"Sales", "Stock"} {
		start := t0.Add(3 * time.Hour)
		end := start.Add(time.Minute)
		base := domain.ActionLogRow{ActionID: "act-" + db, ServerID: id, LoggedAt: start, StartedAt: start, WindowsUser: `EXAMPLE\dba`,
			KakapoHost: "LAPTOP-01", Database: db, Object: "dbo.Orders", ChangeType: "INDEX", FixID: "create-index",
			Description: "Create index IX_" + db + "Marker on " + db, Statement: "CREATE INDEX IX_" + db + "Marker ON dbo.Orders (Id);"}
		started, ended := base, base
		started.Phase = domain.ActionStarted
		ended.Phase, ended.EndedAt, ended.Outcome, ended.Result = domain.ActionEnded, &end, domain.OutcomeVerified, "present, verified"
		for _, r := range []domain.ActionLogRow{started, ended} {
			if err := st.InsertActionLog(ctx, r); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Changes seen on the server, and one recorded by hand for the whole server.
	for _, c := range []domain.Change{
		{ServerID: id, Database: "Sales", ChangedAt: t0.Add(4 * time.Hour), Object: "dbo.SalesMarker", ChangeType: "PROCEDURE",
			Description: `Procedure dbo.SalesMarker altered by EXAMPLE\dev on PC01 (Microsoft SQL Server Management Studio)`, Result: domain.ChangeSeenOnServer},
		{ServerID: id, Database: "Stock", ChangedAt: t0.Add(4 * time.Hour), Object: "dbo.StockMarker", ChangeType: "PROCEDURE",
			Description: `Procedure dbo.StockMarker altered by EXAMPLE\dev on PC01 (Microsoft SQL Server Management Studio)`, Result: domain.ChangeSeenOnServer},
		{ServerID: id, ChangedAt: t0.Add(5 * time.Hour), Object: "Windows", ChangeType: "OTHER",
			Description: "Windows updates installed on the server", Result: domain.ChangeRecordedByHand},
	} {
		if _, err := st.InsertChange(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	// A decision on each database.
	for _, r := range []domain.DecisionRecord{
		{ServerID: id, Database: "Sales", Decision: domain.DecisionRowVersioning, DecidedAt: t0, DecidedBy: `EXAMPLE\dba`,
			Choice: domain.ChoiceKeep, Verdict: domain.DecisionNotNeeded, Reason: "The vendor has not said yes", ReviewOn: "2027-03-01"},
		{ServerID: id, Database: "Stock", Decision: domain.DecisionRowVersioning, DecidedAt: t0, DecidedBy: `EXAMPLE\dba`,
			Choice: domain.ChoiceLater, Verdict: domain.DecisionNotNeeded, Reason: "Stock count first", ReviewOn: "2027-03-01"},
	} {
		if _, err := st.InsertDecision(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	// Two reads of the Sales Backups card, one of the Stock one.
	keep := func(db, verdict, object string) {
		t.Helper()
		card := domain.Card{ID: domain.CardBackups, Status: domain.StatusAmber, StatusText: "1 thing to do", Verdict: verdict, ToDo: 1}
		f := domain.Finding{CheckID: "BAK02", Severity: domain.SeverityHigh, Owner: domain.OwnerClientIT, Object: object,
			Finding: verdict, DoThis: "Schedule log backups."}
		if _, _, err := st.KeepCardRead(ctx, id, db, card, []domain.Finding{f}, nil); err != nil {
			t.Fatal(err)
		}
	}
	keep("Sales", "No log backup in 2 days.", "SalesOld")
	keep("Sales", "No log backup in 3 days.", "SalesNew")
	keep("Stock", "No log backup in 9 days.", "StockMarker")
	return id
}

// runHistory runs read_history of an ask about serverID and database once.
func runHistory(t *testing.T, reach AgentReach, serverID int64, database, what string, use *agentUse) string {
	t.Helper()
	for _, tool := range agentTools(reach, serverID, database, nil, false, use) {
		if tool.Name == toolReadHistory {
			out, err := tool.Run(context.Background(), json.RawMessage(`{"what":"`+what+`"}`))
			if err != nil {
				t.Fatalf("read_history %s: %v", what, err)
			}
			return out
		}
	}
	t.Fatal("there is no read_history tool")
	return ""
}

// A question about a database reads that database's history and what is server-wide, from the case
// file, in kakapo's own words: never another database's.
func TestHistoryOfADatabase(t *testing.T) {
	svc, st, _, _, _ := newAIService(t)
	id := historyFixture(t, st)
	use := &agentUse{}

	changes := runHistory(t, svc.Service, id, "Sales", "changes", use)
	for _, want := range []string{historyHead, "SalesMarker", "IX_SalesMarker", "Windows updates installed on the server", "SIMPLE to FULL",
		`By EXAMPLE\dev on PC01`, `EXAMPLE\dba`} {
		if !strings.Contains(changes, want) {
			t.Errorf("the changes do not say %q:\n%s", want, changes)
		}
	}
	// Server-wide: the memory cap, as the What changed? screen words it.
	rows, err := svc.ChangeHistory(context.Background(), id, "Sales")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if !strings.Contains(changes, r.Line) {
			t.Errorf("the changes do not carry the screen's line %q", r.Line)
		}
		if r.Database != "" && r.Database != "Sales" {
			t.Errorf("a row of another database: %+v", r)
		}
	}
	if len(rows) != 5 {
		t.Errorf("%d rows for Sales, want 5 (its recovery model, the memory cap, its index, its procedure, the Windows updates)", len(rows))
	}

	decisions := runHistory(t, svc.Service, id, "Sales", "decisions", use)
	if !strings.Contains(decisions, "Kept off on 2026-12-01: The vendor has not said yes; review by 2027-03-01") {
		t.Errorf("the decisions:\n%s", decisions)
	}

	reads := runHistory(t, svc.Service, id, "Sales", "backups", use)
	newest, older := strings.Index(reads, "SalesNew"), strings.Index(reads, "SalesOld")
	if newest < 0 || older < newest || !strings.Contains(reads, "the case file holds 2 reads") || !strings.Contains(reads, "What to do") ||
		!strings.Contains(reads, "Backups and data safety: 1 thing to do") {
		t.Errorf("the reads, newest first with the newest in full:\n%s", reads)
	}
	if strings.Contains(reads[older-200:], "What to do") {
		t.Errorf("an earlier read is given in full:\n%s", reads)
	}

	for what, text := range map[string]string{"changes": changes, "decisions": decisions, "backups": reads} {
		if strings.Contains(text, "Stock") || strings.Contains(text, "BULK_LOGGED") {
			t.Errorf("%s: another database's history leaked in:\n%s", what, text)
		}
		if strings.Contains(text, "Left out") {
			t.Errorf("%s: something was left out of a small history:\n%s", what, text)
		}
	}
	want := []string{"kakapo's record of what changed on this server", "the decisions recorded on this database",
		"kakapo's earlier reads of the Backups and data safety card"}
	if !reflect.DeepEqual(use.historyRead, want) {
		t.Errorf("noted %v, want %v", use.historyRead, want)
	}
	// A card never read says so.
	if got := runHistory(t, svc.Service, id, "Sales", "design", use); !strings.Contains(got, "no stored read of the Database design card") {
		t.Errorf("a card never read: %s", got)
	}
}

// A question about the server with no database sees the server's whole change list, as the What changed?
// page lists it, and is told that reads and decisions are kept for a database. A question about no
// server reads nothing at all.
func TestHistoryWithoutADatabaseOrAServer(t *testing.T) {
	svc, st, _, _, _ := newAIService(t)
	id := historyFixture(t, st)

	changes := runHistory(t, svc.Service, id, "", "changes", &agentUse{})
	if !strings.Contains(changes, "Windows updates installed on the server") || !strings.Contains(changes, "8192") {
		t.Errorf("the server-wide changes:\n%s", changes)
	}
	if !strings.Contains(changes, "Sales") || !strings.Contains(changes, "Stock") {
		t.Errorf("a question about the server does not list every database's changes:\n%s", changes)
	}
	if strings.Contains(changes, "Left out") {
		t.Errorf("something was left out of a small history:\n%s", changes)
	}
	for what, words := range map[string]string{"decisions": "decisions", "backups": "the reads of a card"} {
		if got := runHistory(t, svc.Service, id, "", what, &agentUse{}); got != fmt.Sprintf(historyNoDatabase, words) {
			t.Errorf("%s without a database: %q", what, got)
		}
	}

	reach, use := &recordingReach{}, &agentUse{}
	for _, what := range historyKinds() {
		if got := runHistory(t, reach, 0, "", what, use); got != historyNoServer {
			t.Errorf("%s with no server: %q", what, got)
		}
	}
	if len(reach.calls) != 0 || len(use.historyRead) != 0 {
		t.Errorf("a question about no server reached %v and noted %v", reach.calls, use.historyRead)
	}
}

// One call returns a bounded part, newest first, in whole items, and says what it left out.
func TestHistoryIsBounded(t *testing.T) {
	at := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	rows := []domain.AuditRow{}
	for i := 0; i < historyMaxChanges+15; i++ {
		rows = append(rows, domain.AuditRow{Line: fmt.Sprintf("change %03d", i)})
	}
	got := changesHistoryText(rows, "Sales")
	if !strings.Contains(got, "change 059") || strings.Contains(got, "change 060") || !strings.Contains(got, "Left out: 15 older changes") {
		t.Errorf("by count:\n%s", got)
	}

	long := []domain.AuditRow{}
	for i := 0; i < 10; i++ {
		long = append(long, domain.AuditRow{Line: fmt.Sprintf("%d", i) + strings.Repeat("x", 2999)})
	}
	got = changesHistoryText(long, "Sales")
	if n := utf8.RuneCountInString(got); n > historyMaxChars || !strings.Contains(got, "Left out: 4 older changes") || !strings.Contains(got, "\n5xxx") {
		t.Errorf("by length (%d characters): %s", n, got[len(got)-200:])
	}

	records := []domain.DecisionRecord{}
	for i := 0; i < historyMaxDecisions+5; i++ {
		records = append(records, domain.DecisionRecord{Decision: domain.DecisionRowVersioning, Line: fmt.Sprintf("record %02d", i)})
	}
	got = decisionsHistoryText(records)
	if !strings.Contains(got, "record 19") || strings.Contains(got, "record 20") || !strings.Contains(got, "Left out: 5 older records") {
		t.Errorf("decisions:\n%s", got)
	}

	// Reads: the newest in full until the length runs out, mid-read; the rest are counted.
	finding := domain.Finding{CheckID: "BAK02", Severity: domain.SeverityHigh, Finding: strings.Repeat("y", 3000)}
	reads := []domain.StoredCardRead{}
	for i := 0; i < 3; i++ {
		r := domain.StoredCardRead{Card: domain.Card{ID: domain.CardBackups, StatusText: "To do"}, CapturedAt: at.Add(-time.Duration(i) * time.Hour)}
		for j := 0; j < 10; j++ {
			r.Findings = append(r.Findings, finding)
		}
		reads = append(reads, r)
	}
	got = readsHistoryText(domain.CardDefs[0], reads, 12, domain.HandoverPlace{})
	if n := utf8.RuneCountInString(got); n > historyMaxChars || !strings.Contains(got, "Left out: 4 findings of the last read shown; 11 earlier reads") {
		t.Errorf("reads by length (%d characters): ...%s", n, got[len(got)-300:])
	}
	// The head says what the case file holds, never how many reads follow: here one read fits, and not whole.
	if !strings.Contains(got, "the case file holds 12 reads") || strings.Contains(got, "3 reads") || strings.Count(got, "\nRead 2026-") != 1 {
		t.Errorf("the head of reads cut by length:\n%s", got[:600])
	}
}

// The agent reads the history through an ask with a page; the answer and the log say what it read.
func TestAgentReadsTheHistory(t *testing.T) {
	ctx := context.Background()
	svc, st, _, fake, _ := newAIService(t)
	id := historyFixture(t, st)
	if _, err := svc.SaveAIKey(ctx, goodKey); err != nil {
		t.Fatal(err)
	}
	fake.replies = []string{
		message("tool_use", toolUse("tu_1", "read_history", `{"what":"backups"}`)),
		message("end_turn", text("The log backups stopped two days before this read.")),
	}
	res, err := svc.AskAgent(ctx, "Since when is this so?", id, "Sales", ai.Page{Title: "Backups and data safety", Text: "No log backup in 3 days."})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fake.bodies[1], "SalesNew") || strings.Contains(fake.bodies[1], "StockMarker") {
		t.Errorf("the second request does not carry this database's reads alone")
	}
	want := []string{"kakapo's earlier reads of the Backups and data safety card"}
	if !reflect.DeepEqual(res.HistoryRead, want) {
		t.Errorf("the answer says it read %v, want %v", res.HistoryRead, want)
	}
	calls, err := st.AICalls(ctx)
	if err != nil || len(calls) != 1 || !reflect.DeepEqual(calls[0].HistoryRead, want) {
		t.Errorf("logged %+v, %v", calls, err)
	}
}
