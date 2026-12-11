package collect

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"sqlmonitor/internal/domain"
)

// TestRunAgentStatementLive runs the SQL agent's statements against a real server when
// SQLMONITOR_TEST_HOST names one and SQLMONITOR_TEST_DB a database on it. It writes nothing. The text
// check (domain.CheckAgentStatement) is left out on purpose: this is what SQL Server's own plan refuses
// when the text check has missed something, and what the run's limits do.
func TestRunAgentStatementLive(t *testing.T) {
	host, database := os.Getenv("SQLMONITOR_TEST_HOST"), os.Getenv("SQLMONITOR_TEST_DB")
	if host == "" || database == "" {
		t.Skip("set SQLMONITOR_TEST_HOST and SQLMONITOR_TEST_DB to run the agent's statements against a server")
	}
	ctx := context.Background()
	db, err := Open(ctx, domain.ServerInput{Host: host, Auth: domain.AuthWindows, TrustCert: true})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	one := func(q string) string {
		var v sql.NullString
		if err := db.QueryRowContext(ctx, Tag(q)).Scan(&v); err != nil && !errors.Is(err, sql.ErrNoRows) {
			t.Fatal(err)
		}
		return v.String
	}
	in := "FROM " + domain.QuoteName(database) + ".sys."
	table := one("SELECT TOP 1 QUOTENAME(s.name) + '.' + QUOTENAME(t.name) " + in + "tables t JOIN " + domain.QuoteName(database) + ".sys.schemas s ON s.schema_id = t.schema_id ORDER BY t.name")
	view := one("SELECT TOP 1 QUOTENAME(s.name) + '.' + QUOTENAME(v.name) " + in + "views v JOIN " + domain.QuoteName(database) + ".sys.schemas s ON s.schema_id = v.schema_id ORDER BY v.name")
	other := one("SELECT TOP 1 QUOTENAME(name) FROM sys.databases WHERE database_id > 4 AND state = 0 AND name <> '" + strings.ReplaceAll(database, "'", "''") + "' ORDER BY name")
	if table == "" {
		t.Fatal("the test database has no table to refuse")
	}
	run := func(stmt string) (domain.AgentRows, error) {
		return RunAgentStatement(ctx, db, database, stmt, 30*time.Second, false)
	}

	// What runs: a catalog view, a management view with a function, msdb's history, every kind of value.
	for _, stmt := range []string{
		"SELECT name, recovery_model_desc FROM sys.databases",
		"SELECT TOP 3 t.text, s.execution_count FROM sys.dm_exec_query_stats s CROSS APPLY sys.dm_exec_sql_text(s.sql_handle) t",
		"SELECT TOP 3 database_name, backup_finish_date FROM msdb.dbo.backupset ORDER BY backup_finish_date DESC",
		"SELECT o.name, i.name, p.rows FROM sys.indexes i JOIN sys.objects o ON o.object_id = i.object_id JOIN sys.partitions p ON p.object_id = i.object_id AND p.index_id = i.index_id",
	} {
		r, err := run(stmt)
		if err != nil {
			t.Errorf("%s\n  %v", stmt, err)
			continue
		}
		t.Logf("%d rows, %d columns: %s", len(r.Rows), len(r.Columns), stmt)
	}
	r, err := run("SELECT CAST(1.50 AS decimal(9, 2)) AS d, CAST(0x0A0B AS varbinary(4)) AS b, CAST('2026-12-11T10:00:00' AS datetime2(3)) AS t, CAST(NULL AS int) AS n, N'two' + CHAR(13) + CHAR(10) + N'lines' AS s, CAST(1 AS bit) AS f, DB_NAME() AS here")
	if err != nil || len(r.Rows) != 1 {
		t.Fatalf("values: %v %v", r, err)
	}
	if got := strings.Join(r.Rows[0][:6], "|"); got != "1.50|0x0a0b|2026-12-11 10:00:00.000|NULL|two lines|true" {
		t.Errorf("values as text: %s", got)
	}
	if !strings.EqualFold(r.Rows[0][6], database) {
		t.Errorf("the statement ran in another database than the question's")
	}

	// What SQL Server's plan refuses, with nothing run.
	refused := map[string]string{
		"SELECT TOP 1 * FROM " + table:                                                                          "table of a database",
		"SELECT name, (SELECT COUNT(*) FROM " + table + ") FROM sys.databases":                                  "table of a database",
		"SELECT 1 AS a; SELECT 2 AS b":                                                                          "2 statements",
		"SELECT name INTO #kakapo_agent_probe FROM sys.databases":                                               "not a plain SELECT",
		"SELECT * FROM sys.dm_db_stats_histogram(OBJECT_ID('" + strings.ReplaceAll(table, "'", "''") + "'), 1)": "histogram",
		"SELECT name, password_hash FROM sys.sql_logins":                                                        "password",
		"SELECT name FROM sys.sql_logins WHERE password_hash IS NOT NULL":                                       "password",
	}
	if view != "" {
		refused["SELECT TOP 1 * FROM "+view] = "table of a database"
	}
	if other != "" {
		refused["SELECT name FROM "+other+".sys.tables"] = "another database"
	}
	for stmt, says := range refused {
		_, err := run(stmt)
		var no *AgentRefused
		if !errors.As(err, &no) || !strings.Contains(err.Error(), says) {
			t.Errorf("not refused as %q: %v\n  (statement %d characters)", says, err, len(stmt))
		}
	}
	if n := one("SELECT CAST(COUNT(*) AS varchar(10)) FROM tempdb.sys.tables WHERE name LIKE '#kakapo_agent_probe%'"); n != "0" {
		t.Errorf("the refused SELECT INTO made a table")
	}

	// Statements about how the database is built, as they run once a person allowed them: the plan
	// check passes SQL Server's own lists and code, a value keeps its line ends, and it may be longer.
	wide := func(stmt string) (domain.AgentRows, error) {
		return RunAgentStatement(ctx, db, database, stmt, 30*time.Second, true)
	}
	for _, stmt := range []string{
		"SELECT TOP 5 OBJECT_NAME(c.object_id) AS tbl, c.name, t.name AS type, c.max_length, c.is_nullable FROM sys.columns c JOIN sys.types t ON t.user_type_id = c.user_type_id",
		"SELECT TOP 3 OBJECT_NAME(object_id) AS module, definition FROM sys.sql_modules",
		"SELECT TOP 3 name, OBJECT_DEFINITION(object_id) AS code FROM sys.objects WHERE type IN ('V', 'P', 'FN', 'TR')",
		"SELECT TOP 5 fk.name, OBJECT_NAME(fk.parent_object_id) AS child, OBJECT_NAME(fk.referenced_object_id) AS parent, COL_NAME(fc.parent_object_id, fc.parent_column_id) AS col FROM sys.foreign_keys fk JOIN sys.foreign_key_columns fc ON fc.constraint_object_id = fk.object_id",
		"SELECT TOP 5 OBJECT_NAME(ic.object_id) AS tbl, i.name, COL_NAME(ic.object_id, ic.column_id) AS col, ic.key_ordinal FROM sys.index_columns ic JOIN sys.indexes i ON i.object_id = ic.object_id AND i.index_id = ic.index_id",
		"SELECT TOP 3 name, definition FROM sys.check_constraints UNION ALL SELECT TOP 3 name, definition FROM sys.default_constraints",
	} {
		got, err := wide(stmt)
		if err != nil {
			t.Errorf("a schema statement did not run: %v\n  %.80s", err, stmt)
			continue
		}
		t.Logf("%d rows, %d columns: %.60s", len(got.Rows), len(got.Columns), stmt)
	}
	r, err = wide("SELECT 'CREATE VIEW v AS' + CHAR(13) + CHAR(10) + '-- a comment' + CHAR(10) + 'SELECT 1' AS code, REPLICATE(CAST('x' AS varchar(max)), 20000) AS long")
	if err != nil || r.Rows[0][0] != "CREATE VIEW v AS\r\n-- a comment\nSELECT 1" || r.CellsCut != 1 || r.CutAt != domain.AgentMaxSchemaCellChars ||
		len([]rune(r.Rows[0][1])) != domain.AgentMaxSchemaCellChars+1 {
		t.Errorf("a schema value: cut %d at %d, %v", r.CellsCut, r.CutAt, err)
	}
	// Allowing a statement does not widen what it may read: the plan still refuses a table.
	if _, err := wide("SELECT TOP 1 * FROM " + table); !errors.As(err, new(*AgentRefused)) {
		t.Errorf("an allowed statement read a table: %v", err)
	}

	// More rows than are read: the first ones, and the statement is stopped.
	started := time.Now()
	r, err = run("SELECT a.object_id FROM sys.all_objects a CROSS JOIN sys.all_objects b")
	if err != nil || len(r.Rows) != domain.AgentMaxRows || !r.More {
		t.Errorf("the row cap: %d rows, more %v, %v", len(r.Rows), r.More, err)
	}
	t.Logf("row cap after %s", time.Since(started).Round(time.Millisecond))

	// A long value is cut.
	r, err = run("SELECT REPLICATE(CAST('x' AS varchar(max)), 9000) AS long")
	if err != nil || r.CellsCut != 1 || len([]rune(r.Rows[0][0])) != domain.AgentMaxCellChars+1 {
		t.Errorf("the value cap: cut %d, %v", r.CellsCut, err)
	}

	// The time limit stops the statement on the server too.
	const slow = "SELECT COUNT_BIG(*) AS kakapo_agent_slow FROM sys.all_objects a CROSS JOIN sys.all_objects b CROSS JOIN sys.all_objects c WHERE a.name + b.name < c.name + CAST(a.object_id AS varchar(12)) OPTION (MAXDOP 1)"
	started = time.Now()
	_, err = RunAgentStatement(ctx, db, database, slow, 2*time.Second, false)
	took := time.Since(started)
	if err == nil || !strings.Contains(err.Error(), "longer than 2 seconds") || took > 8*time.Second {
		t.Errorf("the time limit: %v after %s", err, took.Round(time.Millisecond))
	}
	time.Sleep(time.Second)
	if n := one("SELECT CAST(COUNT(*) AS varchar(10)) FROM sys.dm_exec_requests r CROSS APPLY sys.dm_exec_sql_text(r.sql_handle) t WHERE r.session_id <> @@SPID AND t.text LIKE '%kakapo_agent_slow%'"); n != "0" {
		t.Errorf("the statement is still running on the server after its time limit")
	}
	t.Logf("time limit after %s", took.Round(time.Millisecond))

	// A statement SQL Server cannot compile says why, for the agent to read.
	if _, err := run("SELECT no_such_column FROM sys.databases"); err == nil || !strings.Contains(err.Error(), "no_such_column") {
		t.Errorf("a wrong column: %v", err)
	}
}
