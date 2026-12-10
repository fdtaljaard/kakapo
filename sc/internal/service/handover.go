package service

import (
	"context"
	"database/sql"
	"time"

	"sqlmonitor/internal/collect"
	"sqlmonitor/internal/domain"
)

// handoverPlace is where the hand-over texts of one answer say their findings were read
// (domain/handover.go): @@SERVERNAME and the machine SQL Server runs on, read now; the registered host
// and no machine when they cannot be read, as the page fell back before the texts were written here.
// The clock is this machine's own, the one the page shows its times on: kakapo is only reached from
// the machine it runs on.
//
// An answer gets its texts as the last thing before it is returned, after the read was stored
// (CardDetail.WithHandover and the three reports'), so the case file never keeps one.
func (s *Service) handoverPlace(ctx context.Context, db *sql.DB, srv domain.Server, dbName string) domain.HandoverPlace {
	p := domain.HandoverPlace{Server: srv.Host, Database: dbName, Version: s.version, Zone: time.Local}
	if server, machine, err := collect.ServerNames(ctx, db); err == nil {
		if server != "" {
			p.Server = server
		}
		p.Machine = machine
	}
	return p
}
