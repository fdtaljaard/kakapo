package domain

import "fmt"

// What kakapo knows about the checks of the Performance card: one record per check, in catalogue order
// (finding.go, Check). The words here are the one body the cards, Copy and the AI share.
//
// The checks and their texts come from the health check scan and the performance triage kakapo grew from,
// and from the contracts of phases 3e (PRS01, QRY01, DLK01), 3f (PRS02) and 5d (BLK01). A check with more
// than one way to fire keeps its other "why" texts beside its builder. The Microsoft pages were opened and
// read on 2026-12-10.

// deadlockWhy is why a deadlock matters: WRK06 counts them and DLK01 reads them.
const deadlockWhy = "In a deadlock two sessions each wait for the other, and SQL Server kills one. The killed one gets an error and its work is rolled back: a failed scan, a failed integration post."

var performanceKnowledge = []Check{
	{
		ID: "PRS01", Card: CardPerformance, Owner: OwnerUs,
		Title:     "Pressure right now",
		Question:  "Is the server short of threads, CPU or memory right now?",
		ThenCheck: "Re-run: PRS01 gone",
		Rule:      "Nothing should be queuing for a worker thread, for memory or for a CPU. One finding when, right now, worker threads in use reach 80% of the maximum, runnable tasks average 2 or more for each online scheduler, queries are waiting for a memory grant, or grants were forced since the restart: High, Critical when threads reach 90%.",
		Why:       "Pressure means work is queuing right now: requests for a worker thread, queries for memory, or tasks for a CPU. Users feel it as the whole application slowing down or freezing at once.",
		Sources: []Source{
			published("DarlingData sp_PressureDetector (Erik Darling, MIT)",
				"the signals read: worker threads against their maximum, runnable tasks for each scheduler, memory grants waiting and forced"),
			learn("sys.dm_os_wait_stats (Transact-SQL)", "https://learn.microsoft.com/en-us/sql/relational-databases/system-dynamic-management-views/sys-dm-os-wait-stats-transact-sql",
				"a task that waits for a worker thread is most often waiting behind batches that run too long"),
			learn("sys.dm_exec_query_memory_grants (Transact-SQL)", "https://learn.microsoft.com/en-us/sql/relational-databases/system-dynamic-management-views/sys-dm-exec-query-memory-grants-transact-sql",
				"the view shows the queries that wait for a memory grant and those that hold one"),
			ours("80% and 90% of the worker threads and 2 runnable tasks a scheduler are kakapo's own lines (docs/phase3e-contract.md): the point where new work has to queue."),
		},
	},
	{
		ID: "PRS02", Card: CardPerformance, Owner: OwnerUs,
		Title:     "Queries that gave up waiting for memory",
		Question:  "Did queries fail waiting for memory since the restart?",
		ThenCheck: "Re-run after a business day: no new timeouts in PRS02.",
		Rule:      "No query should give up waiting for memory. The check speaks up when queries timed out waiting for a memory grant since the restart: Medium above 10, High above 100.",
		Why:       "Each one is a query that failed: the user saw an error or a timeout, and the work was not done.",
		Sources: []Source{
			learn("sys.dm_exec_query_memory_grants (Transact-SQL)", "https://learn.microsoft.com/en-us/sql/relational-databases/system-dynamic-management-views/sys-dm-exec-query-memory-grants-transact-sql",
				"a query waiting for a memory grant gives up when its time-out passes"),
			published("DarlingData sp_PerfCheck and sp_PressureDetector (Erik Darling, MIT)",
				"memory grant time-outs counted since the restart, each one a failed query (error 8645)"),
			ours("10 and 100 are kakapo's own lines (docs/phase3f-contract.md): a handful since a restart can be one bad night, a hundred is a standing shortage."),
		},
	},
	{
		ID: "ACT01", Card: CardPerformance, Owner: OwnerUs,
		Title:     "Blocking right now",
		Question:  "Who is blocking right now?",
		ThenCheck: "Blocking gone and IDX11 shows which table it was on.",
		Rule:      "No session should hold others up for long. One finding for each session at the head of a blocking chain whose longest blocked request has waited 5 seconds or more: Medium, High from 30 seconds.",
		Why:       "Blocked users see the application hang. A blocker that is \"sleeping\" with an open transaction is usually a forgotten transaction in an application or an SSMS window.",
		Sources: []Source{
			learn("Understand and resolve SQL Server blocking problems", "https://learn.microsoft.com/en-us/troubleshoot/sql/database-engine/performance/understand-resolve-blocking",
				"blocking is normal and usually brief; it is a problem when one session holds its locks for a long time or never releases them"),
			ours("5 and 30 seconds are the triage's lines: longer than a user waits without noticing, and longer than most application time-outs."),
		},
	},
	{
		ID: "ACT02", Card: CardPerformance, Owner: OwnerVendor,
		Title:     "Transactions left open",
		Question:  "Which transactions are left open?",
		ThenCheck: "Re-run: ACT02 gone.",
		Rule:      fmt.Sprintf("No transaction should be left open. One finding for each transaction open %d minutes or more in this database, and one for the idle sessions elsewhere on the server with a transaction open that long: Medium, High from %d minutes.", Act02Minutes, Act02HighMinutes),
		Why:       "An open transaction keeps its locks, which blocks other users, and stops the log from being emptied so it keeps growing.",
		Sources: []Source{
			learn("Understand and resolve SQL Server blocking problems", "https://learn.microsoft.com/en-us/troubleshoot/sql/database-engine/performance/understand-resolve-blocking",
				"a sleeping session with an open transaction keeps its locks until the transaction ends or the session is killed; SQL Server does not roll it back by itself"),
			published("sp_Blitz (Brent Ozar Unlimited, First Responder Kit, MIT), check 215",
				"the check the health check scan kakapo grew from names as the model for the idle sessions with an open transaction"),
			ours(fmt.Sprintf("%d and %d minutes are the triage's lines: no screen or integration needs a transaction open that long.", Act02Minutes, Act02HighMinutes)),
		},
	},
	{
		ID: "WRK01", Card: CardPerformance, Owner: OwnerUs,
		Title:     "Top wait types",
		Question:  "What does the server wait on most?",
		ThenCheck: "Re-run after a business day: the top wait's share is lower.",
		Rule:      "What queries wait for most says where the time goes. The top 5 waits since the restart are always listed, each in its group: High when waits for a worker thread reach 1% or waits for memory 10% of all waiting, Medium when a named group reaches 25%, otherwise for information. A wait that is small against the uptime (under 10% of it) is for information whatever its share.",
		Why:       "Whatever queries wait for most is where the time goes. The top waits since the restart say whether the server is short of CPU, memory or disk, or whether sessions wait for each other.",
		Sources: []Source{
			learn("sys.dm_os_wait_stats (Transact-SQL)", "https://learn.microsoft.com/en-us/sql/relational-databases/system-dynamic-management-views/sys-dm-os-wait-stats-transact-sql",
				"the time tasks have waited, by wait type, since the restart"),
			ours("The groups, their shares and the floor against uptime are the scan's: shares always add up to 100%, so a share only counts on a server that waited a real part of its uptime."),
		},
	},
	{
		ID: "WRK02", Card: CardPerformance, Owner: OwnerClientIT,
		Title:     "CPU pressure (signal waits)",
		Question:  "Is the server short of CPU?",
		ThenCheck: "Re-run after a business day: signal wait share in WRK02 lower.",
		Rule:      "Queries should not queue for a CPU. The check speaks up (Medium) when signal waits are 25% or more of all waiting since the restart.",
		Why:       "Signal wait is time a query was ready to run but had no free CPU. A high share means the server is short of CPU.",
		Sources: []Source{
			learn("sys.dm_os_wait_stats (Transact-SQL)", "https://learn.microsoft.com/en-us/sql/relational-databases/system-dynamic-management-views/sys-dm-os-wait-stats-transact-sql",
				"signal wait time is the time between a waiting thread being signalled and it starting to run, which is time spent waiting for a CPU"),
			ours("25% is the scan's line: a quarter of all waiting spent ready to run with no processor free."),
		},
	},
	{
		ID: "WRK03", Card: CardPerformance, Owner: OwnerUs,
		Title:     "Missing index suggestions",
		Question:  "Which missing indexes would help most?",
		ThenCheck: "Never create a suggested index as it is: check the table's existing indexes first.",
		Rule:      "SQL Server's own index suggestions are worth a look when they are strong. The top 5 suggestions for this database with an estimated impact of 50% or more and a score of 100,000 or more: Low, Medium from a score of 1,000,000.",
		Why:       "Queries that would use this index are scanning more data than they need, which costs CPU, memory and disk reads.",
		Sources: []Source{
			learn("Tune nonclustered indexes with missing index suggestions", "https://learn.microsoft.com/en-us/sql/relational-databases/indexes/tune-nonclustered-missing-index-suggestions",
				"the suggestions are estimates that are never tested, give no key order and repeat as near-copies; they are not to be created exactly as suggested, and every index adds space and write cost"),
			ours("The score (the suggestion's cost, impact and uses multiplied) and its lines are the scan's: only a suggestion many queries would use, by a lot, is raised, and never without a review."),
		},
	},
	{
		ID: "WRK05", Card: CardPerformance, Owner: OwnerUs,
		Title:     "Poison waits since restart",
		Question:  "Have any poison waits occurred since restart?",
		ThenCheck: "Re-run after a business day: no new poison wait seconds in WRK05.",
		Rule:      fmt.Sprintf("Some waits should hardly ever appear: no free worker thread, no memory to run or to compile a query. One finding for each such wait with 5 seconds or more since the restart: High when waits for a worker thread or for a memory grant reach %d seconds a day, Medium otherwise, and Low for waits to compile under that.", wrk05HighMsPerDay/1000),
		Why:       "Poison waits are waits a healthy server hardly ever shows: no free worker thread, or no memory to run or compile a query. Even a few seconds of them mean users were stuck.",
		Sources: []Source{
			learn("sys.dm_os_wait_stats (Transact-SQL)", "https://learn.microsoft.com/en-us/sql/relational-databases/system-dynamic-management-views/sys-dm-os-wait-stats-transact-sql",
				"THREADPOOL is a task waiting for a worker thread, most often because batches run too long"),
			published("sp_Blitz (Brent Ozar Unlimited, First Responder Kit, MIT), check 107",
				"the check the health check scan kakapo grew from names as the model for this one: the poison waits"),
			ours(fmt.Sprintf("5 seconds in all and %d seconds a day are kakapo's own lines (docs/phase3e-contract.md): the waits are counted since the restart, so they are held against the days the server has been up.", wrk05HighMsPerDay/1000)),
		},
	},
	{
		ID: "WRK06", Card: CardPerformance, Owner: OwnerUs,
		Title:     "Deadlocks",
		Question:  "How often does the server deadlock?",
		ThenCheck: "Re-run after 7 days: deadlocks per day in WRK06 lower.",
		Rule:      "Deadlocks should be rare. From SQL Server's counter since the restart: High from 10 a day, Medium from 1 a day, otherwise for information.",
		Why:       deadlockWhy,
		Sources: []Source{
			learn("Deadlocks guide", "https://learn.microsoft.com/en-us/sql/relational-databases/sql-server-deadlocks-guide",
				"in a deadlock two tasks each hold a lock the other needs; SQL Server picks a victim, rolls its transaction back and returns error 1205"),
			published("sp_Blitz (Brent Ozar Unlimited, First Responder Kit, MIT), check 124",
				"the check the health check scan kakapo grew from names as the model for this one"),
			ours("1 and 10 a day are the scan's lines: an application can retry the odd deadlock, not one every working hour."),
		},
	},
	{
		ID: "WRK08", Card: CardPerformance, Owner: OwnerClientIT,
		Title:     "CPU over the last four hours",
		Question:  "Who used the CPU: SQL Server or something else on the box?",
		ThenCheck: "Re-run after a business day: other processes under 25% in WRK08.",
		Rule:      "The server's processors should not be busy for hours. From the last four hours of SQL Server's own CPU samples: Medium when other programs averaged 25% or more of the CPU, and Medium when SQL Server averaged 80% or more. Both can fire. Not run with fewer than 5 samples.",
		Why:       "The server's processors are shared by everything that runs on it. When they stay busy for hours, whether from SQL Server or from another program, every query waits its turn and the whole application slows down.",
		Sources: []Source{
			learn("Troubleshoot high CPU usage issues in SQL Server", "https://learn.microsoft.com/en-us/troubleshoot/sql/database-engine/performance/troubleshoot-high-cpu-usage-issues",
				"when SQL Server itself keeps the CPU high the usual causes are scans from out-of-date statistics, missing indexes and poor queries; when another process does, the cause lies outside SQL Server"),
			ours("25% for other programs and 80% for SQL Server over four hours are kakapo's own lines: an average that high leaves no room for a peak."),
		},
	},
	{
		ID: "SRV04", Card: CardPerformance, Owner: OwnerUs,
		Title:     "Which databases use the server",
		Question:  "Is this database the busy one on the server?",
		ThenCheck: "Context: if another database is busier, choose that database and check it too.",
		Rule:      "Always shown, for information: how this database's share of the server's query CPU compares with the others'. Low when another database used 25% or more of it.",
		Why:       "Not every slowness comes from this database. Other systems on the same server compete for the same CPU, memory and disk.",
		Sources: []Source{
			ours("A fact for context, not a fault: it tells the reader whether slowness may come from another system on the same server before they tune this one."),
		},
	},
	{
		ID: "SRV07", Card: CardPerformance, Owner: OwnerVendor,
		Title:     "Plans compiled per batch",
		Question:  "Does the server compile a plan for too many batches?",
		ThenCheck: "Re-run after a day: compile share in SRV07 lower once the code uses parameters.",
		Rule:      "SQL Server should reuse its plans. The check speaks up when, over 100,000 batches or more since the restart, 10% or more of them compiled a new plan: Low, Medium from 25%.",
		Why:       "Compiling a plan costs CPU before the query even starts. Code that builds SQL with the values typed in compiles for every value; SQL Server should reuse one plan per query shape.",
		Sources: []Source{
			learn("SQL Server, SQL Statistics object", "https://learn.microsoft.com/en-us/sql/relational-databases/performance-monitor/sql-server-sql-statistics-object",
				"the counters read: batches received and plans compiled each second; compilations should settle once activity is stable"),
			published("sp_BlitzFirst (Brent Ozar Unlimited, First Responder Kit, MIT), check 15",
				"the check the health check scan kakapo grew from names as the model for this one"),
			ours("10% and 25% of batches are the scan's lines; Microsoft's page gives no ratio."),
		},
	},
	{
		ID: "QRY01", Card: CardPerformance, Owner: OwnerUs,
		Title:     "Costliest queries",
		Question:  "Which queries in this database cost the most, and why?",
		ThenCheck: "Re-run after a business day: the query's share is lower",
		Rule:      "A few queries usually carry most of the load. The top queries of this database by CPU are always listed, from Query Store when it is on and from the plan cache when not: Low when a query's cost varies with its input, its plan has a warning, it spills to TempDB, it holds an oversized memory grant, it gets a new plan nearly every run, it waits more than it works or it arrives as 50 or more statements; otherwise for information.",
		Why:       "A handful of queries usually cause most of the load. Many page reads per run means the query reads far more data than it returns.",
		Sources: []Source{
			learn("Monitor performance by using the Query Store", "https://learn.microsoft.com/en-us/sql/relational-databases/performance/monitoring-performance-by-using-the-query-store",
				"Query Store keeps the history of queries, their plans and their run-time figures, in windows of time"),
			published("sp_BlitzCache (Brent Ozar Unlimited, First Responder Kit, MIT)",
				"the script the triage names as the model for its warnings on a costly query"),
			published("DarlingData sp_QuickieStore (Erik Darling, MIT)",
				"how the costliest queries are read from Query Store"),
			ours("Which warnings make a query Low are kakapo's own rules (docs/phase3e-contract.md and docs/phase3f-contract.md)."),
		},
	},
	{
		ID: "DLK01", Card: CardPerformance, Owner: OwnerUs,
		Title:     "Deadlock report",
		Question:  "Which procedures deadlock with each other?",
		ThenCheck: "Re-run after a week: fewer deadlocks for the top pair",
		Rule:      fmt.Sprintf("Run on request: the deadlocks SQL Server kept in its system_health session, grouped by the two procedures or statements that met. One finding for each pair: Medium from %d in the days read, High from %d, otherwise for information.", dlk01Medium, dlk01High),
		Why:       deadlockWhy,
		Sources: []Source{
			learn("Deadlocks guide", "https://learn.microsoft.com/en-us/sql/relational-databases/sql-server-deadlocks-guide",
				"the system_health session keeps each deadlock's report (xml_deadlock_report) by default; the victim's transaction is rolled back with error 1205"),
			ours(fmt.Sprintf("%d and %d for one pair are kakapo's own lines (docs/phase3e-contract.md): the same two pieces of code meeting again and again is a design fault, not chance.", dlk01Medium, dlk01High)),
		},
	},
	{
		ID: "BLK01", Card: CardPerformance, Owner: OwnerUs,
		Title:     "Blocking history",
		Question:  "What blocked users this week, and how often?",
		ThenCheck: "Re-run after a week: fewer occurrences for the top blocker",
		Rule:      fmt.Sprintf("Run on request: the blocking SQL Server recorded over the last days, by the session at the head of each chain. One finding for each head: Medium from %d occurrences, High from %d, from a wait of %d seconds or from %d sessions blocked at once; otherwise for information.", blk01MediumOccurrences, blk01HighOccurrences, blk01HighWaitSec, blk01HighAtOnce),
		Why:       wrk01Why[waitLOCK],
		Sources: []Source{
			learn("Understand and resolve SQL Server blocking problems", "https://learn.microsoft.com/en-us/troubleshoot/sql/database-engine/performance/understand-resolve-blocking",
				"blocking is by design and usually brief; it is a problem when a session holds its locks for a long time"),
			learn("Server configuration: blocked process threshold", "https://learn.microsoft.com/en-us/sql/database-engine/configure-windows/blocked-process-threshold-server-configuration-option",
				"SQL Server writes a blocked process report once a task has been blocked for the set number of seconds, and none unless that is set"),
			published("DarlingData sp_HumanEventsBlockViewer (Erik Darling, MIT)",
				"how the blocked process reports are read into chains with a head"),
			ours(fmt.Sprintf("The lines are kakapo's own (docs/phase5d-contract.md): %d occurrences is a pattern, %d or a wait of %d seconds is users stuck.", blk01MediumOccurrences, blk01HighOccurrences, blk01HighWaitSec)),
		},
	},
}
