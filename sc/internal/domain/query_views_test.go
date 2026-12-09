package domain

import (
	"strings"
	"testing"
	"time"
)

// docs/troubleshooting-review-views.md, item 2: what the query page says about a query over a view.

// A lookup in a view of this database whose tables are all another database's (an ERP beside it), with
// a missing index hint on one of them.
const otherDatabasePlanXML = `<ShowPlanXML xmlns="http://schemas.microsoft.com/sqlserver/2004/07/showplan" Version="1.564" Build="16.0.1210.3">
<BatchSequence><Batch><Statements><StmtSimple StatementText="SELECT * FROM dbo.ItemView WHERE Code = @code" StatementId="1" StatementType="SELECT">
 <QueryPlan>
  <MissingIndexes><MissingIndexGroup Impact="61"><MissingIndex Database="[ErpDb]" Schema="[dbo]" Table="[Item]">
   <ColumnGroup Usage="EQUALITY"><Column Name="[Code]" ColumnId="2"/></ColumnGroup>
  </MissingIndex></MissingIndexGroup></MissingIndexes>
  <RelOp NodeId="0"><IndexScan><Object Database="[ErpDb]" Schema="[dbo]" Table="[Item]" Index="[PK_Item]"/></IndexScan></RelOp>
  <RelOp NodeId="1"><IndexScan><Object Database="[ErpDb]" Schema="[dbo]" Table="[ItemOption]" Index="[PK_ItemOption]"/></IndexScan></RelOp>
  <RelOp NodeId="2"><IndexScan><Object Database="[tempdb]" Schema="[dbo]" Table="[#w]"/></IndexScan></RelOp>
 </QueryPlan>
</StmtSimple></Statements></Batch></BatchSequence></ShowPlanXML>`

func otherDatabaseFacts() QueryFacts {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	return QueryFacts{
		Database: "Sandbox", QueryHash: "0xF300000000000001", ServerNow: now, UTCOffsetMinutes: 120, QueryStoreState: "READ_WRITE",
		Text: "SELECT * FROM dbo.ItemView WHERE Code = @code",
		Plans: []QueryStorePlanFact{{PlanID: 7, QueryID: 3, Runs: 1000, CPU: 1000 * 791000, Duration: 1000 * 2200000, Reads: 1000 * 7901,
			TempdbKB: 1000 * 42624, LastRun: qPtime(now.Add(-time.Minute)), Plan: otherDatabasePlanXML}},
		History: []QueryHourFact{{Hour: now.Add(-time.Hour), PlanID: 7, Runs: 1000, CPU: 1000 * 791000, Duration: 1000 * 2200000, Reads: 1000 * 7901}},
		// collect.QueryDetail looked the plan's tables up in Sandbox, as for a restored copy: none is there.
		Tables: []QueryTableFact{{Schema: "dbo", Table: "Item"}, {Schema: "dbo", Table: "ItemOption"}},
	}
}

// Tables found nowhere in this database are another database's: one sentence names them, no "not
// found" rows, and no index is offered on them.
func TestQueryOtherDatabaseTables(t *testing.T) {
	d := BuildQueryDetail(otherDatabaseFacts(), true)
	text := explainTexts(d)
	want := "It reads tables in another database, ErpDb (dbo.Item and dbo.ItemOption). Their size, statistics and indexes are not read from Sandbox's page: " +
		"open ErpDb in kakapo to see them. kakapo offers no change to another database from here."
	if !strings.Contains(text, want) {
		t.Errorf("explain lacks the other database in:\n%s", text)
	}
	if len(d.Tables) != 0 {
		t.Errorf("tables %+v", d.Tables)
	}
	mi := d.Plans[0].MissingIndexes
	if len(mi) != 1 || mi[0].Action != nil || mi[0].Table != "[ErpDb].[dbo].[Item]" || mi[0].TableName != "ErpDb.dbo.Item" {
		t.Errorf("missing index %+v", mi)
	}
	if !strings.Contains(text, "SQL Server suggests an index on ErpDb.dbo.Item (Code)") || strings.Contains(text, "Create the index") {
		t.Errorf("index sentence in:\n%s", text)
	}
	if !strings.Contains(d.Handover, "It reads tables in another database, ErpDb") {
		t.Errorf("hand-over lacks the other database:\n%s", d.Handover)
	}

	// A restored copy: the same shape of plan, but its tables are here. Nothing is said, the index is offered.
	f := otherDatabaseFacts()
	f.Tables = []QueryTableFact{{Schema: "dbo", Table: "Item", Found: true, Rows: 10, Stats: 1}, {Schema: "dbo", Table: "ItemOption"}}
	d = BuildQueryDetail(f, true)
	if strings.Contains(explainTexts(d), "another database") || len(d.Tables) != 2 {
		t.Errorf("restored copy: tables %+v explain:\n%s", d.Tables, explainTexts(d))
	}
	if mi := d.Plans[0].MissingIndexes; len(mi) != 1 || mi[0].Action == nil || mi[0].Action.Options["table"] != "[Sandbox].[dbo].[Item]" {
		t.Errorf("restored copy: missing index %+v", mi)
	}

	// The tables could not be read: the restored copy stands, as before.
	f = otherDatabaseFacts()
	f.Tables, f.TablesError = nil, "permission denied"
	if d = BuildQueryDetail(f, true); strings.Contains(explainTexts(d), "another database") {
		t.Errorf("unread tables:\n%s", explainTexts(d))
	}

	// A system database cannot be opened in kakapo, so the sentence does not say to.
	if line := qOtherDatabaseLine("Sandbox", []qOtherTables{{Database: "msdb", Tables: []string{"dbo.backupset"}}}); strings.Contains(line, "open msdb") ||
		!strings.Contains(line, "are not read from Sandbox's page. kakapo offers no change") {
		t.Errorf("system database: %q", line)
	}

	// A plan that names this database and another: the other's tables are named, this one's rows stay.
	d = BuildQueryDetail(regressedQueryFacts(), true)
	if !strings.Contains(explainTexts(d), "It reads tables in another database, OtherDb (dbo.Elsewhere).") || len(d.Tables) != 2 {
		t.Errorf("mixed plan: tables %+v explain:\n%s", d.Tables, explainTexts(d))
	}
}

// TempDB per run of the plan in use, from QRY01's bar.
func TestQueryTempdbLine(t *testing.T) {
	d := BuildQueryDetail(otherDatabaseFacts(), true)
	if text := explainTexts(d); !strings.Contains(text, "Each run uses about 42 MB of TempDB: a sort or a join too big for its memory is written there, or the statement fills a temporary table.") {
		t.Errorf("explain lacks TempDB in:\n%s", text)
	}
	// 2 MB a run is under the bar.
	if text := explainTexts(BuildQueryDetail(regressedQueryFacts(), true)); strings.Contains(text, "of TempDB") {
		t.Errorf("TempDB said under the bar:\n%s", text)
	}
	if w := QueryWaitWords("Other Disk IO"); !strings.Contains(w, "written to TempDB") {
		t.Errorf("wait words %q", w)
	}
}

func TestQueryTextNames(t *testing.T) {
	for _, c := range []struct {
		text, object string
		want         bool
	}{
		{"SELECT * FROM dbo.TrackingView ORDER BY Barcode", "dbo.TrackingView", true},
		{"SELECT * FROM [dbo].[TrackingView] v", "dbo.TrackingView", true},
		{"select * from trackingview", "dbo.TrackingView", true},
		{"SELECT * FROM Sandbox..TrackingView", "dbo.TrackingView", true},
		{"SELECT * FROM Sandbox.dbo.TrackingView", "dbo.TrackingView", true},
		{"SELECT * FROM dbo.TrackingView", "TrackingView", true},
		{"SELECT * FROM audit.TrackingView", "dbo.TrackingView", false},
		{"SELECT * FROM dbo.TrackingViewOld", "dbo.TrackingView", false},
		{"SELECT * FROM dbo.MyTrackingView", "dbo.TrackingView", false},
		{"SELECT * FROM dbo.Tracking", "dbo.TrackingView", false},
		{"SELECT Status FROM dbo.Orders WHERE Status = 1", "dbo.Status", false},
		{"SELECT o.Status FROM dbo.Orders o\r\n JOIN  [Status] s ON s.ID = o.Status", "dbo.Status", true},
		{"EXEC PickList @id = 1", "dbo.PickList", true},
		{"SELECT 1", "?", false},
	} {
		if got := qTextNames(c.text, c.object); got != c.want {
			t.Errorf("qTextNames(%q, %q) = %v", c.text, c.object, got)
		}
	}
}

// A view altered outside kakapo, minutes before the plan in use began, is in the events and in the
// verdict's "what changed"; changes to objects the query does not use are not.
func TestQuerySeenEvents(t *testing.T) {
	f := fixedQueryFacts()
	at := time.Date(2026, 11, 4, 13, 30, 0, 0, time.UTC) // four minutes before plan 270017 was compiled
	f.Changes = []Change{
		{Database: "Sandbox", ChangedAt: at, Object: "dbo.TrackingView", ChangeType: "VIEW",
			Description: `View dbo.TrackingView altered by DOMAIN\jane on PC01 (Microsoft SQL Server Management Studio)`, Result: ChangeSeenOnServer},
		{Database: "Sandbox", ChangedAt: at, Object: "dbo.OtherView", ChangeType: "VIEW", Description: "View dbo.OtherView altered by x", Result: ChangeSeenOnServer},
		{Database: "Elsewhere", ChangedAt: at, Object: "dbo.TrackingView", ChangeType: "VIEW", Description: "View dbo.TrackingView altered by y", Result: ChangeSeenOnServer},
		{Database: "Sandbox", ChangedAt: at.Add(time.Minute), Object: "dbo.Tracking.IX_New", ChangeType: "INDEX",
			Description: "Index dbo.Tracking.IX_New created by sa", Result: ChangeSeenOnServer},
		{Database: "Sandbox", ChangedAt: at.Add(2 * time.Minute), Object: "7 objects", ChangeType: ChangeTypeDeploy,
			Description: `Deploy by DOMAIN\build on BUILD01 (DacFx): 7 objects (6 procedures, 1 view)`,
			Statement:   "Procedure dbo.Unrelated altered\nView dbo.TrackingView altered\nView dbo.TrackingView altered", Result: ChangeSeenOnServer},
	}
	d := BuildQueryDetail(f, true)
	seen := []string{}
	for _, e := range d.Events {
		if e.Kind == QueryEventSeen {
			seen = append(seen, e.Text)
		}
	}
	want := []string{
		`View dbo.TrackingView altered by DOMAIN\jane on PC01 (Microsoft SQL Server Management Studio).`,
		"Index dbo.Tracking.IX_New created by sa.",
		`View dbo.TrackingView altered (deploy by DOMAIN\build on BUILD01 (DacFx)).`,
	}
	if strings.Join(seen, "\n") != strings.Join(want, "\n") {
		t.Errorf("seen events:\n%s", strings.Join(seen, "\n"))
	}
	v := d.Verdict
	if v == nil || !v.Since.Equal(time.Date(2026, 11, 4, 13, 34, 0, 0, time.UTC)) {
		t.Fatalf("verdict %+v", v)
	}
	changed := []string{}
	for _, e := range v.Changed {
		changed = append(changed, e.Text)
	}
	if got := strings.Join(changed, "\n"); !strings.Contains(got, want[0]+"\n"+want[1]+"\n"+want[2]+"\nSQL Server began to use plan 270017") {
		t.Errorf("what changed:\n%s", got)
	}

	// An alter logged at the very moment the new plan began reads before it: the cause, then the plan.
	f = fixedQueryFacts()
	f.Changes = []Change{{Database: "Sandbox", ChangedAt: v.Since, Object: "dbo.TrackingView", ChangeType: "VIEW",
		Description: "View dbo.TrackingView altered by sa", Result: ChangeSeenOnServer}}
	alter, plan := -1, -1
	for i, e := range BuildQueryDetail(f, true).Verdict.Changed {
		if e.Kind == QueryEventSeen {
			alter = i
		}
		if strings.HasPrefix(e.Text, "SQL Server began to use plan 270017") {
			plan = i
		}
	}
	if alter < 0 || plan < 0 || alter > plan {
		t.Errorf("same moment: alter at %d, plan at %d", alter, plan)
	}

	// Slower after the view was altered: What to do names the view and does not promise a plan to force.
	slower := func(changes []Change) *QueryVerdict {
		f := fixedQueryFacts()
		for i, h := range f.History {
			if h.PlanID == 270017 {
				f.History[i].CPU, f.History[i].Duration = h.Runs*300000000, h.Runs*300000000
			}
		}
		f.Changes = changes
		return BuildQueryDetail(f, true).Verdict
	}
	wantToDo := "It got slower after a change to something it uses (view dbo.TrackingView altered, 4 Nov 15:30). Look at that change first: " +
		"a plan from before it may no longer fit, so forcing one may not work. How it works below says where the cost is now."
	if v := slower([]Change{{Database: "Sandbox", ChangedAt: at, Object: "dbo.TrackingView", ChangeType: "VIEW",
		Description: `View dbo.TrackingView altered by DOMAIN\jane on PC01 (Microsoft SQL Server Management Studio)`, Result: ChangeSeenOnServer}}); v == nil || v.Verdict != VerdictSlower || v.ToDo != wantToDo {
		t.Errorf("slower after the alter: %+v", v)
	}
	if v := slower(nil); v == nil || !strings.HasPrefix(v.ToDo, "It got slower when SQL Server began to use plan 270017.") {
		t.Errorf("slower, nothing seen: %+v", v)
	}
	if got := qSeenShort(`View dbo.TrackingView altered (deploy by DOMAIN\build on BUILD01 (DacFx)).`); got != "view dbo.TrackingView altered" {
		t.Errorf("deploy line: %q", got)
	}

	// A statement of a procedure: the procedure altered is its event, though the text does not name it.
	f = fixedQueryFacts()
	f.ObjectName = "dbo.PickList"
	f.Changes = []Change{{Database: "Sandbox", ChangedAt: at, Object: "dbo.PickList", ChangeType: "PROCEDURE",
		Description: "Procedure dbo.PickList altered by sa", Result: ChangeSeenOnServer}}
	n := 0
	for _, e := range BuildQueryDetail(f, true).Events {
		if e.Kind == QueryEventSeen {
			n++
		}
	}
	if n != 1 {
		t.Errorf("procedure altered: %d events", n)
	}
}
