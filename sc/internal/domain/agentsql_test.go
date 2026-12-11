package domain

import (
	"strings"
	"testing"
)

// What the agent may ask a SQL Server: the text check on its own.
func TestCheckAgentStatement(t *testing.T) {
	allowed := []struct {
		sql   string
		group AgentSQLGroup
		reads string
	}{
		{"SELECT name, recovery_model_desc FROM sys.databases;", AgentSQLSystem, "sys.databases"},
		{"select d.name, mf.size from sys.databases d join sys.master_files mf on mf.database_id = d.database_id where d.database_id > 4 order by d.name", AgentSQLSystem, "sys.databases sys.master_files"},
		{"SELECT TOP (5) t.text, s.execution_count FROM sys.dm_exec_query_stats s CROSS APPLY sys.dm_exec_sql_text(s.sql_handle) t ORDER BY s.total_worker_time DESC", AgentSQLSystem, "sys.dm_exec_query_stats sys.dm_exec_sql_text"},
		{"WITH big AS (SELECT object_id, SUM(row_count) AS n FROM sys.dm_db_partition_stats WHERE index_id IN (0, 1) GROUP BY object_id), named (id, name) AS (SELECT object_id, name FROM [sys].[objects]) SELECT n.name, b.n FROM big b JOIN named n ON n.id = b.object_id", AgentSQLSystem, "sys.dm_db_partition_stats sys.objects"},
		{"SELECT TOP 10 database_name, CONVERT(varchar(19), backup_finish_date, 120) FROM msdb.dbo.backupset WHERE type = 'D' ORDER BY backup_finish_date DESC", AgentSQLSystem, "msdb.dbo.backupset"},
		{"SELECT name FROM Sales.sys.tables UNION ALL SELECT name FROM master.sys.objects UNION ALL SELECT name FROM tempdb.sys.database_files", AgentSQLSystem, "sys.tables sys.objects sys.database_files"},
		{"SELECT o.name FROM (sys.objects o JOIN sys.indexes i ON i.object_id = o.object_id), sys.partitions p WHERE p.object_id = o.object_id", AgentSQLSystem, "sys.objects sys.indexes sys.partitions"},
		{"SELECT COUNT(*), MAX(CAST(size AS decimal(18, 2)) * 8 / 1024) FROM sys.database_files WHERE name NOT IN (SELECT name FROM sys.filegroups) OPTION (MAXDOP 1)", AgentSQLSystem, "sys.database_files sys.filegroups"},
		{"SELECT @@VERSION, SERVERPROPERTY('Edition'), DB_NAME()", AgentSQLSystem, ""},
		{"SELECT 'a;b -- not a comment', N'it''s' FROM sys.databases", AgentSQLSystem, "sys.databases"},
		{"SELECT c.name, OBJECT_DEFINITION(c.object_id) FROM sys.columns c", AgentSQLSchema, "sys.columns"},
		{"SELECT definition FROM sys.sql_modules", AgentSQLSchema, "sys.sql_modules"},
		{"SELECT COL_NAME(object_id, 1) FROM sys.objects", AgentSQLSchema, "sys.objects"},
		{"SELECT o.*, sys.objects.name, [o].[type] FROM sys.objects o", AgentSQLSystem, "sys.objects"},
		{"SELECT 1.5, 1e3, 2E-4, 0x1F, 2. FROM sys.databases WHERE database_id>4", AgentSQLSystem, "sys.databases"},
		{"SELECT STRING_AGG(name, ',') WITHIN GROUP (ORDER BY name) AS [select] FROM sys.databases", AgentSQLSystem, "sys.databases"},
		{"SELECT 'a'FROM sys.databases", AgentSQLSystem, "sys.databases"},
		{"SELECT name, 1e FROM sys.databases OPTION (MAXDOP 1, RECOMPILE)", AgentSQLSystem, "sys.databases"},
		{"SELECT SYSDATETIME(), system_type_id FROM sys.types", AgentSQLSchema, "sys.types"},
	}
	for _, c := range allowed {
		got, err := CheckAgentStatement(c.sql, "Sales")
		if err != nil {
			t.Errorf("refused: %s\n  %v", c.sql, err)
			continue
		}
		if got.Group != c.group || strings.Join(got.Reads, " ") != c.reads {
			t.Errorf("%s\n  group %s reads %v, want %s %q", c.sql, got.Group, got.Reads, c.group, c.reads)
		}
		if strings.HasSuffix(got.SQL, ";") {
			t.Errorf("the closing semicolon stayed: %q", got.SQL)
		}
	}

	refused := []struct{ sql, says string }{
		// A table of the database, however it is named.
		{"SELECT * FROM dbo.Orders", "dbo.Orders"},
		{"SELECT * FROM Orders", "Orders"},
		{"SELECT * FROM [Sales].[dbo].[Orders]", "Sales.dbo.Orders"},
		{"SELECT name, (SELECT COUNT(*) FROM dbo.Orders) FROM sys.databases", "dbo.Orders"},
		{"SELECT name FROM sys.databases WHERE EXISTS (SELECT 1 FROM dbo.Orders)", "dbo.Orders"},
		{"SELECT * FROM sys.objects o, dbo.Orders x", "dbo.Orders"},
		{"SELECT * FROM (sys.objects o JOIN dbo.Orders x ON 1 = 1)", "dbo.Orders"},
		{"SELECT * FROM ((dbo.Orders x JOIN sys.objects o ON 1 = 1))", "dbo.Orders"},
		{"SELECT * FROM sys.objects o CROSS APPLY dbo.fnOrders(o.object_id) f", "dbo.fnOrders"},
		{"WITH o AS (SELECT * FROM dbo.Orders) SELECT * FROM o", "dbo.Orders"},
		{"SELECT name FROM sys.databases UNION ALL SELECT Customer FROM dbo.Orders", "dbo.Orders"},
		// What a system view must not give.
		{"SELECT * FROM sys.dm_db_stats_histogram(OBJECT_ID('dbo.Orders'), 1)", "sys.dm_db_stats_histogram"},
		{"SELECT name, password_hash FROM sys.sql_logins", "sys.sql_logins"},
		{"SELECT * FROM sys.credentials", "sys.credentials"},
		{"SELECT * FROM sys.fn_dblog(NULL, NULL)", "sys.fn_dblog"},
		{"SELECT name FROM sysobjects", "sysobjects"},
		{"SELECT name FROM master.dbo.syslogins", "master.dbo.syslogins"},
		{"SELECT name FROM master..syslogins", "master..syslogins"},
		{"SELECT command FROM msdb.dbo.sysjobsteps", "msdb.dbo.sysjobsteps"},
		{"SELECT * FROM dbo.backupset", "dbo.backupset"},
		{"SELECT LOGINPROPERTY('sa', 'PasswordHash')", "LOGINPROPERTY"},
		{"SELECT CERTPRIVATEKEY(256, 'x')", "CERTPRIVATEKEY"},
		{"SELECT dbo.fnSecret(1)", "fnSecret"},
		{"SELECT [LOGINPROPERTY]('sa', 'PasswordHash')", "LOGINPROPERTY"},
		{"SELECT p.query_plan.value('(//@StatementText)[1]', 'nvarchar(max)') FROM sys.dm_exec_cached_plans c CROSS APPLY sys.dm_exec_query_plan(c.plan_handle) p", "value"},
		// A keyword SQL Server sees and a careless reader does not: a number runs into FROM, a word
		// that is an alias here and a clause elsewhere, a clause of one table that the list goes on after.
		{"SELECT password_hash,1FROM sys.sql_logins", "space after the number"},
		{"SELECT password_hash,1eFROM sys.sql_logins", "space after the number"},
		{"SELECT password_hash,1e1FROM sys.sql_logins", "space after the number"},
		{"SELECT password_hash,0x1FROM sys.sql_logins", "space after the number"},
		{"SELECT password_hash,$1FROM sys.sql_logins", "character"},
		{"SELECT password_hash,1.FROM sys.sql_logins", "space after the number"},
		// The same with a source of one part, which nothing but seeing FROM can refuse here: these
		// pass if the keyword is missed.
		{"SELECT 1FROM Orders", "space after the number"},
		{"SELECT 1.FROM Orders", "space after the number"},
		{"SELECT 1.e5FROM Orders", "space after the number"},
		{"SELECT 1.eFROM Orders", "space after the number"},
		{"SELECT 1eFROM Orders", "space after the number"},
		{"SELECT 1e+FROM Orders", "space after the number"},
		{"SELECT .5FROM Orders", "space after the number"},
		{"SELECT 0xFROM Orders", "space after the number"},
		{"SELECT 1 FROM sys.objects window, Orders", "Orders"},
		{"SELECT 1 FROM sys.objects FOR SYSTEM_TIME ALL, Orders", "Orders"},
		// A comma after a bracket in the list of what is read from.
		{"SELECT 1 FROM sys.objects WITH (NOLOCK), Orders", "Orders"},
		{"SELECT 1 FROM sys.dm_exec_sql_text(NULL) t, Orders", "Orders"},
		{"SELECT 1 FROM (SELECT 1 x) d, Orders", "Orders"},
		{"SELECT 1 FROM (sys.objects o JOIN sys.schemas s ON 1=1), Orders", "Orders"},
		{"SELECT 1 FROM sys.objects o JOIN sys.schemas s ON o.schema_id IN (SELECT 1 WHERE 1=1), Orders", "Orders"},
		{"SELECT 1 FROM sys.objects o CROSS APPLY (SELECT 1 x) a, Orders", "Orders"},
		{"SELECT 1 FROM sys.objects o PIVOT (COUNT(object_id) FOR type IN ([U],[V])) p, Orders", "Orders"},
		// A function called another way than by its plain name.
		{"SELECT 1 FROM ::fn_dblog(NULL,NULL)", "character"},
		{"SELECT [OBJECT_DEFINITION](1) FROM sys.databases", "plain name"},
		{"SELECT [LOGINPROPERTY]('sa','PasswordHash') FROM sys.databases", "plain name"},
		// SQL Server's old system tables, found by a bare name.
		{"SELECT text,1.e5FROM syscomments", "space after the number"},
		{"SELECT text FROM syscomments", "begins with sys"},
		{"SELECT name FROM [sysobjects]", "begins with sys"},
		{"SELECT syslogins.name FROM sys.databases", "begins with sys"},
		{"SELECT (SELECT TOP 1 password FROM syslogins) FROM sys.databases", "begins with sys"},
		{"SELECT sysobjects FROM sys.databases", "begins with sys"},
		{"SELECT l.password_hash FROM sys.objects window, sys.sql_logins l", "sys.sql_logins"},
		{"SELECT 1 FROM sys.objects FOR SYSTEM_TIME ALL, sys.sql_logins l", "sys.sql_logins"},
		{"SELECT name\u00a0FROM sys.sql_logins", "character"},
		{"SELECT n\u0430me FROM sys.databases", "character"},
		{"SELECT name AS where FROM sys.databases", "in brackets"},
		{"SELECT o.from FROM sys.objects o", "in brackets"},
		// A name with a schema names an object wherever it stands.
		{"SELECT sys.sql_logins.password_hash FROM sys.databases", "sys.sql_logins"},
		{"SELECT dbo.Orders.Customer FROM sys.databases", "dbo.Orders"},
		{"SELECT master.dbo.syslogins.name FROM sys.databases", "master.dbo.syslogins"},
		{"SELECT name FROM sys.databases WHERE sys.fn_x(1) = 1", "sys.fn_x"},
		// Another database, another server.
		{"SELECT name FROM OtherClient.sys.tables", "OtherClient.sys.tables"},
		{"SELECT name FROM SRV.master.sys.databases", "linked server"},
		{"SELECT * FROM OPENROWSET('SQLNCLI', 'x', 'SELECT 1')", "OPENROWSET"},
		{"SELECT * FROM OPENQUERY(SRV, 'SELECT 1')", "OPENQUERY"},
		// Anything but one SELECT that reads.
		{"SELECT 1; SELECT 2", "one statement"},
		{"SELECT name INTO #t FROM sys.databases", "INTO"},
		{"SELECT name FROM sys.databases; DROP TABLE dbo.Orders", "one statement"},
		{"UPDATE sys.databases SET name = 'x'", "Only one SELECT"},
		{"EXEC sp_who2", "Only one SELECT"},
		{"WITH x AS (SELECT 1 AS a) DELETE FROM x", "DELETE"},
		{"SELECT NEXT VALUE FOR dbo.seq", "NEXT VALUE"},
		{"SELECT name FROM sys.databases WHERE name = @n", "variable"},
		{"SELECT * FROM #t", "#t"},
		{"SELECT name FROM sys.databases -- WHERE 1 = 1", "comments"},
		{"SELECT name /* x */ FROM sys.databases", "comments"},
		{"SELECT name FROM sys.databases WHERE name = 'x", "not closed"},
		{"SELECT name FROM sys.databases WHERE (database_id > 4", "brackets"},
		{"SELECT name FROM", "ends where"},
		{"", "empty"},
	}
	for _, c := range refused {
		_, err := CheckAgentStatement(c.sql, "Sales")
		if err == nil {
			t.Errorf("allowed: %s", c.sql)
		} else if !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s\n  says %q, want it to name %q", c.sql, err, c.says)
		}
	}

	// A question about the server names no database of its own.
	if _, err := CheckAgentStatement("SELECT name FROM Sales.sys.tables", ""); err == nil {
		t.Error("a question about the server read a database by name")
	}
	if _, err := CheckAgentStatement(strings.Repeat("SELECT 1 ", 1000), ""); err == nil || !strings.Contains(err.Error(), "too long") {
		t.Errorf("a statement past the length: %v", err)
	}
}

// What SQL Server says a statement would touch: the plan check on its own.
func TestCheckAgentPlan(t *testing.T) {
	plan := func(kind string, objects ...string) string {
		return `<ShowPlanXML xmlns="http://schemas.microsoft.com/sqlserver/2004/07/showplan"><BatchSequence><Batch><Statements>` +
			`<StmtSimple StatementType="` + kind + `"><QueryPlan><RelOp PhysicalOp="Clustered Index Scan">` +
			strings.Join(objects, "") + `</RelOp></QueryPlan></StmtSimple></Statements></Batch></BatchSequence></ShowPlanXML>`
	}
	ok := []string{
		plan("SELECT", `<Object Table="[SYSREQUESTS]"/>`),
		plan("SELECT", `<Object Database="[Sales]" Schema="[sys]" Table="[sysschobjs]"/>`, `<Object Database="[mssqlsystemresource]" Schema="[sys]" Table="[x]"/>`),
		plan("SELECT", `<Object Database="[master]" Schema="[sys]" Table="[sysdbreg]"/>`, `<Object Database="[msdb]" Schema="[dbo]" Table="[backupset]"/>`),
		plan("SELECT", `<Object Database="[sales]" Schema="[sys]" Table="[sysidxstats]"/>`),
		plan("SELECT WITHOUT QUERY"),
	}
	for _, p := range ok {
		if err := CheckAgentPlan(p, "Sales"); err != nil {
			t.Errorf("refused: %v\n%s", err, p)
		}
	}
	two := strings.Replace(plan("SELECT"), "</Statements>", `<StmtSimple StatementType="SELECT"/></Statements>`, 1)
	refused := []struct{ plan, says string }{
		{plan("SELECT", `<Object Database="[Sales]" Schema="[dbo]" Table="[Orders]"/>`), "table of a database"},
		{plan("SELECT", `<Object Database="[Sales]" Schema="[sys]" Table="[sysschobjs]"/>`, `<Object Database="[Sales]" Schema="[audit]" Table="[Log]"/>`), "table of a database"},
		{plan("SELECT", `<Object Database="[OtherClient]" Schema="[sys]" Table="[sysschobjs]"/>`), "another database"},
		{plan("SELECT", `<Object Database="[msdb]" Schema="[dbo]" Table="[sysjobsteps]"/>`), "msdb"},
		{plan("SELECT", `<Object Server="[SRV]" Database="[master]" Schema="[sys]" Table="[x]"/>`), "another server"},
		{plan("SELECT", `<Object Table="[DM_DB_STATS_HISTOGRAM]"/>`), "histogram"},
		{plan("SELECT", `<UserDefinedFunction FunctionName="[Sales].[dbo].[fn]"/>`), "function of the database"},
		{plan("SELECT", `<Object Database="[master]" Schema="[sys]" Table="[sysxlgns]"/><Intrinsic FunctionName="LoginProperty"/>`), "password"},
		{plan("SELECT", `<Object Database="[master]" Schema="[sys]" Table="[sysxlgns]"/><ScalarOperator ScalarString="CONVERT(varbinary(256),LoginProperty([master].[sys].[sysxlgns].[name] as [p].[name],'PasswordHash'),0)"/>`), "password"},
		{strings.Replace(plan("SELECT"), "Clustered Index Scan", "Remote Query", 1), "another server"},
		{plan("SELECT INTO", `<Object Table="[SYSREQUESTS]"/>`), "not a plain SELECT"},
		{plan("UPDATE"), "not a plain SELECT"},
		{two, "2 statements"},
		{strings.Replace(plan("SELECT"), "<StmtSimple", "<StmtCond/><StmtSimple", 1), "StmtCond"},
		{"1", "did not answer with a plan"},
		{"", "did not answer with a plan"},
		{`<ShowPlanXML><BatchSequence>`, "could not be read"},
		{`<ShowPlanXML></ShowPlanXML>`, "0 statements"},
	}
	for _, c := range refused {
		err := CheckAgentPlan(c.plan, "Sales")
		if err == nil {
			t.Errorf("allowed: %s", c.plan)
		} else if !strings.Contains(err.Error(), c.says) {
			t.Errorf("says %q, want %q\n%s", err, c.says, c.plan)
		}
	}
	// A question about the server has no database of its own: a user database in the plan is another one.
	if err := CheckAgentPlan(plan("SELECT", `<Object Database="[Sales]" Schema="[sys]" Table="[sysschobjs]"/>`), ""); err == nil {
		t.Error("a question about the server read a database")
	}
}

// A value as long as an allowed schema statement's may be is shown whole whatever its script: the
// answer's limit counts characters, as the value's own limit does.
func TestAgentRowsTextCountsCharacters(t *testing.T) {
	code := strings.Repeat("я", AgentMaxSchemaCellChars)
	got := AgentRowsText(AgentRows{Columns: []string{"definition"}, Rows: [][]string{{code}}})
	if !strings.Contains(got, code) || strings.Contains(got, "Left out") {
		t.Errorf("a %d-character value was left out", AgentMaxSchemaCellChars)
	}
}

func TestAgentRowsText(t *testing.T) {
	got := AgentRowsText(AgentRows{Columns: []string{"name", "size"}, Rows: [][]string{{"Sales", "10"}, {"Stock", "NULL"}}})
	if got != "name | size\nSales | 10\nStock | NULL\n" {
		t.Errorf("rows as text:\n%s", got)
	}
	if got := AgentRowsText(AgentRows{Columns: []string{"name"}}); !strings.Contains(got, "(no rows)") {
		t.Errorf("no rows:\n%s", got)
	}
	long := AgentRows{Columns: []string{"text"}, More: true, CellsCut: 3, CutAt: AgentMaxCellChars}
	for i := 0; i < AgentMaxRows; i++ {
		long.Rows = append(long.Rows, []string{strings.Repeat("x", 500)})
	}
	got = AgentRowsText(long)
	if len(got) > AgentMaxChars || !strings.Contains(got, "Left out: ") || !strings.Contains(got, "has more rows") || !strings.Contains(got, "3 values were cut") {
		t.Errorf("a long answer (%d characters): ...%s", len(got), got[len(got)-300:])
	}
}
