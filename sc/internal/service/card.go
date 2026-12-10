package service

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"sqlmonitor/internal/collect"
	"sqlmonitor/internal/domain"
)

// The Backups, Storage and Design cards register here; Setup, Upkeep and Performance beside their own
// code (setup.go, upkeep.go, performance.go).
func init() {
	registerCard(domain.CardBackups, readBackupsCard)
	registerCard(domain.CardStorage, readStorageCard)
	registerCard(domain.CardDesign, readDesignCard)
}

// CardDetail reads one card of a database live, with its ranked findings, every check behind it and
// what its page carries beside them (docs/phase3a-contract.md), through the card table (cardreg.go).
// The read is kept as a card read when it differs from the card's last one. An unknown server, database
// or card id is KindNotFound.
func (s *Service) CardDetail(ctx context.Context, serverID int64, dbName, cardID string) (domain.CardDetail, error) {
	def, ok := domain.FindCardDef(domain.CardID(cardID))
	if !ok {
		return domain.CardDetail{}, newError(KindNotFound, "there is no card named %q", cardID)
	}
	if strings.TrimSpace(dbName) == "" {
		return domain.CardDetail{}, newError(KindNotFound, "a database name is needed")
	}
	db, srv, err := s.connect(ctx, serverID)
	if err != nil {
		return domain.CardDetail{}, err
	}
	defer db.Close()

	d, err := collect.Database(ctx, db, dbName)
	if err != nil {
		return domain.CardDetail{}, newError(KindUnreachable, "%s: %v", srv.Name, err)
	}
	if d == nil {
		return domain.CardDetail{}, newError(KindNotFound, "there is no user database named %q on %s", dbName, srv.Name)
	}
	defer collect.HoldOpen(ctx, db, *d)()

	detail, err := s.readCard(ctx, &cardRun{db: db, serverID: serverID, d: d}, def)
	if err != nil {
		return domain.CardDetail{}, err
	}
	return detail.WithHandover(s.handoverPlace(ctx, db, srv, d.Name)), nil
}

// readBackupsCard reads the Backups card of one database and lists the fixes available right now (the
// backup schedule and its remove, docs/phase3g-contract.md; the recovery model, integrity check and
// suspect-page fixes, docs/phase4d-contract.md), with the last CHECKDB run from the app, which BAK04's
// fix follows.
func readBackupsCard(ctx context.Context, s *Service, r *cardRun, def domain.CardDef) (domain.CardDetail, error) {
	facts := r.backupFacts(ctx)
	run, err := s.store.LastCheckdbRun(ctx, r.serverID, r.d.Name)
	if err != nil {
		return domain.CardDetail{}, err
	}
	facts.LastCheckdbRun = run
	card, findings, checks := domain.BuildBackupsCard(*facts, def)
	return domain.CardDetail{Card: card, Findings: findings, Checks: checks, Fixes: domain.AvailableBackupFixes(*facts, findings), CheckdbRun: run}, nil
}

// readStorageCard reads the Storage card of one database and keeps its samples. The detail carries the
// last stored CHECKDB room result, or null (reading the card never runs the estimate), the last CHECKDB run from
// the app, and the fixes of its findings (autogrowth, TempDB files, docs/phase4d-contract.md).
func readStorageCard(ctx context.Context, s *Service, r *cardRun, def domain.CardDef) (domain.CardDetail, error) {
	facts := readStorageFacts(ctx, r.db, *r.d)
	r.storage = &facts
	last, err := s.store.LastCheckdbRoom(ctx, r.serverID, r.d.Name)
	if err != nil {
		return domain.CardDetail{}, err
	}
	run, err := s.store.LastCheckdbRun(ctx, r.serverID, r.d.Name)
	if err != nil {
		return domain.CardDetail{}, err
	}
	trend, err := s.storageTrend(ctx, r.serverID, r.d.Name, facts)
	if err != nil {
		return domain.CardDetail{}, err
	}
	card, findings, checks := domain.BuildStorageCard(facts, def, last, trend)
	// The archive entries (docs/phase5a-contract.md): archive-table for each IDX10 finding, and
	// remove-archive for each table kakapo archives (the card's Tables row).
	fixes := append(domain.AvailableStorageFixes(facts, findings), domain.ArchiveFixesFor(facts, findings)...)
	return domain.CardDetail{Card: card, Findings: findings, Checks: checks, CheckdbRoom: last, CheckdbRun: run,
		Fixes: fixes, Drives: domain.BuildStorageDrives(facts, trend)}, nil
}

// readDesignCard reads the Design card of one database (docs/phase5n-contract.md) and carries the fold
// of the keys that would cost work if rows were deleted and the create-index fix of each IDX14 finding.
// The window's last restore comes from the Backups facts of this request.
func readDesignCard(ctx context.Context, s *Service, r *cardRun, def domain.CardDef) (domain.CardDetail, error) {
	facts := readDesignFacts(ctx, r.db, *r.d, r.backupFacts(ctx).LastRestore)
	card, findings, checks := domain.BuildDesignCard(facts, def)
	return domain.CardDetail{Card: card, Findings: findings, Checks: checks, Fixes: domain.AvailableDesignFixes(facts, findings),
		ForeignKeys: domain.BuildDesignForeignKeys(facts), NoKeyTables: domain.BuildDesignNoKeyTables(facts)}, nil
}

// readDesignFacts reads what the Design card needs, with the last restore into the database from the
// Backups read (nil when none or not read). A database that is not online is not read; when nothing can
// be read, the facts say why, so the card turns grey instead of failing the page.
func readDesignFacts(ctx context.Context, db *sql.DB, d domain.DatabaseStatus, lastRestore *time.Time) domain.DesignFacts {
	if d.State != "ONLINE" {
		return domain.DesignFacts{Database: d.Name, State: d.State}
	}
	readCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	f, err := collect.ReadDesignFacts(readCtx, db, d.Name)
	f.State = d.State
	if err != nil {
		return domain.DesignFacts{Database: d.Name, State: d.State, Error: "could not read the database's design: " + err.Error()}
	}
	f.LastRestore = lastRestore
	return f
}

// readBackupFacts reads what the Backups card needs. When nothing can be read, the facts say why,
// so the card turns grey instead of failing the page.
func readBackupFacts(ctx context.Context, db *sql.DB, d domain.DatabaseStatus) domain.BackupFacts {
	readCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	f, err := collect.BackupFacts(readCtx, db, d.Name)
	if err != nil {
		return domain.BackupFacts{Database: d.Name, State: d.State, Error: "could not read the backup history: " + err.Error()}
	}
	f.IsSecondary = d.IsSecondaryReplica
	// On Express kakapo's maintenance procedure, not an Agent job, takes the backups: the findings
	// say whether it serves this database (docs/sql-express-backups.md, gap 1).
	if !f.HasAgent && f.JobsRead {
		f.Proc = readMaintFor(readCtx, db, d.Name)
	}
	return f
}

// readStorageFacts reads what the Storage card needs. When nothing can be read, the facts say why,
// so the card turns grey instead of failing the page. kakapo's archive jobs are read beside them
// (docs/phase5a-contract.md): IDX10 leaves the tables they archive alone, and the Tables row lists
// them with the rows on each side.
func readStorageFacts(ctx context.Context, db *sql.DB, d domain.DatabaseStatus) domain.StorageFacts {
	readCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	f, err := collect.StorageFacts(readCtx, db, d.Name)
	if err != nil {
		return domain.StorageFacts{Database: d.Name, State: d.State, Error: "could not read the storage facts: " + err.Error()}
	}
	if f.State == "ONLINE" {
		jobs, jobsErr, err := collect.ArchiveJobs(readCtx, db, d.Name, true)
		switch {
		case err != nil:
			f.ArchivesError = err.Error()
		case jobsErr != "":
			f.ArchivesError = jobsErr
		default:
			f.Archives = jobs
		}
	}
	return f
}

// growingCandidatesOf are the tables QRY01 may say to archive before an index (domain.GrowingCandidates),
// from the storage facts already read in the same request: none when the tables that only grow or
// kakapo's archive jobs could not be read, so the advice stays as it was.
func growingCandidatesOf(f domain.StorageFacts) []domain.GrowingTable {
	if f.Error != "" || f.State != "ONLINE" || f.GrowingTablesError != "" || f.ArchivesError != "" {
		return nil
	}
	return domain.GrowingCandidates(f.GrowingTables, f.Archives, f.Database, f.ServerNow)
}

// readGrowingCandidates reads the same tables for a page without storage facts (the Performance card,
// the query page): the tables that only grow and kakapo's archive jobs, read-only. Any failure gives
// none, so the advice stays as it was and the page never fails for it. now is the server's clock.
func readGrowingCandidates(ctx context.Context, db *sql.DB, database string, now time.Time) []domain.GrowingTable {
	readCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	tables, growErr, err := collect.GrowingTables(readCtx, db, database)
	if err != nil || growErr != "" {
		return nil
	}
	jobs, jobsErr, err := collect.ArchiveJobs(readCtx, db, database, false)
	if err != nil || jobsErr != "" {
		return nil
	}
	return domain.GrowingCandidates(tables, jobs, database, now)
}

// storageTrend keeps the samples of one storage read (docs/phase3b-contract.md, addendum C) and
// returns the pair of stored samples of the tightest volume STO12 forecasts from, or nil when the
// volumes could not be read.
func (s *Service) storageTrend(ctx context.Context, serverID int64, dbName string, facts domain.StorageFacts) (*domain.DiskTrend, error) {
	volumes, sample := facts.Samples()
	if err := s.store.InsertStorageSamples(ctx, serverID, dbName, time.Now().UTC().Truncate(time.Microsecond), volumes, sample); err != nil {
		return nil, err
	}
	volume, ok := facts.TightestVolume()
	if !ok {
		return nil, nil
	}
	return s.store.DiskTrend(ctx, serverID, volume)
}
