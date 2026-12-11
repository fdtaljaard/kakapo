package collect

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"sqlmonitor/internal/domain"
)

// AgentRefused is a statement the SQL agent wrote that SQL Server's own plan says may not run
// (domain.CheckAgentPlan). Nothing of it ran.
type AgentRefused struct{ Reason error }

func (e *AgentRefused) Error() string { return e.Reason.Error() }

// SQL Server was asked for a statement's plan and answered with something else. With SHOWPLAN on it
// answers with a plan and runs nothing, so this is not expected; if it happens the statement may have
// run, and nothing of what it returned is passed on.
var errNoAgentPlan = errors.New("SQL Server did not answer with a plan for the statement; kakapo stopped there and passed nothing on")

// What every statement the agent wrote runs under: it waits five seconds for a lock and no longer, it
// is the one to lose a deadlock, and it reads without taking locks of its own.
const agentSession = "SET LOCK_TIMEOUT 5000; SET DEADLOCK_PRIORITY LOW; SET TRANSACTION ISOLATION LEVEL READ UNCOMMITTED;"

// RunAgentStatement runs one statement the SQL agent wrote, which has passed domain.CheckAgentStatement,
// in database ("" for the connection's own) and returns at most domain.AgentMaxRows of its rows as text.
//
// Before it runs, SQL Server is asked for the statement's estimated plan, which runs nothing, and the
// plan must pass domain.CheckAgentPlan: a statement whose plan touches a table of a database comes back
// as *AgentRefused. The plan is asked for and the statement is run with the same bytes on the same
// connection, and that connection is used for nothing else and is thrown away afterwards. If SQL Server
// does not answer the plan's question with a plan, the statement is treated as having run unchecked:
// an error, never rows.
//
// limit is how long all of it may take; the statement is cancelled on the server when it runs out.
//
// schema is whether the statement reads how the database is built, which a person allowed: its values
// may be longer (stored code) and keep their line ends, because a comment in code ends at one.
func RunAgentStatement(ctx context.Context, db *sql.DB, database, statement string, limit time.Duration, schema bool) (domain.AgentRows, error) {
	out := domain.AgentRows{CutAt: domain.AgentMaxCellChars}
	if schema {
		out.CutAt = domain.AgentMaxSchemaCellChars
	}
	cell := func(s string) string {
		if !schema {
			s = strings.Join(strings.Fields(s), " ")
		}
		if r := []rune(s); len(r) > out.CutAt {
			out.CellsCut++
			return string(r[:out.CutAt]) + "…"
		}
		return s
	}
	text := Tag(statement)
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	late := func(err error) error {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("the statement took longer than %d seconds and was stopped", int(limit.Seconds()))
		}
		return friendlyError(err)
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		return out, late(err)
	}
	// The connection carries session settings, and SHOWPLAN may be on: it never goes back to the pool.
	defer func() {
		conn.Raw(func(any) error { return driver.ErrBadConn })
		conn.Close()
	}()
	if database != "" {
		if _, err := conn.ExecContext(ctx, Tag("USE "+domain.QuoteName(database))); err != nil {
			return out, late(err)
		}
	}
	if _, err := conn.ExecContext(ctx, Tag(agentSession)); err != nil {
		return out, late(err)
	}

	if _, err := conn.ExecContext(ctx, "SET SHOWPLAN_XML ON"); err != nil {
		return out, late(err)
	}
	plan, err := agentPlan(ctx, conn, text)
	if err != nil {
		return out, late(err)
	}
	if _, err := conn.ExecContext(ctx, "SET SHOWPLAN_XML OFF"); err != nil {
		return out, late(err)
	}
	if err := domain.CheckAgentPlan(plan, database); err != nil {
		return out, &AgentRefused{Reason: err}
	}

	rows, err := conn.QueryContext(ctx, text)
	if err != nil {
		return out, late(err)
	}
	defer rows.Close()
	types, err := rows.ColumnTypes()
	if err != nil {
		return out, late(err)
	}
	for _, c := range types {
		out.Columns = append(out.Columns, cell(c.Name()))
	}
	vals := make([]any, len(types))
	ptrs := make([]any, len(types))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rows.Next() {
		if len(out.Rows) == domain.AgentMaxRows {
			// There is more: stop the statement on the server instead of reading the rest.
			out.More = true
			cancel()
			return out, nil
		}
		if err := rows.Scan(ptrs...); err != nil {
			return out, late(err)
		}
		row := make([]string, len(vals))
		for i, v := range vals {
			row[i] = cell(agentValue(v, types[i].DatabaseTypeName()))
		}
		out.Rows = append(out.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return out, late(err)
	}
	return out, nil
}

// agentPlan asks for the estimated plan of text on a connection that has SHOWPLAN_XML on: one row of
// one column that holds the plan. Anything else means the statement was not only planned.
func agentPlan(ctx context.Context, conn *sql.Conn, text string) (string, error) {
	rows, err := conn.QueryContext(ctx, text)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return "", err
	}
	if len(cols) != 1 || !rows.Next() {
		return "", errNoAgentPlan
	}
	var plan sql.NullString
	if err := rows.Scan(&plan); err != nil {
		return "", err
	}
	if !strings.HasPrefix(strings.TrimSpace(plan.String), "<ShowPlanXML") {
		return "", errNoAgentPlan
	}
	return plan.String, rows.Err()
}

// agentValue is one value SQL Server returned, as text. kind is the column's type as SQL Server names it.
func agentValue(v any, kind string) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case []byte:
		switch strings.ToUpper(kind) {
		case "DECIMAL", "NUMERIC", "MONEY", "SMALLMONEY":
			return string(x)
		}
		return "0x" + hex.EncodeToString(x)
	case time.Time:
		return x.Format("2006-01-02 15:04:05.000")
	case string:
		return x
	default:
		return fmt.Sprint(x)
	}
}
