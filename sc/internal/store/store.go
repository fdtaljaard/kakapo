// Package store owns the DuckDB file: schema, the single writer, and queries.
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"

	_ "github.com/duckdb/duckdb-go/v2"
)

// Store is the one handle on the DuckDB file. DuckDB wants a single writer,
// so every write goes through mu. Reads are concurrent.
type Store struct {
	db *sql.DB
	mu sync.Mutex
}

// Open opens or creates the DuckDB file at path and brings the schema up to date.
func Open(ctx context.Context, path string) (*Store, error) {
	db, err := sql.Open("duckdb", path)
	if err != nil {
		return nil, fmt.Errorf("open duckdb %s: %w", path, err)
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("open duckdb %s: %w", path, err)
	}
	s := &Store{db: db}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the file.
func (s *Store) Close() error { return s.db.Close() }

// migrations run in order; each one is applied once. Keep them additive.
var migrations = []string{
	// 1: the server registry
	`CREATE SEQUENCE IF NOT EXISTS seq_server START 1;
	 CREATE TABLE IF NOT EXISTS server (
	   id             INTEGER PRIMARY KEY DEFAULT nextval('seq_server'),
	   name           VARCHAR NOT NULL,
	   host           VARCHAR NOT NULL,
	   auth           VARCHAR NOT NULL,
	   username       VARCHAR,
	   db_name        VARCHAR,
	   encrypt        BOOLEAN NOT NULL DEFAULT false,
	   trust_cert     BOOLEAN NOT NULL DEFAULT false,
	   created_at     TIMESTAMP NOT NULL DEFAULT current_timestamp,
	   last_version   VARCHAR,
	   last_edition   VARCHAR,
	   last_tested_at TIMESTAMP
	 );`,
	// 2: Query Store snapshots and the change log (docs/phase1-contract.md)
	`CREATE TABLE IF NOT EXISTS db_query_store (
	   server_id                  INTEGER NOT NULL,
	   db_name                    VARCHAR NOT NULL,
	   captured_at                TIMESTAMP NOT NULL,
	   actual_state               VARCHAR,
	   desired_state              VARCHAR,
	   readonly_reason            INTEGER,
	   current_storage_mb         INTEGER,
	   max_storage_mb             INTEGER,
	   capture_mode               VARCHAR,
	   wait_stats_capture_mode    VARCHAR,
	   interval_length_minutes    INTEGER,
	   stale_query_threshold_days INTEGER,
	   flush_interval_seconds     INTEGER,
	   max_plans_per_query        INTEGER,
	   size_based_cleanup_mode    VARCHAR,
	   verdict                    VARCHAR
	 );
	 CREATE SEQUENCE IF NOT EXISTS seq_change START 1;
	 CREATE TABLE IF NOT EXISTS change (
	   id                 INTEGER PRIMARY KEY DEFAULT nextval('seq_change'),
	   server_id          INTEGER NOT NULL,
	   db_name            VARCHAR,
	   changed_at         TIMESTAMP NOT NULL,
	   object             VARCHAR NOT NULL,
	   change_type        VARCHAR NOT NULL,
	   description        VARCHAR NOT NULL,
	   statement          VARCHAR NOT NULL,
	   rollback_statement VARCHAR,
	   result             VARCHAR
	 );`,
	// 3: settings of this data file, starting with the install id that keys stored passwords
	`CREATE TABLE IF NOT EXISTS setting (
	   key   VARCHAR PRIMARY KEY,
	   value VARCHAR NOT NULL
	 );`,
	// 4: the reads of a live card, with their findings and check statuses (docs/phase3a-contract.md);
	// since migration 16, one row per change
	`CREATE SEQUENCE IF NOT EXISTS seq_card_read START 1;
	 CREATE TABLE IF NOT EXISTS card_read (
	   id INTEGER PRIMARY KEY DEFAULT nextval('seq_card_read'),
	   server_id INTEGER NOT NULL, db_name VARCHAR NOT NULL, card VARCHAR NOT NULL,
	   captured_at TIMESTAMP NOT NULL, status VARCHAR NOT NULL, status_text VARCHAR, verdict VARCHAR, to_do INTEGER
	 );
	 CREATE TABLE IF NOT EXISTS finding (
	   card_read_id INTEGER NOT NULL, check_id VARCHAR NOT NULL, severity VARCHAR NOT NULL, owner VARCHAR, when_ VARCHAR,
	   effort VARCHAR, object VARCHAR, finding VARCHAR, why VARCHAR, do_this VARCHAR, then_check VARCHAR, evidence VARCHAR
	 );
	 CREATE TABLE IF NOT EXISTS check_status (
	   card_read_id INTEGER NOT NULL, check_id VARCHAR NOT NULL, status VARCHAR NOT NULL, note VARCHAR
	 );`,
	// 5: every STO10 result, room to run CHECKDB, read on request (docs/phase3b-contract.md)
	`CREATE SEQUENCE IF NOT EXISTS seq_checkdb_room START 1;
	 CREATE TABLE IF NOT EXISTS checkdb_room (
	   id INTEGER PRIMARY KEY DEFAULT nextval('seq_checkdb_room'),
	   server_id INTEGER NOT NULL, db_name VARCHAR NOT NULL, captured_at TIMESTAMP NOT NULL,
	   duration_seconds DOUBLE, estimate_kb BIGINT, need_mb BIGINT, tempdb_free_mb BIGINT, tempdb_room_mb BIGINT,
	   data_volume VARCHAR, data_free_mb BIGINT, data_size_mb BIGINT,
	   severity VARCHAR NOT NULL, finding VARCHAR NOT NULL, evidence VARCHAR
	 );`,
	// 6: samples kept on every storage read, for the disk growth forecast (docs/phase3b-contract.md, addendum C)
	`CREATE TABLE IF NOT EXISTS volume_sample (
	   server_id INTEGER NOT NULL, captured_at TIMESTAMP NOT NULL, volume VARCHAR NOT NULL,
	   free_mb BIGINT NOT NULL, total_mb BIGINT NOT NULL
	 );
	 CREATE TABLE IF NOT EXISTS storage_sample (
	   server_id INTEGER NOT NULL, db_name VARCHAR NOT NULL, captured_at TIMESTAMP NOT NULL,
	   data_alloc_mb BIGINT, data_used_mb BIGINT, log_size_mb BIGINT, log_used_pct DOUBLE,
	   tempdb_alloc_mb BIGINT, tempdb_used_mb BIGINT
	 );`,
	// 7: every DLK01 deadlock report, read on request (docs/phase3e-contract.md); a finding's clock
	`CREATE SEQUENCE IF NOT EXISTS seq_deadlock_report START 1;
	 CREATE TABLE IF NOT EXISTS deadlock_report (
	   id INTEGER PRIMARY KEY DEFAULT nextval('seq_deadlock_report'),
	   server_id INTEGER NOT NULL, db_name VARCHAR NOT NULL, captured_at TIMESTAMP NOT NULL,
	   duration_seconds DOUBLE, days INTEGER NOT NULL, total INTEGER NOT NULL, source VARCHAR NOT NULL,
	   pairs_json VARCHAR NOT NULL, findings_json VARCHAR NOT NULL
	 );
	 ALTER TABLE finding ADD COLUMN IF NOT EXISTS clock VARCHAR;`,
	// 8: the system_health SYSTEM and IO_SUBSYSTEM events read with the deadlocks (docs/phase3f-contract.md item 21).
	`ALTER TABLE deadlock_report ADD COLUMN IF NOT EXISTS health_json VARCHAR;`,
	// 9: every live sample of the Performance card, run on request, as JSON (docs/phase4c-contract.md, part 3)
	`CREATE SEQUENCE IF NOT EXISTS seq_perf_sample START 1;
	 CREATE TABLE IF NOT EXISTS perf_sample (
	   id INTEGER PRIMARY KEY DEFAULT nextval('seq_perf_sample'),
	   server_id INTEGER NOT NULL, db_name VARCHAR NOT NULL, captured_at TIMESTAMP NOT NULL,
	   seconds INTEGER NOT NULL, verdict VARCHAR NOT NULL, sample_json VARCHAR NOT NULL
	 );`,
	// 10: every DBCC CHECKDB run from the app (checkdb-now), its outcome and messages (docs/phase4d-contract.md, part 2)
	`CREATE SEQUENCE IF NOT EXISTS seq_checkdb_run START 1;
	 CREATE TABLE IF NOT EXISTS checkdb_run (
	   id INTEGER PRIMARY KEY DEFAULT nextval('seq_checkdb_run'),
	   server_id INTEGER NOT NULL, db_name VARCHAR NOT NULL, ran_at TIMESTAMP NOT NULL,
	   duration_seconds DOUBLE NOT NULL, physical_only BOOLEAN NOT NULL, clean BOOLEAN NOT NULL,
	   outcome VARCHAR NOT NULL, messages_json VARCHAR NOT NULL
	 );`,
	// 11: every BLK01 blocking history from the system_health session, read on request, as JSON (docs/phase5d-contract.md)
	`CREATE SEQUENCE IF NOT EXISTS seq_blocking_report START 1;
	 CREATE TABLE IF NOT EXISTS blocking_report (
	   id INTEGER PRIMARY KEY DEFAULT nextval('seq_blocking_report'),
	   server_id INTEGER NOT NULL, db_name VARCHAR NOT NULL, captured_at TIMESTAMP NOT NULL,
	   days INTEGER NOT NULL, source VARCHAR NOT NULL, leaders INTEGER NOT NULL, report_json VARCHAR NOT NULL
	 );`,
	// 12: every decision taken on a database, newest wins; never edited (docs/phase5m-contract.md, section 6)
	`CREATE SEQUENCE IF NOT EXISTS seq_decision START 1;
	 CREATE TABLE IF NOT EXISTS decision (
	   id INTEGER PRIMARY KEY DEFAULT nextval('seq_decision'),
	   server_id INTEGER NOT NULL, db_name VARCHAR NOT NULL, decision VARCHAR NOT NULL,
	   decided_at TIMESTAMP NOT NULL, decided_by VARCHAR NOT NULL,
	   choice VARCHAR NOT NULL,
	   verdict VARCHAR NOT NULL, reason VARCHAR, review_on DATE, change_id INTEGER
	 );`,
	// 13: every Memory screen snapshot, instance or one database, as JSON; never deleted (docs/phase5v-contract.md, decision 4)
	`CREATE SEQUENCE IF NOT EXISTS seq_memory_snapshot START 1;
	 CREATE TABLE IF NOT EXISTS memory_snapshot (
	   id INTEGER PRIMARY KEY DEFAULT nextval('seq_memory_snapshot'),
	   server_id INTEGER NOT NULL, taken_at TIMESTAMP NOT NULL,
	   kind VARCHAR NOT NULL, -- 'instance' | 'database'
	   db_name VARCHAR,
	   snapshot_json VARCHAR NOT NULL
	 );`,
	// 14: the change audit (docs/phase5w-contract.md, A3 and B4): the settings baseline, kept only when
	// something changed, a row per read, and kakapo's own log of every action, before and after. Append-only:
	// the store has no UPDATE or DELETE for these tables (store_test asserts it). action_log is seeded with
	// every earlier action of kakapo's own from the change table, without who, host or version.
	`CREATE SEQUENCE IF NOT EXISTS seq_baseline START 1;
	 CREATE TABLE IF NOT EXISTS baseline (
	   id INTEGER PRIMARY KEY DEFAULT nextval('seq_baseline'),
	   server_id INTEGER NOT NULL, taken_at TIMESTAMP NOT NULL, hash VARCHAR NOT NULL,
	   values_json VARCHAR NOT NULL,
	   errors_json VARCHAR NOT NULL
	 );
	 CREATE TABLE IF NOT EXISTS baseline_read (
	   server_id INTEGER NOT NULL, read_at TIMESTAMP NOT NULL, baseline_id INTEGER NOT NULL,
	   reason VARCHAR NOT NULL,
	   action_id VARCHAR, sql_memory_mb BIGINT, target_memory_mb BIGINT
	 );
	 CREATE SEQUENCE IF NOT EXISTS seq_action_log START 1;
	 CREATE TABLE IF NOT EXISTS action_log (
	   id INTEGER PRIMARY KEY DEFAULT nextval('seq_action_log'),
	   action_id VARCHAR NOT NULL, phase VARCHAR NOT NULL,
	   server_id INTEGER NOT NULL, logged_at TIMESTAMP NOT NULL, started_at TIMESTAMP NOT NULL,
	   ended_at TIMESTAMP, duration_ms BIGINT,
	   windows_user VARCHAR NOT NULL, sql_login VARCHAR NOT NULL, kakapo_host VARCHAR NOT NULL, kakapo_version VARCHAR NOT NULL,
	   db_name VARCHAR, object VARCHAR NOT NULL, change_type VARCHAR NOT NULL, fix_id VARCHAR NOT NULL,
	   description VARCHAR NOT NULL, statement VARCHAR NOT NULL, rollback_statement VARCHAR,
	   value_before VARCHAR, value_after VARCHAR, outcome VARCHAR, result VARCHAR, change_ids VARCHAR
	 );
	 INSERT INTO action_log (action_id, phase, server_id, logged_at, started_at, ended_at, windows_user, sql_login, kakapo_host,
	   kakapo_version, db_name, object, change_type, fix_id, description, statement, rollback_statement, outcome, result, change_ids)
	 SELECT CAST(uuid() AS VARCHAR), 'copied', server_id, changed_at, changed_at, changed_at, '', '', '', '',
	   db_name, object, change_type, '', description, statement, rollback_statement,
	   CASE WHEN result LIKE '%verified%' THEN 'verified' WHEN result LIKE '%differs%' THEN 'differs' END,
	   result, CAST(id AS VARCHAR)
	 FROM change
	 WHERE coalesce(result, '') NOT IN ('recorded by hand', 'seen on the server')
	 ORDER BY id;`,
	// 15: the SQL agent's skills, insert-only, one row per version, and every AI call
	// (docs/phase5y-contract.md). The API key is never in this file: it is in Credential Manager.
	`CREATE SEQUENCE IF NOT EXISTS seq_skill START 1;
	 CREATE SEQUENCE IF NOT EXISTS seq_skill_version START 1;
	 CREATE TABLE IF NOT EXISTS skill_version (
	   id INTEGER PRIMARY KEY DEFAULT nextval('seq_skill_version'),
	   skill_id INTEGER NOT NULL, scope VARCHAR NOT NULL, server_id INTEGER, db_name VARCHAR,
	   name VARCHAR NOT NULL, description VARCHAR NOT NULL, body VARCHAR NOT NULL, extra VARCHAR,
	   made_by VARCHAR NOT NULL, note VARCHAR, removed BOOLEAN NOT NULL, created_at TIMESTAMP NOT NULL
	 );
	 CREATE SEQUENCE IF NOT EXISTS seq_ai_call START 1;
	 CREATE TABLE IF NOT EXISTS ai_call (
	   id INTEGER PRIMARY KEY DEFAULT nextval('seq_ai_call'),
	   called_at TIMESTAMP NOT NULL, purpose VARCHAR NOT NULL, model VARCHAR NOT NULL,
	   server_id INTEGER, db_name VARCHAR, rounds INTEGER NOT NULL,
	   input_tokens BIGINT NOT NULL, output_tokens BIGINT NOT NULL,
	   skills_read VARCHAR, skills_saved VARCHAR, question VARCHAR, answer VARCHAR, error VARCHAR
	 );`,
	// 16: a card read is stored only when it differs from the last one of that card
	// (docs/architecture-review-2026-12-09.md, 5.4): fingerprint names what a read stored, and seen_at is
	// when the card was last read and found as this row has it. Rows from before have neither: the next
	// read of that card is stored once more.
	`ALTER TABLE card_read ADD COLUMN IF NOT EXISTS fingerprint VARCHAR;
	 ALTER TABLE card_read ADD COLUMN IF NOT EXISTS seen_at TIMESTAMP;`,
	// 17: what an ask to the AI was allowed and given (ROADMAP, the AI, items 1 to 3): the access level
	// it ran at, the checks whose records it read (one to a line), and the page it was asked about, by
	// its title and the size of its text. The text itself is not kept: it is a page kakapo can show again.
	`ALTER TABLE ai_call ADD COLUMN IF NOT EXISTS access VARCHAR;
	 ALTER TABLE ai_call ADD COLUMN IF NOT EXISTS checks_read VARCHAR;
	 ALTER TABLE ai_call ADD COLUMN IF NOT EXISTS page_title VARCHAR;
	 ALTER TABLE ai_call ADD COLUMN IF NOT EXISTS page_chars INTEGER;`,
	// 18: what an ask to the AI read of kakapo's stored history of the server (ROADMAP, the AI, item 5),
	// one to a line, as the answer says it.
	`ALTER TABLE ai_call ADD COLUMN IF NOT EXISTS history_read VARCHAR;`,
	// 19: the AI's access level is each server's own (ROADMAP, the AI, item 6): NULL is the strict
	// level. It is a column of the server so that it goes when the server does. And every statement the
	// SQL agent wrote for a server: the ones that ran, the ones kakapo refused and the ones that failed.
	`ALTER TABLE server ADD COLUMN IF NOT EXISTS ai_access VARCHAR;
	 CREATE SEQUENCE IF NOT EXISTS seq_ai_statement START 1;
	 CREATE TABLE IF NOT EXISTS ai_statement (
	   id INTEGER PRIMARY KEY DEFAULT nextval('seq_ai_statement'),
	   asked_at TIMESTAMP NOT NULL,
	   server_id INTEGER NOT NULL,
	   db_name VARCHAR,
	   statement VARCHAR NOT NULL,
	   outcome VARCHAR NOT NULL,
	   reason VARCHAR,
	   row_count INTEGER,
	   ms INTEGER
	 );`,
}

// InstallID returns the id of this data file, made once on first use. Stored passwords are
// keyed by it as well as by server id, so two data files on one machine never share or
// delete each other's passwords.
func (s *Store) InstallID(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var id string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM setting WHERE key = 'install_id'`).Scan(&id)
	if err == nil && id != "" {
		return id, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("install id: %w", err)
	}
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("install id: %w", err)
	}
	id = hex.EncodeToString(b)
	if _, err := s.db.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES ('install_id', ?)`, id); err != nil {
		return "", fmt.Errorf("install id: %w", err)
	}
	return id, nil
}

func (s *Store) migrate(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_version (
		version INTEGER NOT NULL, applied_at TIMESTAMP NOT NULL DEFAULT current_timestamp)`); err != nil {
		return fmt.Errorf("schema_version: %w", err)
	}
	var current int
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(version), 0) FROM schema_version`).Scan(&current); err != nil {
		return fmt.Errorf("schema_version: %w", err)
	}
	for i := current; i < len(migrations); i++ {
		if _, err := s.db.ExecContext(ctx, migrations[i]); err != nil {
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO schema_version (version) VALUES (?)`, i+1); err != nil {
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
	}
	return nil
}
