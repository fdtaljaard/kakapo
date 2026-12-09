# kakapo: scope

Scope and stack agreed 2026-11-03; vision and rules added 2026-11-04. The product is **kakapo** (UI, exe, data
file, log); the Go module and `cmd/sqlmonitor` keep the working name `sqlmonitor`.

This document says what kakapo is for, what is in and out, and the decisions taken. What is built and what is
next is in [ROADMAP.md](ROADMAP.md), which took over this document's status line and phases table on
2026-12-09. How the code is built and how to add to it is in [ARCHITECTURE.md](ARCHITECTURE.md). How the screens
look and read is in `../DESIGN.md` and `../PRODUCT.md`.

## 1. One line

A portable desktop app that connects to a client's Microsoft SQL Server, shows what is wrong and why in plain
words, lets you act on it from the same place, and keeps everything it reads and changes in one DuckDB **case
file** beside the exe.

(Reworded 2026-12-09, when Share moved out of version 1. The first wording ended: "and lets you read, share and
re-open that case file anywhere, with or without the server".)

## 1a. Vision and grounding rules (2026-11-04)

Where kakapo is going, and the five rules every design decision and every agent brief is checked against.
Written after phases 0 to 4f, before the architecture review (`docs/architecture-review.md`).

**What it is for.** One technical consultant per client, one portable exe, one database at a time: see what is
wrong, understand why in plain words, and act from the same place. The user may not be a SQL specialist.

**Rule 1: simplify complexity, in the product and in the code.** The product shows a sentence first and the
numbers second; a screen that needs a DBA to read it has drifted. The code follows the same rule: a small number
of plain parts (collect reads, domain judges, service wires, store keeps, the UI shows), one way to add a check,
one way to add a fix, one way to add a page. Clever means fewer moving parts doing more, never more parts.

**Rule 2: every recommendation is backed by a fact and a source.** kakapo gives advice. Each check has a rule
with its thresholds, a why, a do-this, a then-check and the sources it rests on (Microsoft's documentation, the
original toolkit, the practitioners named in `THIRD_PARTY_NOTICES.md`). That knowledge is one body, kept in one
place, used by the app's texts, by the hand-over blocks, and by any AI that works inside kakapo. A number without
a source is a guess and does not ship.

**Rule 3: AI is part of the application, with the human in the loop.** Whatever the user is looking at, an AI
must be able to see the same thing and reason about it: the page's findings, the facts behind them, the case
file's history. It must be able to read the live database on the user's behalf (read-only, bounded, logged),
because many actions can only be decided after an investigation, not before. When an investigation ends in a
change, the AI builds the change and hands it to the fix pattern of section 3 item 9: preview, the human
confirms, apply, read back, log. The AI never applies anything itself. The same knowledge of rule 2 is what an
AI agent or an agent skill works from, so the knowledge base and the AI's reference are one and the same thing.

**Rule 4: kakapo is a generic product.** Built by Granite, for any SQL Server. Nothing a user reads names
Granite, its products, its tables or its scripts: a check that only makes sense for one application (IDX10's
log tables as built) is made generic or removed, defaults are neutral ("Database support", not "Granite
support"), fixtures and examples use neutral names. The toolkit the checks came from stays named in section 2
and in the notices as provenance, nowhere else.

**Rule 5: options with defaults.** Whatever could reasonably differ between sites is an option of the fix; every
option has a default that works unseen; a preview shows up front only the options that change the decision
and keeps the rest under "More options" (agreed 2026-11-04 on the archiving design).

**What this rules out.** A console for experts (grids first, sentences never); advice without a source; an AI
that can change a server without a human click; a second copy of the knowledge for the AI; a service, a central
store, or a team product (the scope of section 3 stands).

## 2. Where it comes from

| Source | What we take |
|---|---|
| `../research/granite-sql` (ours) | The checks themselves. `01-QuickScan.sql` (55 server checks), `PerformanceTriage.sql` (database checks), `TuningReport.sql` (Query Store hour by hour), `InvestigateProcedure.sql`, `Checks.csv` (the catalogue with owner and action), the finding model and report layout in `DESIGN.md`, `known.csv` and `changes.csv`. These are plain T-SQL that return result sets, so the app runs them as they are. |
| Erik Darling's Performance Monitor **Lite** ([page](https://erikdarling.com/free-sql-server-performance-monitoring/), source under `References/PerformanceMonitor-main`) | The shape: one portable executable, nothing installed on the server, `VIEW SERVER STATE` only, DuckDB locally, collectors that sample DMVs on a timer and store deltas. We do not copy its 24/7 collection, alerting, PostgreSQL, plan viewer or MCP server. |
| First Responder Kit, sp_QuickieStore | Reference for new checks only, as `DESIGN.md` already says. Not shipped. |

What we add that neither has: the **case file** as the unit of work and sharing, and the finding model
(Do this, When, Then check, Owner) as the centre of the UI instead of raw grids.

## 3. Scope of version 1

**In**

1. **Connect**: add a server (Windows auth or SQL login, optional encryption), test, remember it. Passwords in Windows Credential Manager, never in the case file.
2. **Health check and triage**: run the existing scripts against the server or one database, land every result set in DuckDB, show findings as cards ranked the toolkit's way (Start here, For the client's IT, everything else by category, Accepted, What was checked, glossary). Same words as the HTML reports today.
3. **Live sample** ("why is it slow right now"): the `SqlLiveCheck` from `DESIGN.md` section 5.3, run as timed collectors for a chosen duration (default 30 seconds, up to an hour while you are on a call): waits, blocking chain, CPU, file latency, tempdb, top queries by delta. Stored as time series in the case file.
4. **Tuning report**: Query Store hour by hour with the change log, the before and after comparison, as the current dashboard does, drawn from the case file.
5. **Investigate a procedure**: statement-level cost for one procedure, plan XML stored (open in SSMS; no plan viewer in v1).
6. **Case file**: one DuckDB file per client/server. Every run appends with a timestamp, so a case holds history (the triage from last month next to today's). `known.csv` and `changes.csv` live inside it as tables, editable in the app.
7. **Share** (moved out of version 1 on 2026-12-09; see Out below and section 8. The item keeps its number and its text, which is what Share means when it is built): zip the case file and send it. Anyone with the app opens it **offline** and sees exactly what you saw. Also export a standalone HTML report (today's format) for people without the app, and CSV from any grid. A "hide query text" option for client data.
8. **AI-ready by construction**: because the case is DuckDB, Claude Code can query it directly with the DuckDB CLI. No MCP server needed in v1.
9. **Reads freely, writes only through a named fix.** Checks and samples never change anything. The app changes a
   server setting only through a **fix**: a setting with a target value, a current value read from the server, the
   exact statement it will run, shown as a preview, confirmed by the user, executed, read back to prove it took, and
   recorded in the `change` table in DuckDB (the change log the tuning report uses). The first fix is Query Store
   (section 3a). The other Apply-DoNow settings (max server memory, cost threshold, optimize for ad hoc, statistics)
   follow the same pattern. Procedure, view and index changes stay outside the app (`fixes/TEMPLATE.sql`).
   A fix may also **create** something on the server (an Agent alert, a job, an Extended Events session, a helper
   procedure) when that is the best way to get what a card needs, under the same preview, confirm, verify, log
   rules, and with a matching remove fix. "Portable" (section 4) is about the machine that runs kakapo, never a
   limit on what kakapo may do to the monitored server with the user's say-so. Every card works with reads alone;
   what a server refuses to have installed costs it only the features that need it (clarified 2026-11-03).
10. **Every finding ends in a button** (added 2026-11-03). The consultant using kakapo is the database's admin and
    may not be a SQL specialist, so a finding ends in one of three ways, never in a description alone:
    - **Apply**: a fix through item 9, with inputs where there is a choice (a schedule time, a memory value).
    - **Investigate**: the next read, inside the app, from the finding itself: a costly query opens its statements,
      plan warnings, parameters and its history over the last days; a blocking finding opens the chain now and
      watches it for 30 seconds; a tempdb finding shows who fills it; a failed job shows its history and error
      text; a backup finding shows the restore chain. Every investigation step ends in Apply, Copy or another
      Investigate. The live sample, "investigate a procedure" and the tuning report (items 3 to 5) are the big
      ones; the on-request reads (CHECKDB room, deadlocks) are the first built.
    - **Copy**: the finding, why, do this and evidence as one block ready for whoever owns it (the infrastructure
      team, the vendor, a DBA). Every fix preview also offers its statement to copy and run by hand.
    A finding that only describes is a gap to close, not a design choice; the toolkit's "never a fix" rules
    (index creation, kill a session) become fixes behind the triage's guards and a preview.

### 3a. Database setup: the Query Store fix

When a server is added, or whenever its card is opened, the app lists the user databases and shows for each one
whether it is set up for monitoring. Query Store is the first and most important setting, because the tuning
report and most of the triage depend on it.

**Target** (agreed 2026-11-03, matching `Apply-DoNow.sql` where it overlaps):

| Setting | Target | Why |
|---|---|---|
| OPERATION_MODE | READ_WRITE | |
| QUERY_CAPTURE_MODE | AUTO | Application databases run much single-use dynamic SQL; ALL floods the store. |
| MAX_STORAGE_SIZE_MB | 2048 | Lives in the PRIMARY filegroup, so it adds to the database and its backups. |
| SIZE_BASED_CLEANUP_MODE | AUTO | Cleans at 90% to 80%; stops the store going read-only. |
| INTERVAL_LENGTH_MINUTES | 15 | Four points per hour for the tuning report. Four times the runtime rows of the default 60; the reason for 2 GB. |
| STALE_QUERY_THRESHOLD_DAYS | 30 | One month-end. |
| DATA_FLUSH_INTERVAL_SECONDS | 900 | Default. |
| MAX_PLANS_PER_QUERY | 200 | Default. |
| WAIT_STATS_CAPTURE_MODE | ON | SQL Server 2017+. The clause does not exist on 2016 and must be left out. |

**Rules for the fix:**

1. Read everything first: `sys.database_query_store_options` (all columns above plus `readonly_reason`,
   `flush_interval_seconds`, `size_based_cleanup_mode_desc`, `max_plans_per_query`), the engine version, and whether
   the database is a readable secondary (`sys.dm_hadr_database_replica_states` or `DATABASEPROPERTYEX(...,
   'Updateability')`). Store the snapshot in DuckDB with a timestamp; history is kept.
2. Build the statement per version (no wait-stats clause below 14) and **only for the settings that differ**:
   `SET QUERY_STORE = ON (...)` when off, `SET QUERY_STORE (...)` with the drifted settings when on. Never a blind
   full re-enable.
3. The preview says what will happen in plain words, including: changing `INTERVAL_LENGTH_MINUTES` clears the
   runtime statistics collected so far; the store can grow to 2 GB inside the database.
4. On a secondary replica the card says "set on the primary" and offers no button. On SQL Server 2016 and 2017 the
   card shows the build next to the state, because early cumulative updates had Query Store bugs (INS01 covers the
   "old build" finding itself).
5. After the statement runs, read the options again and show `actual_state_desc` next to `desired_state_desc`.
   Decode `readonly_reason` into words (8: secondary replica; 65536: storage full; others: database state).
6. Write a `change` row: server, database, when, object (`Query Store`), type `SETTING`, description, the statement,
   the rollback statement (the previous values as a `SET QUERY_STORE (...)`), and the read-back result.

**The card** shows, per database, one line: `Query Store: On, 23% full, 15-min intervals, 30 days` with a green tick
when every setting matches, or the drift in amber with an **Apply recommended settings** button that opens the
preview. `Off` is red. The card is designed for "a setting with a target, a current value and a fix", so the next
settings reuse it.

### 3b. Backups: the backup schedule fix (added 2026-11-03; built the same day, `docs/phase3g-contract.md`)

When the Backups card finds no backup schedule (BAK01 no full backup, BAK02 no log backup, or no enabled Agent
job that backs this database up), the card offers **Create a backup schedule** as a fix, under the rules of
item 9: preview, confirm, apply, verify, log, with a remove fix. What it creates:

| Piece | Default | Why |
|---|---|---|
| Full backup job | Daily 22:00, `BACKUP DATABASE ... WITH COMPRESSION, CHECKSUM, INIT`, one file per day named `{db}_FULL_{yyyyMMdd_HHmm}.bak` | Compression halves the file; CHECKSUM makes BAK04 meaningful. |
| Log backup job | Every 15 minutes in FULL or BULK_LOGGED recovery; not created in SIMPLE (DBC08 decides that first) | Closes BAK05's data-loss window to 15 minutes. |
| Retention | Delete files older than 7 days from the folder, in the job's last step | The scan's BAK01 window. |
| Folder | Typed by the user in the preview, checked with `xp_dirtree` before apply, never the data drive when another is visible | The one decision only the site can make. |
| Verify | `RESTORE VERIFYONLY` as the full job's second step | Proves the file, not just the write. |

Decisions to make before building:

- **Ola Hallengren or native.** When `dbo.DatabaseBackup` exists (any database), the jobs call it with
  `@Compress = 'Y', @Verify = 'Y', @CheckSum = 'Y', @CleanupTime = 168`. When it does not, the fix either installs
  Ola's `DatabaseBackup` and `CommandExecute` (MIT, versioned, under the installed-helpers rule) or writes plain
  `BACKUP` steps. Preference: install Ola, because most sites that have a DBA already have it and the
  consultant knows its options; plain `BACKUP` only when the site refuses installs.
- **Express** has no Agent. The fix then writes a `.sql` file and a Windows Task Scheduler command for the
  consultant to run on the server, and the card says so; kakapo cannot create the schedule itself there.
- **Operator**: when MNT07 found one, the jobs notify it on failure; otherwise the preview says no one will be told.
- **Scope**: one database per fix, as every fix. A later "all user databases" option can reuse the same jobs.

The preview shows the two job definitions in words and the exact `sp_add_job`/`sp_add_jobschedule` statements;
the read-back checks the jobs exist, are enabled and have a next run time; the change row records the job names
so the remove fix can delete exactly those. Owner Client IT on the card, as BAK01 is; BAK02 is ours while kakapo can apply a fix for it (`docs/phase3g-contract.md`, revision 3).

**Out (for now)**

- 24/7 collection, a service, alerts, email, webhooks.
- PostgreSQL, Azure SQL Database (Managed Instance works because it is a normal instance).
- A graphical plan viewer, an MCP server, user accounts, a central store.
- Share (item 7 above; out since 2026-12-09): exporting a server's slice to a case file, opening one offline,
  the standalone HTML report, CSV from any grid, the "hide query text" option. Built when a client asks. Until
  then the case file is kakapo's own data file beside the exe, not something handed to someone else.
- Any write to the monitored server other than a named fix (section 3, item 9). Installed helpers are each a
  fix with its remove, listed on the instance page under "Installed helpers". Built since this was written
  (ROADMAP.md): kakapo's Extended Events session for blocking and deadlocks, the maintenance procedure for
  Express, Ola Hallengren's IndexOptimize, and kakapo's change log in master. Not built: an opt-in utility
  database with Erik Darling's procedures for an Expert page. The live sample starts from DMVs and the
  existing `system_health` session.

## 4. Non-functional requirements

| Requirement | Meaning |
|---|---|
| Portable | One folder, one `.exe`, no installer, no admin rights, no .NET or runtime to install. Runs from a USB stick or a client jump box. |
| Self-contained | The checks catalogue, the SQL scripts and the UI are inside the binary. Data goes next to it (or a chosen folder), never in `%AppData%` by default. |
| Safe in production | Same rules as the scripts: `LOCK_TIMEOUT` 10 s, `DEADLOCK_PRIORITY LOW`, read uncommitted where it fits, a check that fails is reported and skipped. A fix runs only after a preview and an explicit confirmation, one database at a time, and is logged. |
| Works on a jump box | Windows Server 2016+ often has no WebView2. `kakapo.exe -no-browser` serves the same UI to whatever browser is there, on that machine only. |
| Shareable | A case file opened on another machine needs nothing but the app. No absolute paths, no credentials inside it. Share itself is out of version 1 (section 3, Out); this stays as a constraint, so that nothing built now stands in its way. |
| Supported targets | SQL Server 2016 SP2 to 2025, Express included. Query Store features degrade gracefully where they are off. |

## 5. Stack (agreed 2026-11-03)

| Layer | Choice | Why |
|---|---|---|
| Backend | **Go** | One static exe, goroutines for samplers, fast builds, readable for the team. |
| SQL Server driver | `microsoft/go-mssqldb` | Microsoft-maintained, pure Go, Windows auth over SSPI, Entra ID, TLS. |
| Storage | **DuckDB** via `duckdb/duckdb-go` | One file to share, analytical SQL, Parquet export, anyone can open it with the DuckDB CLI. Pre-built Windows static libs; CGO and MinGW gcc on the build machine only. |
| Backend to UI | HTTP JSON; a **Server-Sent Events** stream only tells the exe that a window is open | Plain HTTP, answered only to kakapo's own page and to programs on the same machine. A live sample is one request (section 6, rule 1). |
| Frontend | **React + TypeScript**, Vite, Tailwind, **shadcn/ui** | Strongest ecosystem for AI-agent development; shadcn components are source in the repo, not a dependency; TanStack Table and shadcn charts for grids and charts; React-first AI chat libraries when an in-app assistant comes. No Next.js: nothing is server-rendered. |
| Desktop shell | Edge in app mode (`msedge --app=http://localhost:<port>`) | A window with no address bar and zero runtime dependency. Wails can wrap the same UI later if a native window is wanted. |

Rejected: Rust + Tauri (slow DuckDB source build, thinner SQL Server driver), .NET (heavy binary, WPF/Avalonia is
more code than HTML for the same screens), htmx (fine for pages, weak for a live screen), Vue/PrimeVue (chosen
on the basis of agent competence and AI-UI ecosystem, not the team's current stack).

Rule: a modern frontend means a build step on the dev machine (Node, Vite). The runtime stays one exe because
the built files are embedded with `go:embed`.

## 6. Architecture

One binary, one service layer, three faces (UI now, MCP and an in-app assistant later).

```
kakapo.exe
  web/        embedded React build (static files)
  api/        HTTP JSON routes, the localhost guard, the presence stream
  service/    use cases: the only thing api calls
  collect/    SQL Server side: reads, and the statements of fixes
  store/      DuckDB: schema, migrations, the single writer, queries
  domain/     finding model, check catalogue, judgements, previews; no I/O
  cred/       Windows Credential Manager: SQL passwords, the AI key
  ai/         the Anthropic client and the agent's loop
```

The parts as built, their rules and how to add a check, a fix, a card, a page or an AI tool are in
[ARCHITECTURE.md](ARCHITECTURE.md).

Rules:

1. **Collect reads, the store keeps, the UI asks.** Everything read lands in DuckDB through the store's one
   writer (a lock; DuckDB wants one writer). A live sample is one request that answers when the sample is done.
   Live view and history view read the same tables, so a case opened offline would show what the live screen
   showed. (Reworded 2026-12-09. The first wording had samplers publishing rows on a channel, one writer
   goroutine and the rows pushed to the screen over SSE; that was never built, and what was built is simpler
   and works.)
2. **The service layer is the only entry point.** REST handlers, a later MCP server and a later assistant call the
   same functions. The AI interface is a second face on existing code, not a separate design.
3. **Domain has no I/O.** Finding model and ranking are plain Go, tested without a server or a database.
4. **Portability is the file plus the API.** DuckDB file to share, Parquet/CSV export, JSON over HTTP.

Deliberately not there: microservices, a message broker, an ORM, a DI framework, user accounts, a plugin system,
Electron, Wails. Optional until it hurts: an OpenAPI contract with generated TypeScript types (start with
hand-written types); the `mcp/` package (a reserved name, not code).

Data layout, phase 0 decision: one `kakapo.duckdb` beside the exe (`sqlmonitor.duckdb` until 2026-11-11) holds the server registry and all collected
data, keyed by server. "Share" later means exporting one server's slice into its own DuckDB file (ATTACH and
copy), which is how the case file of section 3 comes about. Passwords never go in DuckDB: Windows auth needs
none, SQL logins go to Windows Credential Manager.

## 7. Phases

Moved to [ROADMAP.md](ROADMAP.md) on 2026-12-09, word for word: every phase with its "done when" is in its
section 6 ("Built, by phase"), the phase 1 pieces are at the end of that section, what comes next is in its
section 2, and what is planned or not yet proven is in its sections 4 and 5. A new phase gets its row there,
not here.

## 8. Decisions log

| Date | Decision |
|---|---|
| 2026-12-09 | Share moves out of version 1 (section 3 item 7, now under Out). Nothing of it was built, and the product that was built is "see, understand and act from one place"; the one line of section 1 now says that. Export, opening a case offline, the HTML report and "hide query text" are built when a client asks. What follows for the AI: its stored questions and answers (`ai_call`) and the skills stay in the case file as they are, with no "hide" option for now; when Share is built, hiding must cover them as well as query text. Credentials still never go into the file (section 4, Shareable). |
| 2026-12-09 | Second review before the AI work goes further (`docs/architecture-review-2026-12-09.md`). Its refactor comes before more AI, in its order (ROADMAP.md section 2). Two things are decided by it and built: kakapo answers only its own page on the machine it runs on, and Apply runs only the change its preview showed. The documents are four: this one (what and why), ARCHITECTURE.md (the code), ROADMAP.md (built and next), `../DESIGN.md` with `../PRODUCT.md` (the screens). This document was corrected to the facts the same day: its title, the status line and phases table (moved to ROADMAP.md), the Out list's "come later", the flag for a jump box, and section 6 rule 1, which described a design that was never built. Nothing In or Out was changed by that correction; Share is the row above. |
| 2026-11-25 | The first AI capabilities are phase 5y (`docs/phase5y-contract.md`, agreed with Francois): an Anthropic client, a SQL agent and its skills, taken from Cockatoo's approach. The provider key goes to Credential Manager as SQL passwords do, not into the case file (Cockatoo's DPAPI blob in DuckDB is not followed, because the case file is shared). The agent's loop runs in the exe on the Messages API rather than Managed Agents, because its later tools run on the consultant's machine. Skills hold site learning and the user's know-how, never a copy of the checks' knowledge (rule 2). The agent saves the skills it learns itself, marked as the agent's and versioned, rather than proposing them for approval. |
| 2026-11-25 | Navigation moves to a tree in a panel on the left (phase 5x, `docs/phase5x-contract.md`), because a novice still struggles to find what needs attention and why, and topics such as the maintenance plan sink to the bottom of a card's page. The tree comes in arrangements the user switches between, each a grouping over one list of topics: first by responsibility (the six cards), then as SQL Server is built, a similar idea to SSMS's Object Explorer and not a copy of it. Pages, routes and breadcrumbs stay. |
| 2026-11-08 | Design review D2 is phase 5o: duplicate indexes (IDX04) end in a new disable-index fix, never a drop, owner Us, Do this says to tell the vendor. Tuning Advisor leftovers (IDX05) are not taken: they cost almost nothing, so they cannot show a cost (rule 2). The fix refuses any index a foreign key references, since disabling it switches the key off without an error and a rebuild does not switch it back on (verified on SQL Server 2022). |
| 2026-11-08 | The Design card returns, as design review: "Does the way it is built cost you anything, and who can change it?" A design rule ships only with a cost kakapo can show on this database and a sourced threshold, never for style. Changes invisible to the application (indexes, constraints re-checked) are ours to Apply; changes to a table's shape are the vendor's, Copy only. This replaces the 2026-11-03 decision that folded the Design card's index work into Performance and Storage. First check IDX14 (phase 5n, `docs/phase5n-contract.md`); D2 to D6 in that contract. |
| 2026-11-04 | kakapo is generic (rule 4). Every Granite reference leaves the product: texts, defaults, fixtures, the IDX10 check as built (made generic or removed). The toolkit stays as provenance in section 2 and the notices. Sweep to be done with the knowledge migration. |
| 2026-11-04 | Pause for review. The vision and three grounding rules are section 1a; the review of what must change is `docs/architecture-review.md` (knowledge base as one body, a server-side page renderer, a read-only query path, a proposed-change fix, the three-level UI rule, case-file retention and export, the AI as a tool layer, builder unification, four documents). Nothing built from it yet. |
| 2026-11-03 | Go + DuckDB agreed. Wails and Vue/PrimeVue dropped; React + TypeScript + shadcn/ui chosen for agent-driven development and the AI-UI ecosystem. Edge app mode instead of a native shell. |
| 2026-11-03 | Version 1 is read only and on demand; no service, no alerts. |
| 2026-11-03 | Phase 0 is first-run setup only (section 7). Nothing from the checks until the chain is proven. |
| 2026-11-03 | "Read only" relaxed to "writes only through a named fix" (section 3, item 9): preview, confirm, apply, verify, log to the `change` table. Query Store is the first fix and becomes phase 1; the health check moves to phase 2. Target settings in section 3a, matching `Apply-DoNow.sql` and adding the 15-minute interval, 30-day retention and wait-stats capture. |
| 2026-11-03 | Implementation is delegated: Fable (this session) writes scope, briefs and reviews; Opus subagents implement; Sonnet subagents do read-only lookups. |
| 2026-11-03 | Purpose restated: one consultant per client, one portable exe (unchanged), and every finding ends in Apply or Copy (section 3, item 10). The Design card's index work becomes actions on the Performance and Storage cards rather than a card of its own. |
| 2026-11-03 | A missing backup schedule is something kakapo creates, not only reports: the backup schedule fix (section 3b, phase 3g). The first fix that creates Agent jobs; Ola Hallengren's DatabaseBackup preferred, installed under the installed-helpers rule. |
| 2026-11-03 | "No install" means the app: one portable exe on the consultant's machine. It is not a ban on writing to the monitored server. Fixes may create objects (alerts, jobs, an XE session, helper procedures) with a remove fix and a change-log row; the card checks stay reimplemented reads, not calls to installed procedures (`docs/darlingdata-review.md`). |
