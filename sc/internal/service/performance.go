package service

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"sqlmonitor/internal/collect"
	"sqlmonitor/internal/domain"
)

// deadlockReadTimeout bounds the deadlock report: reading the system_health files can take a
// minute or more on a busy server.
const deadlockReadTimeout = 5 * time.Minute

// readPerformanceFacts reads what the Performance card needs (docs/phase3e-contract.md). When
// nothing can be read, the facts say why, so the card turns grey instead of failing the page.
func readPerformanceFacts(ctx context.Context, db *sql.DB, d domain.DatabaseStatus) domain.PerformanceFacts {
	readCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	f, err := collect.PerformanceFacts(readCtx, db, d.Name)
	if err != nil {
		return domain.PerformanceFacts{Database: d.Name, State: d.State, Error: err.Error()}
	}
	// Phase 5k: the hours of the 8 days before, as the load strip reads them (docs/phase5k-contract.md),
	// for "better or worse than usual". A read that fails leaves the trend out, not the card.
	if f.State == "ONLINE" && f.QuerySource == domain.QuerySourceQueryStore {
		if l, err := collect.LoadHours(readCtx, db, d.Name, domain.LoadFrom(f.ServerNow, 8)); err == nil {
			f.Load = &l
		}
	}
	return f
}

func init() { registerCard(domain.CardPerformance, readPerformanceCard) }

// readPerformanceCard reads the Performance card of one database. The detail carries the last stored
// deadlock report and the last stored blocking history (docs/phase5d-contract.md), each null before
// its first run; reading the card never reads the system_health session.
func readPerformanceCard(ctx context.Context, s *Service, r *cardRun, def domain.CardDef) (domain.CardDetail, error) {
	facts := readPerformanceFacts(ctx, r.db, *r.d)
	// QRY01's archive before an index: the tables that only grow that nothing cleans up. From the
	// Storage facts when this request read them (the database page: no second read), else read for
	// the queries the card found.
	switch {
	case r.storage != nil:
		facts.GrowingCandidates = growingCandidatesOf(*r.storage)
	case facts.Error == "" && facts.State == "ONLINE" && len(facts.TopQueries) > 0:
		facts.GrowingCandidates = readGrowingCandidates(ctx, r.db, r.d.Name, facts.ServerNow)
	}
	last, err := s.store.LastDeadlockReport(ctx, r.serverID, r.d.Name)
	if err != nil {
		return domain.CardDetail{}, err
	}
	blocking, err := s.store.LastBlockingHistory(ctx, r.serverID, r.d.Name)
	if err != nil {
		return domain.CardDetail{}, err
	}
	card, findings, checks := domain.BuildPerformanceCard(facts, def, last, blocking)
	// The create-index fix of each WRK03 finding, with its options (docs/phase4c-contract.md, part 3),
	// and the archive fix of each QRY01 finding that says to archive before an index.
	return domain.CardDetail{Card: card, Findings: findings, Checks: checks, Deadlocks: last, Blocking: blocking,
		Fixes: domain.AvailablePerformanceFixes(facts, findings), Trend: domain.BuildPerformanceTrend(facts)}, nil
}

// DeadlockReport runs DLK01 now (docs/phase3e-contract.md): reads the deadlocks of the last 7 days
// from the system_health session, groups this database's by the pair of procedures, keeps the
// server's SYSTEM and IO_SUBSYSTEM health warnings of the same window (docs/phase3f-contract.md,
// item 21), stores the report and returns it. KindNotFound for an unknown server or database,
// KindUnreachable when the server or the session cannot be read (the message says why).
func (s *Service) DeadlockReport(ctx context.Context, serverID int64, dbName string) (domain.DeadlockReport, error) {
	if strings.TrimSpace(dbName) == "" {
		return domain.DeadlockReport{}, newError(KindNotFound, "a database name is needed")
	}
	db, srv, err := s.connect(ctx, serverID)
	if err != nil {
		return domain.DeadlockReport{}, err
	}
	defer db.Close()

	d, err := collect.Database(ctx, db, dbName)
	if err != nil {
		return domain.DeadlockReport{}, newError(KindUnreachable, "%s: %v", srv.Name, err)
	}
	if d == nil {
		return domain.DeadlockReport{}, newError(KindNotFound, "there is no user database named %q on %s", dbName, srv.Name)
	}

	readCtx, cancel := context.WithTimeout(ctx, deadlockReadTimeout)
	defer cancel()
	start := time.Now()
	// Phase 5e: kakapo's session files first when the session exists (docs/phase5e-contract.md).
	files, _ := xeReadForHistory(readCtx, db)
	in, err := collect.ReadDeadlocks(readCtx, db, domain.DeadlockDays, files)
	if err != nil {
		msg := err.Error()
		if lower := strings.ToLower(msg); strings.Contains(lower, "permission") || strings.Contains(lower, "denied") {
			msg += " (reading the event sessions needs VIEW SERVER STATE)"
		}
		return domain.DeadlockReport{}, newError(KindUnreachable, "could not read the deadlocks from %s on %s: %s", xeSourceWords(files), srv.Name, msg)
	}
	in.Database, in.CapturedAt, in.Duration, in.Days = d.Name, time.Now().UTC().Truncate(time.Microsecond), time.Since(start), domain.DeadlockDays
	r := domain.BuildDeadlockReport(in)
	if err := s.store.InsertDeadlockReport(ctx, serverID, d.Name, r); err != nil {
		return domain.DeadlockReport{}, err
	}
	return r.WithHandover(s.handoverPlace(ctx, db, srv, d.Name)), nil
}
