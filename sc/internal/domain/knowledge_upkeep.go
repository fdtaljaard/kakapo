package domain

import "fmt"

// What kakapo knows about the checks of the Upkeep card: one record per check, in catalogue order
// (finding.go, Check). The words here are the one body the cards, Copy and the AI share.
//
// The checks and their texts come from the health check scan kakapo grew from (its quick scan, sections 6
// and 8) and from the contracts of phases 5b (MNT08), 5q (MNT03 on Express, MNT09), 5f (CHG01) and 5w
// (CHG02). A check with more than one way to fire keeps the other "why" texts beside its builder. The
// Microsoft pages were opened and read on 2026-12-10.
var upkeepKnowledge = []Check{
	{
		ID: "MNT01", Card: CardUpkeep, Owner: OwnerClientIT,
		Title:     "SQL Server Agent is running",
		Question:  "Is SQL Server Agent running and automatic?",
		ThenCheck: "Re-run: MNT01 gone.",
		Rule:      "SQL Server Agent should be running and set to start by itself. The check speaks up when the Agent service is not running (High) or its startup type is not Automatic (Low). On Express, which has no Agent, it says so for information.",
		Why:       "Agent runs scheduled backups, integrity checks and maintenance. While it is stopped, none of them run.",
		Sources: []Source{
			learn("SQL Server Agent", "https://learn.microsoft.com/en-us/sql/ssms/agent/sql-server-agent",
				"SQL Server Agent is the Windows service that runs scheduled administrative tasks (jobs)"),
			learn("Editions and supported features of SQL Server 2022", "https://learn.microsoft.com/en-us/sql/sql-server/editions-and-components-of-sql-server-2022",
				"SQL Server Agent is not part of the Express edition"),
			ours("With the service stopped, or not started again after a reboot, no scheduled backup or maintenance runs: that follows from what the service is, and is why a stopped Agent is High."),
		},
	},
	{
		ID: "MNT02", Card: CardUpkeep, Owner: OwnerUs,
		Title:     "Failed Agent jobs (last 7 days)",
		Question:  "Did any Agent job fail in the last 7 days?",
		ThenCheck: "Re-run after 7 days: MNT02 gone.",
		Rule:      "No Agent job should fail. One finding for each job that failed in the last 7 days: High for a job with \"backup\" in its name, Medium for any other. Not run on Express.",
		Why:       "Failing jobs usually mean backups, maintenance or business processes are silently not happening.",
		Sources: []Source{
			ours("A failed job is a fact from msdb's job history, not an opinion. A backup job is ranked higher because every day it fails adds a day to the data that could be lost."),
		},
	},
	{
		ID: "MNT03", Card: CardUpkeep, Owner: OwnerUs,
		Title:     "Index / statistics maintenance job exists",
		Question:  "Is there an index and statistics maintenance job?",
		ThenCheck: "Re-run after the first run: MNT03 gone and MNT04 empty.",
		Rule:      "Something must update statistics on a schedule. The check speaks up (Medium) when there is no enabled job that updates statistics and no maintenance plan, also when a job maintains indexes only. On Express it speaks up when kakapo's maintenance procedure does not serve the database: Low, or Medium when statistics are already out of date (MNT04).",
		Why:       "Statistics and indexes degrade as data changes. Without regular maintenance, queries slowly get worse over weeks and months.",
		Sources: []Source{
			learn("Statistics", "https://learn.microsoft.com/en-us/sql/relational-databases/statistics/statistics",
				"the optimizer estimates row counts from statistics, and out-of-date statistics give poor estimates and slower queries"),
			learn("Maintain indexes optimally to improve performance and reduce resource utilization", "https://learn.microsoft.com/en-us/sql/relational-databases/indexes/reorganize-and-rebuild-indexes",
				"much of what a rebuild gains comes from the statistics it refreshes, which a statistics update gives at far lower cost; index maintenance on a fixed schedule is not advised"),
			ours("Statistics are what the check insists on, not index rebuilds; an index job alone therefore does not pass it."),
		},
	},
	{
		ID: "MNT04", Card: CardUpkeep, Owner: OwnerUs,
		Title:     "Out-of-date statistics",
		Question:  "Are statistics out of date on big tables?",
		ThenCheck: "Re-run after the job: MNT04 empty.",
		Rule:      "Statistics on big tables should be current. The check speaks up (Medium) when a statistic on a user table of 10,000 rows or more has had at least 20% of its rows changed and was not updated for 7 days.",
		Why:       "Out-of-date statistics make the optimizer guess row counts wrongly, which leads to slow plans: scans instead of seeks, wrong join types, memory spills.",
		Sources: []Source{
			learn("Statistics", "https://learn.microsoft.com/en-us/sql/relational-databases/statistics/statistics",
				"out-of-date statistics give poor estimates and slower queries; before SQL Server 2016 an automatic update waits for 500 changes plus 20% of the rows"),
			ours("10,000 rows, 20% changed and 7 days are the scan's lines: a table large enough for a bad plan to hurt, changed as much as the old automatic threshold, and left that way for a week."),
		},
	},
	{
		ID: "MNT05", Card: CardUpkeep, Owner: OwnerUs,
		Title:     "Shrinks, cache clears and file growth events (last 7 days)",
		Question:  "Did a shrink or a cache clear run recently?",
		ThenCheck: "Re-run after 7 days: MNT05 gone. STO08 and WRK01 should not get worse again.",
		Rule:      fmt.Sprintf("Nothing should shrink files or clear the cache as a habit, and files should not grow in many small steps. From SQL Server's default trace over the last 7 days: Medium for each shrink, AUTO_SHRINK run or clear of the plan cache or buffer pool; for information when a single plan was evicted; Low when this database's files grew %d times or more, Medium from %d. Medium for each Agent job step that shrinks. Not run when the default trace is off.", mnt05GrowthsLow, mnt05GrowthsMedium),
		Why:       "A shrink fragments every index in the file and the file grows straight back; clearing the cache makes every query compile again and read from disk for a while; every growth pauses the queries that wait for the space. Each is usually a job or a habit that can be stopped.",
		Sources: []Source{
			learn("Shrink a database", "https://learn.microsoft.com/en-us/sql/relational-databases/databases/shrink-a-database",
				"a shrink increases index fragmentation and is not a regular maintenance operation; a file that grows back needed the space"),
			learn("DBCC FREEPROCCACHE (Transact-SQL)", "https://learn.microsoft.com/en-us/sql/t-sql/database-console-commands/dbcc-freeproccache-transact-sql",
				"clearing the plan cache makes every query compile again, a sudden and temporary drop in performance"),
			learn("Configure autogrow and autoshrink settings in SQL Server", "https://learn.microsoft.com/en-us/troubleshoot/sql/database-engine/database-file-operations/considerations-autogrow-autoshrink",
				"growth increments that are too small fragment the file and slow performance"),
			published("sp_Blitz (Brent Ozar Unlimited, First Responder Kit, MIT), checks 79, 180 and 206 to 210",
				"the checks the health check scan kakapo grew from names as the model for this one"),
			published("DarlingData sp_PerfCheck (Erik Darling, MIT)",
				"evicting one plan by its handle is reported for information, not as a problem"),
			ours(fmt.Sprintf("%d and %d growths in a week are the scan's lines: about three a day, and about one every working hour.", mnt05GrowthsLow, mnt05GrowthsMedium)),
		},
	},
	{
		ID: "MNT06", Card: CardUpkeep, Owner: OwnerClientIT,
		Title:     "Crashes (memory dumps) and severe errors",
		Question:  "Has SQL Server crashed (memory dump) or logged severe errors recently?",
		ThenCheck: "Re-run after 7 days: MNT06 gone.",
		Rule:      "SQL Server should not crash or log fatal errors. High for errors of severity 20 or higher in the default trace over the last 7 days. For memory dumps written in the last 30 days: High when the last is within 7 days, Medium otherwise.",
		Why:       "Severity 20 and up means SQL Server hit a fatal error: corruption (823, 824, 825), a crashed session, or a resource it could not get. A memory dump means it hit an error serious enough to record its memory: a bug, corruption, or failing hardware.",
		Sources: []Source{
			learn("Database Engine error severities", "https://learn.microsoft.com/en-us/sql/relational-databases/errors-events/database-engine-error-severities",
				"severities 20 to 24 are system problems and fatal: the task stops, and 22 to 24 mean a damaged table, database or disk"),
			learn("sys.dm_server_memory_dumps (Transact-SQL)", "https://learn.microsoft.com/en-us/sql/relational-databases/system-dynamic-management-views/sys-dm-server-memory-dumps-transact-sql",
				"one row for each memory dump file the engine wrote, with the time it was created"),
			published("sp_Blitz (Brent Ozar Unlimited, First Responder Kit, MIT), checks 171 and 150",
				"the checks the health check scan kakapo grew from names as the model for this one"),
			ours("7 and 30 days are the scan's windows: a dump this week is still happening, one from last month has to be explained."),
		},
	},
	{
		ID: "MNT07", Card: CardUpkeep, Owner: OwnerClientIT,
		Title:     "Alerts and an operator for corruption and severe errors",
		Question:  "Will anyone be told about corruption or a severe error?",
		ThenCheck: "RAISERROR('Alert test' 18 1) WITH LOG reaches the operator's mailbox.",
		Rule:      "Someone must be told of corruption and fatal errors. The check speaks up (Low) when no operator has an email address, when an alert is missing for severity 19 to 25 or for errors 823, 824 and 825, or when an alert notifies no one. Not run on Express.",
		Why:       "Corruption (errors 823, 824, 825) and fatal errors (severity 19 to 25) are only noticed when users complain, unless an alert mails someone. By then the corruption is in the backups too.",
		Sources: []Source{
			learn("Alerts", "https://learn.microsoft.com/en-us/sql/ssms/agent/alerts",
				"an alert answers a SQL Server event by its error number or its severity"),
			learn("Database Engine error severities", "https://learn.microsoft.com/en-us/sql/relational-databases/errors-events/database-engine-error-severities",
				"severity 19 and the fatal severities from 20 up are the ones a system administrator has to deal with"),
			learn("MSSQLSERVER_823", "https://learn.microsoft.com/en-us/sql/relational-databases/errors-events/mssqlserver-823-database-engine-error",
				"error 823 is a severe system-level condition that threatens the database's integrity and must be corrected at once"),
			published("sp_Blitz (Brent Ozar Unlimited, First Responder Kit, MIT), checks 31, 61 and 96",
				"the checks the health check scan kakapo grew from names as the model for this one"),
		},
	},
	{
		ID: "MNT08", Card: CardUpkeep, Owner: OwnerUs,
		Title:     "msdb history kept for ever",
		Question:  "Does anything prune the backup and job history?",
		ThenCheck: "Re-run after the first cleanup: MNT08 gone.",
		Rule:      fmt.Sprintf("msdb's backup and job history should be pruned. The check speaks up when msdb holds history and no enabled job prunes it: Low, or Medium above %s rows or with history more than %d years old.", n0int(mnt08MediumRows), mnt08MediumYears),
		Why:       "msdb is SQL Server's own database of Agent jobs and backups. Every backup and every job run adds rows to its history and nothing deletes them: a bloated msdb slows SQL Server Agent, the backup and restore dialogs and the Backups card's own reads, and it is carried in every backup of msdb. Microsoft recommends pruning the backup history periodically (sp_delete_backuphistory).",
		Sources: []Source{
			learn("sp_delete_backuphistory (Transact-SQL)", "https://learn.microsoft.com/en-us/sql/relational-databases/system-stored-procedures/sp-delete-backuphistory-transact-sql",
				"every backup and restore adds rows to msdb's history tables, and Microsoft recommends running the procedure periodically"),
			published("Ola Hallengren's SQL Server Maintenance Solution (MIT)",
				"its installation creates jobs that delete backup and job history older than 30 days"),
			ours(fmt.Sprintf("%s rows and %d years are kakapo's own lines for Medium (docs/phase5b-contract.md): history nobody would restore from, large enough to slow msdb.", n0int(mnt08MediumRows), mnt08MediumYears)),
		},
	},
	{
		ID: "MNT09", Card: CardUpkeep, Owner: OwnerUs,
		Title:     "A home-grown index job",
		Question:  "Does a procedure of its own rebuild indexes on a schedule?",
		ThenCheck: "After a week without it: MNT09 gone, and MNT04 stays quiet.",
		Rule:      fmt.Sprintf("Indexes should not be rebuilt or reorganised by a home-made procedure on a schedule. One finding for each procedure that alters indexes by their fragmentation and is run by an enabled job, or whose work shows as %d or more big indexes (over %s pages) with statistics read in full within one hour and no other index job to explain it. Medium when its rebuilds are offline (no ONLINE = ON, or an edition that cannot rebuild online), Low otherwise.", Mnt09FingerprintMin, n0int(Mnt09FingerprintPages)),
		Why:       "A rebuild is offline unless it asks for ONLINE = ON, and on Standard and Express it always is: each table is locked while its indexes are rebuilt. Rebuilding or reorganising every index that crosses a small threshold costs log, I/O and time, and Microsoft advises against index maintenance on a fixed schedule. The speed-up people see afterwards usually comes from the statistics a rebuild refreshes, which a statistics update gives for much less.",
		Sources: []Source{
			learn("Maintain indexes optimally to improve performance and reduce resource utilization", "https://learn.microsoft.com/en-us/sql/relational-databases/indexes/reorganize-and-rebuild-indexes",
				"do not maintain indexes on a fixed schedule or by fragmentation thresholds alone; much of the gain after a rebuild comes from its statistics update; an offline rebuild locks the table for its whole duration"),
			learn("Editions and supported features of SQL Server 2022", "https://learn.microsoft.com/en-us/sql/sql-server/editions-and-components-of-sql-server-2022",
				"online index rebuild is in Enterprise edition only"),
			ours(fmt.Sprintf("The %s pages are measured (SQL Server 2022, 2026-11-10): a statistics update samples above about 1,500 pages, so a full read on a bigger index is a rebuild's mark.", n0int(Mnt09FingerprintPages))),
		},
	},
	{
		ID: "CHG01", Card: CardUpkeep, Owner: OwnerUs,
		Title:     "Changes made outside kakapo are seen",
		Question:  "Can kakapo see the changes made outside it, for a week back?",
		ThenCheck: "Re-run: CHG01 gone, and the line under Recent changes names the trace's days.",
		Rule:      fmt.Sprintf("SQL Server's default trace should be on and reach back a week. The check speaks up when the trace is off (Medium) or holds fewer than %d days (Low).", chg01MinDays),
		Why:       "kakapo reads the changes made outside it (a release deployed, an index added in SSMS, a procedure altered) from SQL Server's default trace, and the tuning report measures them; the same trace is where MNT05 and MNT06 find shrinks, cache clears, growths and severe errors. The default trace is on when SQL Server is installed.",
		Sources: []Source{
			learn("Server configuration: default trace enabled", "https://learn.microsoft.com/en-us/sql/database-engine/configure-windows/default-trace-enabled-server-configuration-option",
				"the default trace is on by default and keeps a log of activity and changes; switching it on takes effect without a restart; a future version will remove it"),
			ours(fmt.Sprintf("%d days is the week the tuning report compares a change against (its five working days before).", chg01MinDays)),
		},
	},
	{
		ID: "CHG02", Card: CardUpkeep, Owner: OwnerUs,
		Title:     "kakapo's change log is on the server",
		Question:  "Can anyone on the server see what kakapo changed there?",
		ThenCheck: "Re-run: CHG02 gone, and master.dbo.kakapo_ChangeLog holds as many rows as kakapo's own log of the server.",
		Rule:      "A server kakapo has changed should carry kakapo's change log. The check speaks up (Low) when kakapo's own log holds an action on this server and the table master.dbo.kakapo_ChangeLog is not there.",
		Why:       "kakapo keeps its own log of every change it makes, but only in its file on the machine it runs on. Anyone else on the server (another consultant, the client's IT, an auditor) cannot see what kakapo did, nor when, nor who ran it.",
		Sources: []Source{
			ours("kakapo's own rule (docs/phase5w-contract.md): whoever else looks after the server must be able to see what kakapo changed without kakapo's file."),
		},
	},
}
