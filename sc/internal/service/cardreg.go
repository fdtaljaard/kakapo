package service

import (
	"context"
	"database/sql"
	"fmt"

	"sqlmonitor/internal/domain"
)

// The card table (docs/architecture-review-2026-12-09.md, 5.3): every card registers, from its own
// file's init(), the one function that reads it and builds it as the user sees it. CardDetail asks
// the table for one card and Overview loops over it, so a new card never edits either, and both
// show the same card. It is also where anything else (an AI tool) gets "this card".
//
// A reader reads its facts, builds the card with its findings and checks, and adds what the card's
// page carries beside them (the fixes available now, a stored report, a fold). It does not store the
// read: readCard does, in one place.

// cardReader reads and builds one card of the database in r.
type cardReader func(ctx context.Context, s *Service, r *cardRun, def domain.CardDef) (domain.CardDetail, error)

var cardRegistry = map[domain.CardID]cardReader{}

// registerCard adds a card's reader to the table. Registering an id twice is a programming error.
func registerCard(id domain.CardID, read cardReader) {
	if read == nil {
		panic(fmt.Sprintf("card %s registered without a reader", id))
	}
	if _, dup := cardRegistry[id]; dup {
		panic(fmt.Sprintf("card %s registered twice", id))
	}
	cardRegistry[id] = read
}

// cardRun is one request's read of the cards of one database: the open connection, the database, and
// the facts one card read that another card, or the database page, also needs. A reader keeps its
// facts here when someone else uses them, and a reader that needs another card's facts takes them
// from here when that card was read in this request. A request for one card never reads another
// card in full for it: what it needs beyond its own facts it reads as it always did.
type cardRun struct {
	db       *sql.DB
	serverID int64
	// d is the database as read at the start of the request. The Setup read fills in its Query Store
	// state, which the database page returns.
	d *domain.DatabaseStatus

	backups *domain.BackupFacts  // the Backups read; Design takes the last restore from it
	storage *domain.StorageFacts // the Storage read; Performance takes the tables that only grow from it
	upkeep  *domain.UpkeepFacts  // the Upkeep read; the database page harvests the changes seen in its trace
}

// backupFacts are the Backups facts of this request: read once, by whichever card needs them first.
func (r *cardRun) backupFacts(ctx context.Context) *domain.BackupFacts {
	if r.backups == nil {
		f := readBackupFacts(ctx, r.db, *r.d)
		r.backups = &f
	}
	return r.backups
}

// readCard reads one card through the table and keeps the read. This is the only place a card read
// is stored, and the store keeps it only when it differs from the card's last stored read.
func (s *Service) readCard(ctx context.Context, r *cardRun, def domain.CardDef) (domain.CardDetail, error) {
	read, ok := cardRegistry[def.ID]
	if !ok {
		return domain.CardDetail{}, fmt.Errorf("the %s card has no reader (registerCard)", def.ID)
	}
	detail, err := read(ctx, s, r, def)
	if err != nil {
		return domain.CardDetail{}, err
	}
	if _, _, err := s.store.KeepCardRead(ctx, r.serverID, r.d.Name, detail.Card, detail.Findings, detail.Checks); err != nil {
		return domain.CardDetail{}, err
	}
	return detail, nil
}
