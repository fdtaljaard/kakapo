# Case study: a manual troubleshooting session over slow views

A troubleshooting conversation (a Claude chat, 2026-12-09) that started from a kakapo query hand-over, set
against what kakapo already does. The purpose is to improve kakapo: the session was almost all manual work,
and kakapo should assist in sessions of this kind. The client's SQL is kept only where it shows what kakapo
should have said or done. Section 3 says what has been built since. Names are anonymised: the server is SQL01, the
monitored database is ClientDB and the ERP company database on the same server is ErpDB. The views are called
by what they do (the item view, the progress view).

## 1. The session in short

- **Symptom.** kakapo's query page showed one statement that looks up one row in a view: 1,005,152 runs in 7
  days, 2.2 s a run, one stable plan. The hand-over said "the plan is stable, so the cost is in the query
  itself or its indexes". It did not say why. Later the question widened to "what happened yesterday":
  orders had waited up to 2 hours to post.
- **How manual it was.**
  - About 40 rounds of "run this statement, paste the result back".
  - Eight kinds of reads, all typed and run by hand (the list is section 2).
  - Two SQL files built by hand: a record of every suggested change, and a staged script (baseline, test
    copy, compare, apply, rollback).
  - The user said "I am lost" three times. One instruction per message fixed that.
  - The first answer was wrong five times. Each time a measurement corrected it.
- **What was found.** Two views were slow because of the shape of their SQL, not the amount of data: a
  filter on a computed column, a join that spills to tempdb, and a lookup per row with no index that can
  serve it (the one extra index was filtered). Measured on test copies with identical data: one lookup from
  8,670 pages and 2,525 ms to 1,037 pages and 17 ms; the other view from 4.14 M pages to 62,800.
- **Outcome.** Both rewritten views were applied to production by hand on 2026-12-09. Their effect in
  production is not measured yet. The cause of the delayed orders is **not proven**: what held the locks
  was never found.
- **What the session missed.** kakapo's blocking history (5d) was never opened, and nobody asked whether
  kakapo's event session (5e) was installed on SQL01. The chat said a blocked-process report "would catch it
  next time"; that is what 5e installs.

## 2. Each manual step against kakapo

| Manual step in the session | kakapo today |
|---|---|
| Runs, time, CPU and pages per run over 7 days; one stable plan | **Covered** by the query page and its hand-over (`QueryHandover`). |
| Runs a day ("one every 79 seconds") | **Covered** by QRY01 on the Performance card ("About N runs a day (one every N s)"). |
| Read the parameter's type against the column's | **Partly.** The query page shows the compiled parameters. A warning is raised only when the plan carries a seek-plan conversion warning (`PlanWarnings`). |
| See that the filter is on an expression, so no index seek | **Not covered.** `PlanWarnings` looks for conversion, cross join, key lookup, scalar function, table variable, optimizer time-out and missing index. Nothing says "the filter is on a computed column of a view". |
| Get the view's definition | **Not covered** for a view. The query page shows a procedure's statements; no read of a view's text was found. |
| List the tables behind the view, in another database | **Wrong, by a rule meant for something else.** When every table in the plan names one other database, `qPlanDatabase` takes the plan for a restored copy and `ShowplanTables` returns the tables as this database's (`TestShowplanTablesRestoredCopy` shows the rule). The statistics read then looks for ErpDB's tables in ClientDB. Not tried against a live cross-database view. |
| List every index on those tables, with its filter | **Partly.** The query page lists the indexes the plan used and scanned. `filter_definition` is read for the Indexes page only. |
| Find what uses the view | **Partly.** "What changed?" reads dependencies for objects modified in the last 8 days, and the disable-index guard reads module text. There is no "used by" for a chosen object. |
| Find the tempdb spill (most of the pages of one lookup) | **Partly.** QRY01 says "It spills to TempDB (about N MB per run)". The query page works out tempdb per run (`TempdbMBPerRun`) but no screen or sentence shows it. |
| Read "Other Disk IO" waits as the spill | **Partly.** The category is shown, worded as "backups, file growth". Spills to tempdb are not named. |
| Per hour: runs, CPU, time, pages | **Covered** by the query page's 7-day hourly history. |
| Per hour: aborted runs | **Partly.** The tuning report and the Performance card count failures. The query page's hourly history does not carry them. |
| Per hour: lock waits | **Not covered.** The query page has Query Store's waits as 7-day totals for each category. |
| Place the restart in the day | **Partly.** kakapo knows the start time and uses it for its clocks. It is not shown against a day's timeline. |
| Find who held the locks | **Covered, not used.** Blocking history (5d, BLK01) reads system_health; the event session helper (5e) records blocked-process reports from 5 seconds. Neither was tried. |
| Measure pages, CPU and time per table, before and after | **Not covered.** kakapo never runs the user's statement. |
| Prove a rewrite returns the same data | **Not covered.** |
| Change a view with a saved rollback | **Not covered, by scope.** SCOPE section 3, item 9: procedure, view and index changes stay outside the app. |
| After the change by hand: did it help in production | **Partly.** The query page compares the plan in use with the runs before it began (`qQueryVerdict`), so the new plan should get a before/after by itself. Its events are new plans, statistics updates and kakapo's own changes: "the view was altered at 14:10" is not one of them. A change can be recorded by hand on the tuning report. This case is the first real test of that path. |
| One instruction at a time, and a record of what is known | **Not covered.** The agent of 5y has skills but no access to SQL Server. |
| Review the application's loop over items | **Not covered, and should not be.** kakapo can only show its result: one statement, a very large run count, a flat time per run. |

## 3. What to add, ranked by value to a non-SQL user

Built (2026-12-09): the three small parts of 2 (`qOtherDatabaseTables`, `qSeenEvents` and the TempDB line of
`qExplainLines` in `internal/domain`; tests in `query_views_test.go`). Tried live through the service on a
scratch view over another database: the sentence named that database's tables, the "not found" rows were
gone, and the view's create, alter and drop came back as events from the change log (first read 1.1 s with
the harvest, the next 0.15 s). The TempDB line is proven by its test only. The fold and the "filter on a computed value" sentence of 2 are open, as are 1, 3, 4 and 5.

Known limits of what was built:

- Two alters of one object by one person in one hour are one change row, at the last alter. When the last
  one falls after the new plan began, the row is still an event but not under the verdict's "What changed".
- An object named only in a comment or a string of the statement counts as used. A bare name after a comma
  (`FROM a, b`) does not.
- A restored copy whose old plans name two other databases gets the "another database" sentence for them.
- Altering a view changes the query hash of the statements over it. Query Store keeps the one query with
  all its plans and history, so the page under the new hash shows the before and after; the page under the
  old hash says nothing is known. Seen live: open the query from the list again after a view change.
- The "Force this plan" buttons still show on plans from before a view was altered, though a plan of the
  old view may not fit the new one. "What to do" names the altered object and says so.
- The verdict compares whole hours. A change shows its before and after once the query has run in an hour
  before the change and in the hour of the change or later.

Seen on screen (2026-12-09, local build): the verdict with the view's alter under "What changed" just before
the new plan, the "changed" marks on the chart, and the "another database" sentence.

Suggested build order: the rest of 2, then 4, then 1. Items 1 and 3 are already named in
`docs/architecture-review.md` (items 3, 4 and 7); this session is the evidence for them.

### 1. kakapo runs the reads itself (large)

- **What the user sees.** No more "run this and paste the result". The user asks a question on a query or an
  object; kakapo runs each read, shows the statement and the answer, and says the one next step. Every read
  is in the case file.
- **Where.** `collect.ReadOnlyQuery` with its validator in `domain`, and the agent's tool set, as the
  architecture review describes them. Phase 5y left both out.
- **Size.** Large. The validator is the security boundary.
- **On the machine?** No.

### 2. The query page says why a query over a view is slow (medium; three parts small)

- **What the user sees.** Under the first sentences: *"This query reads a view. The view filters on a
  computed value, so SQL Server reads the whole table each time."* *"Each run writes about 40 MB to TempDB."*
  *"The index IX_... on Transaction is filtered (Type = 'PICK') and cannot serve this lookup."* A fold with
  the view's text, the tables behind it (other databases named as such), every index with key columns and
  filter, row counts, and what uses the view.
- **Where.** The query page (`QueryFacts`, `qExplainLines`). Small parts:
  - one explain line and one hand-over line from `TempdbMBPerRun`, and "spills to TempDB" added to the words
    for "Other Disk IO";
  - the restored-copy rule: a plan that names one other database is a restored copy only when its tables
    are found in this database. When none is found they are the other database's: one sentence names them,
    no "not found" rows, no index offered there. (A database of that name existing on the server does not
    tell the two apart: a test copy restored beside its source has both.) Reading the other database's
    sizes and indexes from this page is not built;
  - one more kind of event on the page: *"View ... altered by ... (SSMS)"*, from the changes seen on the
    server that the change log already harvests (5f), for an object the query's text names, its own
    procedure, a table its plans read or an index of one. The page harvests first, so a change made a
    minute ago is there. It needs the default trace to be on.
- **Size.** Medium for the fold and the expression sentence. Small for the three parts above.
- **On the machine?** No.

### 3. Compare two versions of a view (large, and a scope decision)

- **What the user sees.** *"The test copy returns the same 120,674 rows. One lookup: 1,037 pages and 17 ms,
  was 8,670 pages and 2,525 ms."* A table by table comparison, then Apply with the original definition saved
  as the rollback, and a before/after block to hand over.
- **Where.** A new fix kind, `proposed-change`, as architecture review item 4 describes it, with a compare
  step in front: test copy, row counts, `EXCEPT` both ways, a duplicate count per key, and the measured
  pages, CPU and time of both.
- **Size.** Large. It changes SCOPE section 3, item 9, and it is the first time kakapo would run a
  statement the user or the AI wrote.
- **On the machine?** No.

### 4. An incident window: "what happened between 10:00 and 15:00 yesterday" (medium)

- **What the user sees.** For a chosen window, hour by hour: the statements that ran slower or were
  aborted, lock waits per statement, the restart with its time, and the blocking history for the same
  hours. First sentence: *"Between 10:00 and 13:00 one statement waited on locks three times and was
  aborted twice. SQL Server restarted at 13:33."*
- **Where.** The tuning report already takes `?days`, `?hours` and reads failures. Add aborted runs and
  waits per hour from Query Store (`sys.query_store_wait_stats` by interval), which survive a restart, and
  put the start time and BLK01's rows on the same page.
- **Size.** Medium: two reads and one page layout.
- **On the machine?** No.

### 5. An investigation record (small to medium, best after 1)

- **What the user sees.** One short list per investigation: measured, suspected, ruled out, and the one
  next step. It can be copied as a hand-over.
- **Where.** The case file, written by the agent or by hand. Skills (5y) hold the method: baseline first,
  one change at a time, same-data proof, rollback saved.
- **Size.** Small as a note on a query or a finding. Medium when the agent keeps it.
- **On the machine?** No.

### Left out on purpose

- **Reviewing application code.** kakapo sees the result in Query Store and should say so plainly; the code
  is the developer's.
- **Runs a day.** QRY01 already says it.
- **A new way to catch blockers.** 5d and 5e exist, and the blocking history and the row versioning
  decision already point to the event session. The query page does not: a statement with lock waits could
  carry the same sentence and a link to the blocking history. That is one line, part of item 2.
- **A general T-SQL lint.** A rule ships only with a cost kakapo can show. The expression filter, the
  filtered index and the spill in item 2 are the three this session can prove.
