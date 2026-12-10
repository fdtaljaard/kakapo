package service

import (
	"context"
	"os"
	"strings"
	"testing"

	"sqlmonitor/internal/domain"
)

// TestHandoverLive checks review step 6 on a live instance when SQLMONITOR_TEST_HOST names a server and
// SQLMONITOR_TEST_DB a database on it: every finding an answer carries has its hand-over text, naming
// the server as it names itself and the database, and nothing the case file keeps has one. It runs the
// three reports (the deadlock report, the blocking history and the CHECKDB estimate) and reads the six
// cards; it changes nothing on the server.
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
	if n < 10 {
		t.Errorf("only %d findings were sent: too few to prove anything", n)
	}
	t.Logf("%d findings sent, each with its text", n)
}
