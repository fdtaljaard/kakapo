package service

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"time"

	"sqlmonitor/internal/collect"
	"sqlmonitor/internal/domain"
	"sqlmonitor/internal/store"
)

// recentChanges is how many changes the database page shows.
const recentChanges = 10

// Overview reads the database page now: the instance header, the one database and its Query Store
// state (stored as a snapshot, as the database list does), the six cards about it through the card
// table (each kept as a card read when it changed, the storage samples kept; neither the CHECKDB room estimate nor the
// deadlock report is run here) and its latest changes, with the changes made outside kakapo harvested
// from the default trace first, and the red flags among the cards' findings.
// A successful read also updates the server's last build, edition and check time.
func (s *Service) Overview(ctx context.Context, serverID int64, dbName string) (domain.Overview, error) {
	if strings.TrimSpace(dbName) == "" {
		return domain.Overview{}, newError(KindNotFound, "a database name is needed")
	}
	db, srv, err := s.connect(ctx, serverID)
	if err != nil {
		return domain.Overview{}, err
	}
	defer db.Close()

	info, err := collect.InstanceInfo(ctx, db)
	if err != nil {
		return domain.Overview{}, newError(KindUnreachable, "%s: %v", srv.Name, err)
	}
	d, err := collect.Database(ctx, db, dbName)
	if err != nil {
		return domain.Overview{}, newError(KindUnreachable, "%s: %v", srv.Name, err)
	}
	if d == nil {
		return domain.Overview{}, newError(KindNotFound, "there is no user database named %q on %s", dbName, srv.Name)
	}
	defer collect.HoldOpen(ctx, db, *d)()
	// The six cards, through the card table: each is read and built as its own page shows it, and
	// kept as a card read. What one card read that another needs is shared in run.
	run := &cardRun{db: db, serverID: serverID, d: d}
	cards := make([]domain.Card, 0, len(domain.CardDefs))
	details := map[domain.CardID]domain.CardDetail{}
	// Every card's findings, for the red flags (docs/phase5i-contract.md, section 3): no new read. The
	// Performance card's with DLK01's and BLK01's from the stored reports, as its page shows them.
	all := map[domain.CardID][]domain.Finding{}
	for _, def := range domain.CardDefs {
		detail, err := s.readCard(ctx, run, def)
		if err != nil {
			return domain.Overview{}, err
		}
		cards = append(cards, detail.Card)
		details[def.ID] = detail
		all[def.ID] = withStoredReports(detail.Findings, detail.Deadlocks, detail.Blocking)
	}
	// What the page reads beside the cards, from what they read. It stays here: opening one card does
	// none of it.
	storage, upkeep := domain.StorageFacts{}, domain.UpkeepFacts{}
	if run.storage != nil {
		storage = *run.storage
	}
	if run.upkeep != nil {
		upkeep = *run.upkeep
	}
	// Phase 5x: the maintenance plan's colour for the navigation tree, from the read the Upkeep card's
	// row makes (docs/phase5x-contract.md).
	var planStatus *domain.PlanStatus
	if plan := details[domain.CardUpkeep].MaintenancePlan; plan != nil {
		planStatus = &plan.Summary
	}
	// The settings baseline beside the Upkeep read (docs/phase5w-contract.md, A2); it never fails the page.
	s.takeBaseline(ctx, db, serverID, domain.BaselineRead, "")
	// The changes made outside kakapo, from the Upkeep card's read of the default trace (docs/phase5f-contract.md).
	window, err := s.harvestSchemaChanges(ctx, serverID, upkeep)
	if err != nil {
		return domain.Overview{}, err
	}
	// The decisions (docs/phase5m-contract.md): the row versioning read, the stored reports, kakapo's
	// session from the instance read, and TempDB's room and TMP03 from the Storage card's facts.
	performance := details[domain.CardPerformance]
	decision, err := s.overviewRowVersioning(ctx, db, serverID, d.Name, info.XESession, storage, all[domain.CardStorage],
		performance.Blocking, performance.Deadlocks)
	if err != nil {
		return domain.Overview{}, err
	}
	checkedAt := time.Now().UTC().Truncate(time.Microsecond)

	info.ServerID, info.Name, info.Host = srv.ID, srv.Name, srv.Host
	info.ProductName = domain.ProductName(domain.EngineMajor(info.ProductVersion))
	info.UptimeDays = domain.UptimeDays(info.StartedAt, checkedAt)
	info.KakapoMachine, _ = os.Hostname()
	info.OnServer = domain.SameMachine(info.MachineName, info.KakapoMachine)

	// d.Name is the name as SQL Server spells it, which is how the change log stores it.
	changes, err := s.ListChanges(ctx, serverID, d.Name, recentChanges)
	if err != nil {
		return domain.Overview{}, err
	}
	if err := s.store.UpdateServerTested(ctx, serverID, info.ProductVersion, info.Edition, checkedAt); err != nil {
		return domain.Overview{}, err
	}
	// The decisions' Copy texts, written as the answer leaves (domain/handover.go), with the names the
	// header was read with.
	place := domain.HandoverPlace{Server: srv.Host, Database: d.Name, Machine: info.MachineName, Version: s.version, Zone: time.Local}
	if info.ServerName != "" {
		place.Server = info.ServerName
	}
	return domain.Overview{
		Instance:        info,
		Database:        *d,
		Cards:           cards,
		RecentChanges:   changes,
		ChangeWindow:    window,
		RedFlags:        domain.BuildRedFlags(all),
		Decisions:       []domain.Decision{decision},
		MaintenancePlan: planStatus,
		CheckedAt:       checkedAt,
	}.WithHandover(place), nil
}

// overviewRowVersioning builds the row versioning decision of the database page from the row versioning
// read (a failed read is the row's sentence, never the page's error) and what the overview read.
func (s *Service) overviewRowVersioning(ctx context.Context, db *sql.DB, serverID int64, dbName string, helper *domain.XESession,
	storage domain.StorageFacts, storageFindings []domain.Finding, blocking *domain.BlockingHistory, deadlocks *domain.DeadlockReport) (domain.Decision, error) {
	in := domain.RowVersioningInputs{Database: dbName, Now: time.Now(), Blocking: blocking, Deadlocks: deadlocks, Helper: helper,
		Tempdb: domain.TempdbRoomOf(storage)}
	if f, err := collect.ReadRowVersioning(ctx, db, dbName); err != nil {
		in.FactsError = err.Error()
	} else {
		in.Facts = &f
	}
	for i, x := range storageFindings {
		if x.CheckID == "TMP03" {
			in.TMP03 = &storageFindings[i]
			break
		}
	}
	return s.rowVersioningDecision(ctx, serverID, in)
}

// withStoredReports are the Performance card's findings with DLK01's and BLK01's from the stored
// deadlock report and blocking history, as the card page shows them.
func withStoredReports(findings []domain.Finding, deadlocks *domain.DeadlockReport, blocking *domain.BlockingHistory) []domain.Finding {
	out := append([]domain.Finding{}, findings...)
	if deadlocks != nil {
		out = append(out, deadlocks.Findings...)
	}
	if blocking != nil {
		out = append(out, blocking.Findings...)
	}
	return out
}

// ListChanges returns the latest changes made on one database of a server through the app,
// newest first. It reads only the change log, so a database that does not exist has none.
func (s *Service) ListChanges(ctx context.Context, serverID int64, dbName string, limit int) ([]domain.ChangeEntry, error) {
	if _, err := s.store.GetServer(ctx, serverID); errors.Is(err, store.ErrNotFound) {
		return nil, newError(KindNotFound, "server %d is not registered", serverID)
	} else if err != nil {
		return nil, err
	}
	rows, err := s.store.ListChanges(ctx, serverID, dbName, limit)
	if err != nil {
		return nil, err
	}
	out := make([]domain.ChangeEntry, 0, len(rows))
	for _, c := range rows {
		out = append(out, c.Entry())
	}
	return out, nil
}

// RememberDatabase keeps the database last picked on a server's registration, so the next visit
// opens straight into it. It does not connect to the server.
func (s *Service) RememberDatabase(ctx context.Context, serverID int64, dbName string) (domain.Server, error) {
	srv, err := s.store.UpdateServerDatabase(ctx, serverID, strings.TrimSpace(dbName))
	if errors.Is(err, store.ErrNotFound) {
		return domain.Server{}, newError(KindNotFound, "server %d is not registered", serverID)
	}
	return srv, err
}
