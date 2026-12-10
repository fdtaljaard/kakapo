package service

import (
	"context"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"sqlmonitor/internal/domain"
)

// TestHandoverLive checks review step 6 on a live instance when SQLMONITOR_TEST_HOST names a server and
// SQLMONITOR_TEST_DB a database on it: every finding an answer carries has its hand-over text, naming
// the server as it names itself and the database, and nothing the case file keeps has one. It runs the
// three reports (the deadlock report, the blocking history and the CHECKDB estimate) and reads the six
// cards; it changes nothing on the server. It also checks the texts that are not a finding's: the
// maintenance plan's, each decision's and the blocking page's.
func TestHandoverLive(t *testing.T) {
	host, dbName := os.Getenv("SQLMONITOR_TEST_HOST"), os.Getenv("SQLMONITOR_TEST_DB")
	if host == "" || dbName == "" {
		t.Skip("set SQLMONITOR_TEST_HOST and SQLMONITOR_TEST_DB to check the hand-over texts on a live instance")
	}
	ctx := context.Background()
	s, serverID, db := liveService(t, host)
	var serverName string
	if err := db.QueryRowContext(ctx, "SELECT CAST(@@SERVERNAME AS nvarchar(256))").Scan(&serverName); err != nil {
		t.Fatal(err)
	}

	// The size of each page's text, in characters: what the page would hand the AI (ROADMAP, the AI,
	// item 3) must fit under maxPageText, and a card's is every block it carries, joined.
	sizes := map[string]int{}
	size := func(page string, texts ...string) {
		for _, text := range texts {
			if text != "" {
				sizes[page] += utf8.RuneCountInString(text) + 44 // the line of dashes "Copy all" joins with
			}
		}
	}
	n := 0
	sent := func(where string, findings ...domain.Finding) {
		t.Helper()
		for _, f := range findings {
			n++
			head, _, _ := strings.Cut(f.Handover, "\n")
			if !strings.HasPrefix(head, f.Title+" ("+f.CheckID+", "+string(f.Severity)+")") ||
				!strings.HasSuffix(head, " on "+serverName+" / "+dbName) || !strings.Contains(f.Handover, "\n\nFrom kakapo build ") {
				t.Errorf("%s: %s is sent with the text %q", where, f.CheckID, f.Handover)
			}
		}
	}
	kept := func(where string, findings ...domain.Finding) {
		t.Helper()
		for _, f := range findings {
			if f.Handover != "" {
				t.Errorf("%s: the case file kept the hand-over text of %s", where, f.CheckID)
			}
		}
	}

	deadlocks, err := s.DeadlockReport(ctx, serverID, dbName)
	if err != nil {
		t.Fatal(err)
	}
	sent("the deadlock report", deadlocks.Findings...)
	history, err := s.BlockingHistory(ctx, serverID, dbName, 0)
	if err != nil {
		t.Fatal(err)
	}
	sent("the blocking history", history.Findings...)
	room, err := s.CheckdbRoom(ctx, serverID, dbName)
	if err != nil {
		t.Fatal(err)
	}
	sent("the CHECKDB room", room.Finding)

	if r, err := s.store.LastDeadlockReport(ctx, serverID, dbName); err != nil || r == nil {
		t.Fatalf("the stored deadlock report: %v, %v", r, err)
	} else {
		kept("the deadlock report", r.Findings...)
	}
	if h, err := s.store.LastBlockingHistory(ctx, serverID, dbName); err != nil || h == nil {
		t.Fatalf("the stored blocking history: %v, %v", h, err)
	} else {
		kept("the blocking history", h.Findings...)
	}
	if r, err := s.store.LastCheckdbRoom(ctx, serverID, dbName); err != nil || r == nil {
		t.Fatalf("the stored CHECKDB room: %v, %v", r, err)
	} else {
		kept("the CHECKDB room", r.Finding)
	}

	for _, def := range domain.CardDefs {
		// Twice: the second read takes the stored reports back from the case file.
		for range 2 {
			d, err := s.CardDetail(ctx, serverID, dbName, string(def.ID))
			if err != nil {
				t.Fatalf("%s: %v", def.ID, err)
			}
			sent(string(def.ID), d.Findings...)
			sizes["card "+string(def.ID)] = 0
			for _, f := range d.Findings {
				size("card "+string(def.ID), f.Handover)
			}
			if d.Deadlocks != nil {
				sent(string(def.ID)+", deadlocks", d.Deadlocks.Findings...)
			}
			if d.Blocking != nil {
				sent(string(def.ID)+", blocking history", d.Blocking.Findings...)
			}
			if d.CheckdbRoom != nil {
				sent(string(def.ID)+", CHECKDB room", d.CheckdbRoom.Finding)
			}
			for _, f := range d.Findings {
				stored, err := s.store.LastFindings(ctx, serverID, dbName, def.ID, f.CheckID)
				if err != nil {
					t.Fatal(err)
				}
				kept(string(def.ID), stored...)
			}
		}
	}
	// The texts that are not a finding's (the AI's page context, ROADMAP): the maintenance plan's on the
	// Upkeep card, each decision's on the database page, and the blocking page's own.
	where := serverName + " / " + dbName
	upkeep, err := s.CardDetail(ctx, serverID, dbName, string(domain.CardUpkeep))
	if err != nil {
		t.Fatal(err)
	}
	if plan := upkeep.MaintenancePlan; plan == nil {
		t.Error("the Upkeep card carries no maintenance plan")
	} else if !strings.HasPrefix(plan.Handover, "Maintenance plan for "+where+"\nAs of ") || !strings.Contains(plan.Handover, "\nPiece ") ||
		!strings.Contains(plan.Handover, "\n\nFrom kakapo build ") {
		t.Errorf("the maintenance plan is sent with the text %q", plan.Handover)
	} else {
		size("card upkeep", plan.Handover)
	}
	page, err := s.Overview(ctx, serverID, dbName)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Decisions) == 0 {
		t.Error("the database page carries no decision")
	}
	for _, d := range page.Decisions {
		head, _, _ := strings.Cut(d.Handover, "\n")
		if !strings.HasPrefix(head, d.Title+" ("+d.CheckID+"): "+d.Tag) || !strings.HasSuffix(head, " on "+where) ||
			!strings.Contains(d.Handover, "\nAs of ") || !strings.Contains(d.Handover, "\n\nFrom kakapo build ") {
			t.Errorf("the decision %s is sent with the text %q", d.CheckID, d.Handover)
		}
		size("decision "+d.CheckID, d.Handover)
	}
	if page.Handover == "" {
		t.Error("the database page was sent with no text of its own")
	}
	sizes["the database page"] = utf8.RuneCountInString(page.Handover)
	t.Logf("the database page as text:\n%s", page.Handover)
	tree, err := s.Blocking(ctx, serverID, dbName)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(tree.Handover, "Blocking chain on ") || !strings.Contains(tree.Handover, "\n\nAs of ") ||
		!strings.Contains(tree.Handover, "\nFrom kakapo build ") {
		t.Errorf("the blocking page is sent with the text %q", tree.Handover)
	}
	size("blocking", tree.Handover)
	for page, chars := range sizes {
		t.Logf("%s: %d characters of %d", page, chars, maxPageText)
		if chars > maxPageText {
			t.Errorf("%s is %d characters: more than an ask may carry (%d)", page, chars, maxPageText)
		}
	}

	if n < 10 {
		t.Errorf("only %d findings were sent: too few to prove anything", n)
	}
	t.Logf("%d findings sent, each with its text", n)
}
