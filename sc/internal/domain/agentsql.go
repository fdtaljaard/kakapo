package domain

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// What the SQL agent may ask a SQL Server at the read-only level (ROADMAP, the AI, item 6). The agent
// writes its own statement; kakapo decides whether it runs. Two checks, each enough to refuse:
//
//   - CheckAgentStatement reads the statement's text: one SELECT, every view it reads from and every
//     function it calls on kakapo's own lists (below), no database named but the question's own and
//     SQL Server's. This is the only check that knows a harmless system view from one that holds a
//     password hash or a statistics histogram.
//   - CheckAgentPlan reads what SQL Server says the statement would touch, asked without running it
//     (collect.RunAgentStatement): no table of a client's database, however it was reached.
//
// The owner's rule is that no row of a client's table and no statistics histogram ever leaves the
// machine. Everything here refuses what it does not know: a view, a function or a word that is not on a
// list is refused by name, and the agent writes the statement another way.

// AgentSQLGroup is what a view or a function tells about, as the owner split it (2026-12-11).
type AgentSQLGroup string

const (
	// AgentSQLSystem: SQL Server about itself and its work: state, configuration, the management views,
	// Query Store, backup history, and the names and sizes of objects, which kakapo's pages show too.
	// A statement of this group runs without asking.
	AgentSQLSystem AgentSQLGroup = "system"
	// AgentSQLSchema: how a database is built: its columns, keys and constraints, and the code of its
	// views and procedures. Never rows. A statement of this group asks the person first; that step is
	// not built, so today it is refused.
	AgentSQLSchema AgentSQLGroup = "schema"
)

// The views and table functions of the sys schema a statement may read from, lower case.
var agentSysObjects = map[string]AgentSQLGroup{
	// The instance and its databases.
	"databases": AgentSQLSystem, "master_files": AgentSQLSystem, "database_files": AgentSQLSystem,
	"filegroups": AgentSQLSystem, "data_spaces": AgentSQLSystem, "configurations": AgentSQLSystem,
	"database_scoped_configurations": AgentSQLSystem, "server_principals": AgentSQLSystem,
	"dm_os_sys_info": AgentSQLSystem, "dm_os_sys_memory": AgentSQLSystem, "dm_os_process_memory": AgentSQLSystem,
	"dm_os_memory_clerks": AgentSQLSystem, "dm_os_performance_counters": AgentSQLSystem,
	"dm_os_wait_stats": AgentSQLSystem, "dm_os_waiting_tasks": AgentSQLSystem, "dm_os_schedulers": AgentSQLSystem,
	"dm_os_host_info": AgentSQLSystem, "dm_os_windows_info": AgentSQLSystem, "dm_os_volume_stats": AgentSQLSystem,
	"dm_os_enumerate_fixed_drives": AgentSQLSystem, "dm_server_services": AgentSQLSystem,
	"dm_io_virtual_file_stats": AgentSQLSystem, "dm_db_file_space_usage": AgentSQLSystem,
	"dm_db_log_space_usage": AgentSQLSystem, "dm_db_log_stats": AgentSQLSystem, "dm_db_log_info": AgentSQLSystem,
	"dm_db_persisted_sku_features": AgentSQLSystem,
	// What is running, and what ran.
	"dm_exec_requests": AgentSQLSystem, "dm_exec_sessions": AgentSQLSystem, "dm_exec_connections": AgentSQLSystem,
	"dm_exec_query_stats": AgentSQLSystem, "dm_exec_procedure_stats": AgentSQLSystem,
	"dm_exec_trigger_stats": AgentSQLSystem, "dm_exec_function_stats": AgentSQLSystem,
	"dm_exec_cached_plans": AgentSQLSystem, "dm_exec_sql_text": AgentSQLSystem, "dm_exec_query_plan": AgentSQLSystem,
	"dm_exec_text_query_plan": AgentSQLSystem, "dm_exec_input_buffer": AgentSQLSystem,
	"dm_exec_query_memory_grants": AgentSQLSystem, "dm_exec_query_resource_semaphores": AgentSQLSystem,
	"dm_exec_session_wait_stats": AgentSQLSystem,
	"dm_tran_locks":              AgentSQLSystem, "dm_tran_active_transactions": AgentSQLSystem,
	"dm_tran_session_transactions": AgentSQLSystem, "dm_tran_database_transactions": AgentSQLSystem,
	"dm_tran_version_store_space_usage": AgentSQLSystem,
	// Query Store.
	"database_query_store_options": AgentSQLSystem, "query_store_query": AgentSQLSystem,
	"query_store_query_text": AgentSQLSystem, "query_store_plan": AgentSQLSystem,
	"query_store_runtime_stats": AgentSQLSystem, "query_store_runtime_stats_interval": AgentSQLSystem,
	"query_store_wait_stats": AgentSQLSystem,
	// Objects by name and size, and how their indexes and statistics are used. A statistic's properties,
	// never its histogram.
	"objects": AgentSQLSystem, "tables": AgentSQLSystem, "views": AgentSQLSystem, "schemas": AgentSQLSystem,
	"indexes": AgentSQLSystem, "partitions": AgentSQLSystem, "allocation_units": AgentSQLSystem,
	"stats": AgentSQLSystem, "dm_db_stats_properties": AgentSQLSystem,
	"dm_db_partition_stats": AgentSQLSystem, "dm_db_index_usage_stats": AgentSQLSystem,
	"dm_db_index_operational_stats": AgentSQLSystem, "dm_db_index_physical_stats": AgentSQLSystem,
	"dm_db_missing_index_details": AgentSQLSystem, "dm_db_missing_index_groups": AgentSQLSystem,
	"dm_db_missing_index_group_stats": AgentSQLSystem, "dm_db_tuning_recommendations": AgentSQLSystem,
	"column_store_row_groups": AgentSQLSystem, "dm_db_column_store_row_group_physical_stats": AgentSQLSystem,
	// How the database is built.
	"columns": AgentSQLSchema, "index_columns": AgentSQLSchema, "stats_columns": AgentSQLSchema,
	"foreign_keys": AgentSQLSchema, "foreign_key_columns": AgentSQLSchema, "key_constraints": AgentSQLSchema,
	"check_constraints": AgentSQLSchema, "default_constraints": AgentSQLSchema, "computed_columns": AgentSQLSchema,
	"identity_columns": AgentSQLSchema, "types": AgentSQLSchema, "sql_modules": AgentSQLSchema,
	"procedures": AgentSQLSchema, "triggers": AgentSQLSchema, "parameters": AgentSQLSchema,
	"sql_expression_dependencies": AgentSQLSchema, "synonyms": AgentSQLSchema, "sequences": AgentSQLSchema,
	"extended_properties": AgentSQLSchema,
}

// The tables of msdb's dbo schema a statement may read from: backup and restore history, and SQL Server
// Agent's jobs by name and outcome. Never a job step's command or a mail, which can hold a password.
var agentMsdbObjects = map[string]AgentSQLGroup{
	"backupset": AgentSQLSystem, "backupmediafamily": AgentSQLSystem, "backupmediaset": AgentSQLSystem,
	"backupfile": AgentSQLSystem, "restorehistory": AgentSQLSystem, "suspect_pages": AgentSQLSystem,
	"sysjobs": AgentSQLSystem, "sysjobhistory": AgentSQLSystem, "sysjobschedules": AgentSQLSystem,
	"sysschedules": AgentSQLSystem, "sysjobactivity": AgentSQLSystem,
}

// The functions a statement may call, lower case. LOGINPROPERTY (a password hash) and CERTPRIVATEKEY
// are why this is a list of what is allowed and not of what is refused.
var agentFunctions = map[string]AgentSQLGroup{}

func init() {
	system := "count count_big sum avg min max stdev string_agg " +
		"row_number rank dense_rank ntile lag lead first_value last_value " +
		"cast convert try_cast try_convert format isnull coalesce nullif iif choose " +
		"len datalength left right substring ltrim rtrim trim upper lower replace charindex patindex concat concat_ws " +
		"stuff replicate quotename reverse str space parsename " +
		"abs round ceiling floor power sqrt sign log log10 exp " +
		"getdate sysdatetime getutcdate sysutcdatetime sysdatetimeoffset dateadd datediff datediff_big datepart datename " +
		"year month day eomonth datefromparts isdate switchoffset todatetimeoffset " +
		"db_name db_id object_name object_id object_schema_name schema_name schema_id file_name file_id filegroup_name " +
		"type_name objectproperty objectpropertyex databasepropertyex serverproperty fileproperty stats_date " +
		"suser_sname suser_name user_name original_login isnumeric " +
		// Type names take a length the way a function takes an argument.
		"varchar nvarchar char nchar varbinary binary decimal numeric float datetime2 datetimeoffset time"
	for _, f := range strings.Fields(system) {
		agentFunctions[f] = AgentSQLSystem
	}
	for _, f := range strings.Fields("object_definition col_name col_length columnproperty index_col indexkey_property indexproperty") {
		agentFunctions[f] = AgentSQLSchema
	}
}

// Words that may stand before an opening bracket without being a function.
var agentWordsBeforeBracket = agentWords("select from where and or not on in exists all any some when then else case as by over " +
	"top join apply values union except intersect having between like is distinct group within partition order " +
	"pivot unpivot for with offset fetch rows range percent ties only cross outer inner left right full option path")

// Words no statement kakapo runs for the agent may hold, wherever they stand: every way to change
// something, to run something else, or to reach out of the server.
var agentRefusedWords = agentWords("into insert update delete merge drop create alter truncate grant deny revoke backup restore " +
	"dbcc use declare set exec execute waitfor kill shutdown reconfigure openrowset openquery opendatasource openxml " +
	"bulk go begin commit rollback save print raiserror throw readtext writetext updatetext containstable freetexttable " +
	"semantickeyphrasetable semanticsimilaritytable tablesample")

// Words that end the list of tables a FROM began. Every one is a reserved word, which cannot be a name
// without brackets: a word that can also be an alias (WINDOW) must not be here, or a comma after that
// alias would not be read as the start of something read from. FOR is left out too (FROM t FOR
// SYSTEM_TIME ..., u goes on reading): a statement that uses it with a comma after is refused, which is
// the safe way to be wrong.
var agentWordsAfterFrom = agentWords("where group having order union except intersect option select")

// Words that say where the statement reads from.
var agentWordsBeforeSource = agentWords("from join apply")

// The schemas a name is never a column's alias in: a name with one of these as a part, or with an empty
// part, names an object wherever it stands, and the object must be on a list.
var agentSchemaParts = map[string]bool{"sys": true, "dbo": true, "information_schema": true, "": true}

func agentWords(words string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(words) {
		out[w] = true
	}
	return out
}

// The databases a statement may name besides the question's own: SQL Server's.
var agentSystemDatabases = map[string]bool{"master": true, "msdb": true, "tempdb": true}

// AgentStatementMaxChars is the longest statement kakapo reads.
const AgentStatementMaxChars = 8000

// AgentStatement is a statement that passed CheckAgentStatement.
type AgentStatement struct {
	// SQL is the statement as it will run: trimmed, without a closing semicolon.
	SQL string
	// Group is the widest group of what it reads and calls.
	Group AgentSQLGroup
	// Reads are the views and table functions it reads from, as kakapo names them ("sys.databases",
	// "msdb.dbo.backupset"), in the order met, each once.
	Reads []string
}

type agentToken struct {
	kind agentTokenKind
	// text is the token as written, except a quoted name, which is its name without the quotes.
	text string
}

type agentTokenKind int

const (
	agentTokWord   agentTokenKind = iota // a bare word: a keyword or a name
	agentTokName                         // a name in brackets or double quotes: never a keyword
	agentTokString                       // a string literal
	agentTokNumber
	agentTokPunct // one of . , ( ) ; or an operator character
)

func (t agentToken) is(word string) bool {
	return t.kind == agentTokWord && strings.EqualFold(t.text, word)
}
func (t agentToken) punct(p string) bool { return t.kind == agentTokPunct && t.text == p }
func (t agentToken) name() bool          { return t.kind == agentTokWord || t.kind == agentTokName }

// agentTokens splits a statement into tokens. A comment is refused: nothing kakapo runs for the agent
// needs one, and a statement whose meaning depends on where a comment ends is one to refuse.
func agentTokens(sql string) ([]agentToken, error) {
	var out []agentToken
	r := []rune(sql)
	for i := 0; i < len(r); {
		c := r[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			i++
		case c == '-' && i+1 < len(r) && r[i+1] == '-', c == '/' && i+1 < len(r) && r[i+1] == '*':
			return nil, fmt.Errorf("Write the statement without comments.")
		case c == '\'':
			j, ok := agentQuotedEnd(r, i, '\'')
			if !ok {
				return nil, fmt.Errorf("A string in the statement is not closed.")
			}
			out, i = append(out, agentToken{agentTokString, string(r[i:j])}), j
		case c == '[' || c == '"':
			closing := c
			if c == '[' {
				closing = ']'
			}
			j, ok := agentQuotedEnd(r, i, closing)
			if !ok {
				return nil, fmt.Errorf("A quoted name in the statement is not closed.")
			}
			name := strings.ReplaceAll(string(r[i+1:j-1]), string([]rune{closing, closing}), string(closing))
			out, i = append(out, agentToken{agentTokName, name}), j
		case c >= '0' && c <= '9':
			// A number and nothing more. SQL Server reads 1FROM as 1 and FROM, so a letter straight
			// after a number is refused: the keyword it may begin must be seen as one.
			j := agentNumberEnd(r, i)
			if j < len(r) && (agentLetter(r[j]) || strings.ContainsRune("_@#$", r[j])) {
				return nil, fmt.Errorf("Write a space after the number %s.", string(r[i:j]))
			}
			out, i = append(out, agentToken{agentTokNumber, string(r[i:j])}), j
		case agentLetter(c) || c == '_' || c == '@' || c == '#':
			j := i
			for j < len(r) && (agentLetter(r[j]) || (r[j] >= '0' && r[j] <= '9') || strings.ContainsRune("_@#", r[j])) {
				j++
			}
			// N'...' is a string.
			if j == i+1 && (c == 'N' || c == 'n') && j < len(r) && r[j] == '\'' {
				end, ok := agentQuotedEnd(r, j, '\'')
				if !ok {
					return nil, fmt.Errorf("A string in the statement is not closed.")
				}
				out, i = append(out, agentToken{agentTokString, string(r[i:end])}), end
				continue
			}
			out, i = append(out, agentToken{agentTokWord, string(r[i:j])}), j
		case strings.ContainsRune(".,();=<>!+-*/%&|^~", c):
			out, i = append(out, agentToken{agentTokPunct, string(c)}), i+1
		default:
			return nil, fmt.Errorf("The statement holds a character kakapo does not read: %q.", string(c))
		}
	}
	return out, nil
}

// agentLetter is a letter kakapo reads outside a string or a quoted name: a to z. Any other letter is
// refused there, with every other character it does not know.
func agentLetter(c rune) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }

// agentNumberEnd is the index after the number that starts at r[i], read as SQL Server reads one, which
// is greedy: digits, a dot with or without digits after it, an e with or without a sign and digits
// (1., 1.e5, 1e and 1e+ are all numbers to it), or a binary value (0x...). Reading less than SQL Server
// does would leave a letter of the number to join the keyword after it.
func agentNumberEnd(r []rune, i int) int {
	digit := func(j int) bool { return j < len(r) && r[j] >= '0' && r[j] <= '9' }
	j := i
	if r[j] == '0' && j+1 < len(r) && (r[j+1] == 'x' || r[j+1] == 'X') {
		j += 2
		for j < len(r) && (digit(j) || (r[j] >= 'a' && r[j] <= 'f') || (r[j] >= 'A' && r[j] <= 'F')) {
			j++
		}
		return j
	}
	for digit(j) {
		j++
	}
	if j < len(r) && r[j] == '.' {
		j++
		for digit(j) {
			j++
		}
	}
	if j < len(r) && (r[j] == 'e' || r[j] == 'E') {
		j++
		if j < len(r) && (r[j] == '+' || r[j] == '-') {
			j++
		}
		for digit(j) {
			j++
		}
	}
	return j
}

// agentQuotedEnd is the index after the quote that closes the one at r[start]; a doubled quote is the quote
// itself.
func agentQuotedEnd(r []rune, start int, closing rune) (int, bool) {
	for j := start + 1; j < len(r); j++ {
		if r[j] != closing {
			continue
		}
		if j+1 < len(r) && r[j+1] == closing {
			j++
			continue
		}
		return j + 1, true
	}
	return 0, false
}

// CheckAgentStatement reads a statement the agent wrote for a question about database ("" for a
// question about the server) and returns it as it may run, or says in words the agent can act on why
// it may not. It does not say the statement is safe to run: CheckAgentPlan must agree.
func CheckAgentStatement(sql, database string) (AgentStatement, error) {
	sql = strings.TrimSpace(sql)
	if sql == "" {
		return AgentStatement{}, fmt.Errorf("The statement is empty.")
	}
	if len([]rune(sql)) > AgentStatementMaxChars {
		return AgentStatement{}, fmt.Errorf("The statement is too long: the most is %d characters.", AgentStatementMaxChars)
	}
	toks, err := agentTokens(sql)
	if err != nil {
		return AgentStatement{}, err
	}
	// One closing semicolon is the statement's end, and is left off.
	if n := len(toks); n > 0 && toks[n-1].punct(";") {
		toks = toks[:n-1]
		sql = strings.TrimSpace(strings.TrimSuffix(sql, ";"))
	}
	if len(toks) == 0 || !(toks[0].is("select") || toks[0].is("with")) {
		return AgentStatement{}, fmt.Errorf("Only one SELECT statement runs here. Start with SELECT, or with WITH for a common table expression.")
	}
	out := AgentStatement{SQL: sql, Group: AgentSQLSystem}
	read := func(name string, g AgentSQLGroup) {
		for _, r := range out.Reads {
			if r == name {
				return
			}
		}
		out.Reads = append(out.Reads, name)
		if g == AgentSQLSchema {
			out.Group = AgentSQLSchema
		}
	}

	at := func(i int) agentToken {
		if i >= 0 && i < len(toks) {
			return toks[i]
		}
		return agentToken{kind: agentTokPunct}
	}
	// frames is one entry for each open bracket, and one for the statement: whether a list of tables
	// is being read there (after FROM, until a word that ends it).
	type frame struct{ tables bool }
	frames := []frame{{}}
	ctes := map[string]bool{}
	// header is true while the common table expressions before the statement's own SELECT are read.
	header := toks[0].is("with")
	// source is true when the next token must begin something a FROM reads from.
	source := false

	for i := 0; i < len(toks); i++ {
		t := toks[i]
		top := &frames[len(frames)-1]

		// SQL Server's old system tables (sysobjects, syscomments, syslogins) are found by their bare
		// name, with no schema for the rules below to see. So a name that begins with sys and stands
		// first is refused wherever it stands, unless it is the schema sys, a function on the list, or
		// a column such as system_type_id.
		if w := strings.ToLower(agentUnbracket(t.text)); t.name() && !at(i-1).punct(".") && strings.HasPrefix(w, "sys") && !strings.HasPrefix(w, "system_") {
			schema := w == "sys" && at(i+1).punct(".")
			_, function := agentFunctions[w]
			if !schema && !(function && t.kind == agentTokWord && at(i+1).punct("(")) {
				return AgentStatement{}, fmt.Errorf("kakapo does not let the statement use the name %s: a name that begins with sys can be one of SQL Server's old system tables. Read the view in the sys schema instead (sys.objects, not sysobjects), or give the alias another name.", t.text)
			}
		}

		if source {
			source = false
			switch {
			case t.punct("("):
				// A query in brackets, or tables joined in brackets: the first thing inside a join in
				// brackets is something read from, too.
				inner := frame{}
				if next := at(i + 1); !(next.is("select") || next.is("with") || next.is("values")) {
					inner.tables, source = true, true
				}
				frames = append(frames, inner)
				continue
			case t.name():
				parts, end := agentNameParts(toks, i)
				if at(end).punct("(") {
					// A table function: it is on the list or it is refused; what it is given is read
					// as any other part of the statement.
					name, g, err := agentObject(parts, database, ctes, true)
					if err != nil {
						return AgentStatement{}, err
					}
					read(name, g)
					frames = append(frames, frame{})
					i = end
					continue
				}
				name, g, err := agentObject(parts, database, ctes, false)
				if err != nil {
					return AgentStatement{}, err
				}
				if name != "" {
					read(name, g)
				}
				i = end - 1
				continue
			default:
				return AgentStatement{}, fmt.Errorf("kakapo cannot tell what the statement reads from after FROM, JOIN or APPLY. Name each view in full, such as sys.databases.")
			}
		}

		// A name of several parts that is not after FROM: a column with its table or alias. No part of
		// it may be a word that steers this reading, it is never called, and when it names a schema
		// it names an object, which must be on a list like any other.
		if t.name() && at(i+1).punct(".") {
			parts, end := agentNameParts(toks, i)
			for k := i; k < end; k++ {
				if w := strings.ToLower(toks[k].text); toks[k].kind == agentTokWord && (agentRefusedWords[w] || agentWordsAfterFrom[w] || agentWordsBeforeSource[w]) {
					return AgentStatement{}, fmt.Errorf("Write the name %s in brackets: it is also a keyword.", toks[k].text)
				}
			}
			if at(end).punct("(") {
				return AgentStatement{}, fmt.Errorf("kakapo does not let the statement call %s: a function is called by its own name, and a method of a value is not allowed.", strings.Join(parts, "."))
			}
			for k := 0; k < len(parts)-1; k++ {
				if agentSchemaParts[strings.ToLower(parts[k])] {
					name, g, err := agentObject(parts[:k+2], database, ctes, false)
					if err != nil {
						return AgentStatement{}, err
					}
					read(name, g)
					break
				}
			}
			i = end - 1
			continue
		}
		// A word after AS is a name, and a name is never one of the words that steer this reading.
		if w := strings.ToLower(t.text); t.kind == agentTokWord && at(i-1).is("as") && (agentWordsAfterFrom[w] || agentWordsBeforeSource[w]) {
			return AgentStatement{}, fmt.Errorf("Write the name %s in brackets: it is also a keyword.", t.text)
		}

		switch {
		case t.punct(";"):
			return AgentStatement{}, fmt.Errorf("Only one statement runs at a time: write it without a semicolon inside.")
		case t.punct("("):
			frames = append(frames, frame{})
		case t.punct(")"):
			if len(frames) == 1 {
				return AgentStatement{}, fmt.Errorf("The statement's brackets do not match.")
			}
			frames = frames[:len(frames)-1]
			// After the query of a common table expression: another one, or the statement itself.
			if header && len(frames) == 1 && !at(i+1).punct(",") {
				header = false
			}
		case t.punct(","):
			if top.tables {
				source = true
			}
		case t.kind == agentTokWord:
			w := strings.ToLower(t.text)
			switch {
			case agentRefusedWords[w]:
				return AgentStatement{}, fmt.Errorf("The statement may not hold %s: only a SELECT that reads runs here.", strings.ToUpper(w))
			case w == "next" && at(i+1).is("value"):
				return AgentStatement{}, fmt.Errorf("The statement may not take a sequence's NEXT VALUE: that changes the sequence.")
			case strings.HasPrefix(w, "@") && !strings.HasPrefix(w, "@@"):
				return AgentStatement{}, fmt.Errorf("The statement may not use a variable (%s): write the value itself.", t.text)
			case strings.HasPrefix(w, "#"):
				return AgentStatement{}, fmt.Errorf("The statement may not use a temporary table (%s).", t.text)
			case agentWordsBeforeSource[w]:
				top.tables, source = true, true
			case agentWordsAfterFrom[w]:
				top.tables = false
			case header && len(frames) == 1 && w != "with" && w != "as":
				// The name of a common table expression, and its column list when it has one.
				ctes[w] = true
				if at(i + 1).punct("(") {
					end, err := agentSkipNameList(toks, i+1)
					if err != nil {
						return AgentStatement{}, err
					}
					i = end
				}
			case at(i+1).punct("(") && !agentWordsBeforeBracket[w]:
				if at(i - 1).punct(".") {
					return AgentStatement{}, fmt.Errorf("kakapo does not let the statement call %s: a function is called by its own name, and a method of a value is not allowed.", t.text)
				}
				g, ok := agentFunctions[w]
				if !ok {
					return AgentStatement{}, fmt.Errorf("kakapo does not let the statement call %s. Write it without that function.", strings.ToUpper(w))
				}
				if g == AgentSQLSchema {
					out.Group = AgentSQLSchema
				}
			}
		case t.kind == agentTokName:
			if header && len(frames) == 1 {
				ctes[strings.ToLower(t.text)] = true
				if at(i + 1).punct("(") {
					end, err := agentSkipNameList(toks, i+1)
					if err != nil {
						return AgentStatement{}, err
					}
					i = end
				}
			} else if at(i + 1).punct("(") {
				return AgentStatement{}, fmt.Errorf("kakapo does not let the statement call [%s]. Call a function by its plain name.", t.text)
			}
		}
	}
	if len(frames) != 1 {
		return AgentStatement{}, fmt.Errorf("The statement's brackets do not match.")
	}
	if source {
		return AgentStatement{}, fmt.Errorf("The statement ends where it should name what it reads from.")
	}
	return out, nil
}

// agentNameParts reads a name of one or more parts joined by dots, starting at toks[i], and returns the
// parts and the index after the name. An empty part ("master..sysobjects") is returned as "".
func agentNameParts(toks []agentToken, i int) ([]string, int) {
	parts := []string{toks[i].text}
	j := i + 1
	for j < len(toks) && toks[j].punct(".") {
		if j+1 < len(toks) && toks[j+1].name() {
			parts = append(parts, toks[j+1].text)
			j += 2
			continue
		}
		parts = append(parts, "")
		j++
	}
	return parts, j
}

// agentSkipNameList reads a column list in brackets, starting at the opening bracket toks[i], and returns
// the index of its closing bracket. It holds names and commas and nothing else.
func agentSkipNameList(toks []agentToken, i int) (int, error) {
	for j := i + 1; j < len(toks); j++ {
		switch {
		case toks[j].punct(")"):
			return j, nil
		case toks[j].name(), toks[j].punct(","):
		default:
			return 0, fmt.Errorf("kakapo cannot read the column list of a common table expression.")
		}
	}
	return 0, fmt.Errorf("The statement's brackets do not match.")
}

// agentObject says whether a statement about database may read from the object named by parts: a
// common table expression of its own (the name returned is ""), or a view or table function on
// kakapo's lists. function is whether the name is called as a function.
func agentObject(parts []string, database string, ctes map[string]bool, function bool) (string, AgentSQLGroup, error) {
	written := strings.Join(parts, ".")
	lower := make([]string, len(parts))
	for i, p := range parts {
		lower[i] = strings.ToLower(p)
	}
	if len(parts) == 1 {
		if !function && ctes[lower[0]] {
			return "", AgentSQLSystem, nil
		}
		return "", "", fmt.Errorf("kakapo does not let the statement read from %s. Name a system view in full, such as sys.databases; a table of the database is never read.", written)
	}
	db := ""
	if len(parts) == 3 {
		db = lower[0]
		lower = lower[1:]
		if db == "" || !(agentSystemDatabases[db] || (database != "" && db == strings.ToLower(database))) {
			return "", "", fmt.Errorf("kakapo does not let the statement read from %s: it may name only the database the question is about, master, msdb and tempdb.", written)
		}
	}
	if len(lower) != 2 {
		return "", "", fmt.Errorf("kakapo does not let the statement read from %s: a linked server is never read.", written)
	}
	switch {
	case lower[0] == "sys":
		if g, ok := agentSysObjects[lower[1]]; ok {
			return "sys." + lower[1], g, nil
		}
	case lower[0] == "dbo" && db == "msdb":
		if g, ok := agentMsdbObjects[lower[1]]; ok {
			return "msdb.dbo." + lower[1], g, nil
		}
	}
	return "", "", fmt.Errorf("kakapo does not let the statement read from %s: it is not on kakapo's list of system views. A table of the database is never read, and neither is a password, a credential or a statistics histogram.", written)
}

// CheckAgentPlan reads the estimated plan SQL Server made for a statement, without running it, and
// refuses the statement when it would touch anything but SQL Server's own objects: a table of a
// database however it was reached (by name, through a view, a synonym or a function), another
// database than the question's own and SQL Server's, more than one statement, or anything that is not
// a plain SELECT. database is "" for a question about the server.
//
// It knows nothing of which system view is harmless: CheckAgentStatement does. A plan that cannot be
// read is refused.
func CheckAgentPlan(plan, database string) error {
	if !strings.HasPrefix(strings.TrimSpace(plan), "<ShowPlanXML") {
		return fmt.Errorf("SQL Server did not answer with a plan for the statement")
	}
	dec := xml.NewDecoder(strings.NewReader(plan))
	statements := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("the plan for the statement could not be read: %v", err)
		}
		el, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		attr := func(name string) string {
			for _, a := range el.Attr {
				if a.Name.Local == name {
					return a.Value
				}
			}
			return ""
		}
		// A login's password hash is read inside SQL Server by a function of its own, which a plan
		// shows in what it computes. Refused here too in case the text check missed a way to it.
		for _, a := range el.Attr {
			if low := strings.ToLower(a.Value); strings.Contains(low, "loginproperty") || strings.Contains(low, "certprivatekey") {
				return fmt.Errorf("the statement reads a login's password or a key")
			}
		}
		switch name := el.Name.Local; {
		case name == "StmtSimple":
			statements++
			// A SELECT that reads from nothing (SELECT @@VERSION) is "SELECT WITHOUT QUERY".
			if kind := attr("StatementType"); kind != "SELECT" && kind != "SELECT WITHOUT QUERY" {
				return fmt.Errorf("the statement is not a plain SELECT (SQL Server calls it %q)", kind)
			}
		case strings.HasPrefix(name, "Stmt"):
			return fmt.Errorf("the statement is not a plain SELECT (SQL Server reads a %s in it)", name)
		case name == "UserDefinedFunction":
			return fmt.Errorf("the statement calls a function of the database")
		case name == "RelOp":
			if op := attr("PhysicalOp"); strings.HasPrefix(op, "Remote") {
				return fmt.Errorf("the statement reaches another server")
			}
		case name == "Object":
			server, db, schema, table := attr("Server"), agentUnbracket(attr("Database")), agentUnbracket(attr("Schema")), agentUnbracket(attr("Table"))
			if server != "" {
				return fmt.Errorf("the statement reaches another server")
			}
			// What SQL Server reads inside itself has a name and no schema. A histogram is one of
			// them, and is refused here too in case the text check missed a way to it.
			if strings.EqualFold(table, "DM_DB_STATS_HISTOGRAM") {
				return fmt.Errorf("the statement reads a statistics histogram")
			}
			if db != "" && !(agentSystemDatabases[strings.ToLower(db)] || strings.EqualFold(db, "mssqlsystemresource") ||
				(database != "" && strings.EqualFold(db, database))) {
				return fmt.Errorf("the statement reads another database")
			}
			switch {
			case schema == "", strings.EqualFold(schema, "sys"):
			case strings.EqualFold(schema, "dbo") && strings.EqualFold(db, "msdb"):
				if _, ok := agentMsdbObjects[strings.ToLower(table)]; !ok {
					return fmt.Errorf("the statement reads a table of msdb that is not on kakapo's list")
				}
			default:
				return fmt.Errorf("the statement reads a table of a database, and no table's rows are ever read")
			}
		}
	}
	if statements != 1 {
		return fmt.Errorf("SQL Server reads %d statements in it, and only one runs at a time", statements)
	}
	return nil
}

func agentUnbracket(s string) string {
	if len(s) >= 2 && s[0] == '[' && s[len(s)-1] == ']' {
		return strings.ReplaceAll(s[1:len(s)-1], "]]", "]")
	}
	return s
}

// AgentRows is what a statement returned, as text: at most the rows and the length kakapo allows.
type AgentRows struct {
	Columns []string
	Rows    [][]string
	// More is true when the statement had more rows than were read.
	More bool
	// CellsCut is how many values were longer than one value may be, and were cut at CutAt characters.
	CellsCut int
	CutAt    int
}

// The most a statement's answer may be: rows read, characters of one value, characters in all.
const (
	AgentMaxRows      = 200
	AgentMaxCellChars = 4000
	// A value of a statement the person allowed (stored code, mostly) may be most of the whole answer,
	// so that one procedure does not need a second approval for its second half.
	AgentMaxSchemaCellChars = 16000
	AgentMaxChars           = 20000
)

// AgentRowsText is r as the agent reads it: a line of column names, a line for each row, values
// separated by " | ", and what was left out said plainly. The text is at most AgentMaxChars.
func AgentRowsText(r AgentRows) string {
	if len(r.Columns) == 0 {
		return "The statement returned no columns."
	}
	var b strings.Builder
	b.WriteString(strings.Join(r.Columns, " | "))
	b.WriteString("\n")
	shown, chars := 0, utf8.RuneCountInString(b.String())
	for _, row := range r.Rows {
		line := strings.Join(row, " | ") + "\n"
		// Counted in characters, as a value's own limit is.
		if n := utf8.RuneCountInString(line); chars+n > AgentMaxChars-200 {
			break
		} else {
			chars += n
		}
		b.WriteString(line)
		shown++
	}
	switch {
	case len(r.Rows) == 0:
		b.WriteString("(no rows)\n")
	case shown < len(r.Rows):
		fmt.Fprintf(&b, "Left out: %d of the %d rows read, for length. Ask for fewer columns or rows.\n", len(r.Rows)-shown, len(r.Rows))
	}
	if r.More {
		fmt.Fprintf(&b, "The statement has more rows: kakapo reads the first %d. Use TOP, WHERE or ORDER BY to get the ones that matter.\n", AgentMaxRows)
	}
	if r.CellsCut > 0 {
		fmt.Fprintf(&b, "%d values were cut at %d characters.\n", r.CellsCut, r.CutAt)
	}
	return b.String()
}

// AgentStatementRun is one statement the agent wrote and what became of it, as the person is shown it.
type AgentStatementRun struct {
	SQL string `json:"sql"`
	// Outcome is "ran", "refused" (nothing ran), "failed", or "asked": the statement reads how the
	// database is built and waits for the person to allow it.
	Outcome string `json:"outcome"`
	// ID names a statement that was asked, for the person's answer; "" for any other.
	ID string `json:"id,omitempty"`
	// Rows is how many rows were read, and More whether the statement had more.
	Rows int  `json:"rows"`
	More bool `json:"more"`
	// Reason is why it was refused or how it failed.
	Reason string `json:"reason,omitempty"`
}

const (
	// AgentAsked: a statement of the schema group, put to the person, who has not answered yet.
	// AgentDeclined: the person said no. AgentLapsed: the person asked something else instead.
	AgentAsked    = "asked"
	AgentDeclined = "declined"
	AgentLapsed   = "lapsed"
	AgentRan      = "ran"
	AgentRefused  = "refused"
	AgentFailed   = "failed"
)
