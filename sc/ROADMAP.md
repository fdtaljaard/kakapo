# kakapo: roadmap

What is built, what is next and what is still to decide. What kakapo is for is in [SCOPE.md](SCOPE.md); how the
code is built is in [ARCHITECTURE.md](ARCHITECTURE.md). This file took over the status line and the phases
table of SCOPE.md on 2026-12-09. Update it in the same change that builds something.

## 1. Where it stands (2026-12-09)

- **Built:** 91 checks on six cards, 54 fixes, the investigation pages (a query, blocking now and over a week,
  the live sample, the tuning report, memory, the indexes worth reorganising, what changed), the installed
  helpers, a navigation tree, and the first AI pieces (client, key, one agent with skills, no access to SQL
  Server). Section 6 lists every phase.
- **Released:** v0.3.0 (2026-12-09), by `release.ps1`. It was cut before phase 5y and before the review's
  step 1, so the released exe has neither the AI pieces nor the localhost guard and the preview token. The
  next release carries them.
- **Now:** the refactor that `docs/architecture-review-2026-12-09.md` asks for before more AI is built
  (section 2).
- **Not built from the scope's version 1:** Investigate a procedure as its own page (SCOPE section 3 item 5),
  and a list of accepted findings (item 6). Share (item 7) moved out of version 1 on 2026-12-09.

## 2. Next, in order

### Before more AI: the review's refactor

From `docs/architecture-review-2026-12-09.md` section 11, where each step is explained. Steps 0 to 3 are the
minimum; 4 to 7 can interleave with the first AI tools but are not skipped.

| # | Step | State |
|---|---|---|
| 0 | Commit phase 5y, tidy the tree | Phase 5y committed 2026-12-09; the Anthropic SDK is a direct requirement in `go.mod` since step 3. Still open: a stale agent worktree under `.claude/worktrees` waits for the owner's say before it is removed |
| 1 | The localhost guard and the preview token on Apply | Built 2026-12-09 |
| 2 | `ARCHITECTURE.md`, this file, SCOPE corrected; decide Share | Done 2026-12-09. Share is out of version 1 (SCOPE section 8) |
| 3 | The AI's tools as a table and the AI as its own type, with a test that no tool applies a fix | Built 2026-12-09: `ai.Tool`, `service.AI`, `service.AgentReach`, the SDK only in `internal/ai`, loop tests. The request to Anthropic is unchanged (pinned for one ask in `testdata/agent_request.json`); the answer to the browser differs in one place: an ask refused before it starts now carries empty lists of skills, not null |
| 4 | One card path, the card page as a frame, card reads stored only on change | Built 2026-12-10: `cardRegistry` in `service/cardreg.go` is the one path for the card page and the database page; `screens/card.tsx` is a frame with one kit per card in `web/src/cards`; `store.KeepCardRead` stores a read only when its fingerprint differs from the card's last one. Answers and screens are unchanged (compared before and after on a real server and in mock mode). On the test server five reads of each card stored 15 rows where 30 were stored before: Backups, Upkeep and Design once, Storage twice, Setup and Performance every time, because their findings carry live numbers. What should count as a change is open (section 3) |
| 5 | Knowledge records and one finding builder, one card at a time | Built 2026-12-10: every check's record (`domain.Check`) carries its rule, its why and its sources, one `domain/knowledge_<card>.go` per card, with tests that every check has all three and that the catalogue keeps its order. The five card builders embed one `findingBuild` (`domain/finding.go`); an unknown check id stops at once. Every finding the tests build was compared before and after: the same, except four texts that now name a check by its title instead of its id (one of them, "see SRV06", named a check kakapo does not have: it now points at INS06, which the scan says is the same check). `Check.Text()` renders a record as text and is wired nowhere yet. The sources policy was decided the same day (section 3) |
| 6 | Finding hand-over text built in Go | Built 2026-12-10: `domain.FindingHandover` writes a finding's Copy block and the service puts it on every finding it sends (`Finding.Handover`), after the read is stored; the browser copies it. The old browser text and the new Go text were run over 583 recorded findings in three places each: the same, given the same "As of" text. One wording change on purpose: "As of" now gives the date, the time and its clock ("2026-12-10 09:21 (UTC+2)") where it said "09:21" or "yesterday 16:40". "Copy all" is still joined in the browser from those blocks. Still worded in the browser: the decision row's block, the maintenance plan's, the blocking page's additions to its chain text, and the build line under the query, tuning and blocking texts; those still say "As of 09:21" (all moved to Go with the AI's page context, below) |
| 7 | A safety net: checks on push, mocks for the AI, skills, load and memory clients, one `useAsync` hook | Built 2026-12-10: `check.ps1` runs every check and stops at the first that fails; `.github/workflows/check.yml` runs it on push and on a pull request (its first run on GitHub passed, 2026-12-10). `api-ai.mock.ts`, `api-load.mock.ts` and `api-memory.mock.ts`: the AI, Skills and both Memory screens and the load strip draw in mock mode. `hooks/use-async.ts` holds the loading, ready, failed state of the servers list and of eight screens and panels. Left as they are: the card, overview and load hooks and the What changed? list (they keep the last answer while reading), and the fix dialog. Still open: the presence stream has no mock; four `exhaustive-deps` lint switches remain (one in the fix dialog, two on the Indexes screen, one in the hook itself, where the caller names what it depends on); `DatabaseList` in `components/database-list.tsx` is drawn nowhere (only its `DatabaseLine` is used); four `CardDetail` fields are typed without `null`; `gofmt` is not checked |

### Then the AI, as tools

From the same review, section 12, in the order the owner agreed on 2026-12-10 (the review had the panel
last). Each tool is a tool over something the service already does.

1. The access level: a setting that decides which tools the model is offered (the levels are below).
   Built 2026-12-10: `ai.Access`, a level on every tool, `offeredTools`, the setting and its card on the AI
   screen. It changes nothing the AI can do yet: both tools there are need the strict level, and the two
   wider levels are shown as not built and are refused. One level for the install until the owner decides
   between that and one for each server.
2. Knowledge: the record for a check or a fix (from step 5). Built 2026-12-10 for checks: the agent is
   given the list of kakapo's 91 checks with every ask and reads a record with `read_check`; the answer
   says which records it read, and so does `ai_call` since item 3. Not built: a record for a fix (it has
   only a title, a setting and a scope).
3. Page context: the card, query, blocking tree or sample as text (steps 4 and 6). Built 2026-12-10, in
   two parts. First, every Copy text is now written in Go: the decision row's, the maintenance plan's,
   and the "As of" and build lines of the blocking, query and tuning texts joined the findings'. The old
   browser wording and the new Go wording were run over the test server's database page and Upkeep card:
   the same, given the same "As of" text. That covered one decision (no record, nothing to do first)
   and a seven-piece plan on SQL Server Express, where no piece has a job; a record, do-first steps, job
   rows and a plan note rest on hand-written cases in `domain/handover_test.go`. Three wording changes
   on purpose: "As of" gives the date, the time and its clock everywhere; the decision's block names the
   server as it names itself, as a finding's does, where it gave the name it was registered under; and
   on the blocking page the chains seen while watching now come after the "As of" and build lines, where
   they came before them. Left in the browser, as joins and not
   wording: "Copy all", the decision row adding what the server wrote for a record made since the page
   was read, and the blocking page adding the chains it saw while watching (they exist only in the page).
   Second, an ask may carry one page as text (`ai.Page`): the screen hands back a text kakapo wrote, so
   nothing is read for it and there is no tool. It is sent in the user's turn, marked as data; a page
   over 60,000 characters is refused, not cut, and a page needs a title. On the test server the longest
   page is the Performance card with every block joined, about 11,000 characters (the live test logs
   each page's size and fails over the limit); a busy client server will be longer and is not measured. `ai_call` gained the access level, the checks read and
   the page's title and size. Seen in Go tests only (the request is pinned with and without a page): no
   screen sends a page yet, that is item 4, and no real call has been made. The strict level's words on
   the AI screen changed with it: a page's text names the server, the database and what is on them, so
   "the server's name does not leave" is now true only of an ask without a page. Not built: a record of
   the page's text itself in the case file; a mock for Record a decision. The stronger rule than the
   prompt against a page's text telling the agent to save a skill came with item 4: the tool is withheld.
4. The assistant as a panel on the page being read, with streaming: a help icon that explains what is on
   screen in plain words, and a conversation that is kept, so the user can go on from the explanation.
   Built 2026-12-10. The help icon is in the top bar of every page and opens a panel beside the page;
   opening it sends nothing. "Explain this page" or a typed question sends the page's text, which is one
   kakapo wrote (each card, the database page, blocking, a query, the tuning report, Indexes, Memory and
   Changes hand theirs over; the database page got a text of its own for this), and the panel names the
   page above the box each time and lets the person take it off. The answer is written on screen as it
   arrives, with what the agent is reading, and can be stopped. kakapo keeps the conversation, in memory
   only, and the browser sends just the next question: a conversation is about one server and database,
   ends at 40 questions or 200,000 tokens, and is gone when kakapo closes. Every call to Anthropic now
   streams, and both pinned requests changed on purpose (they ask for a stream and carry a second cache
   mark; the one with a page lost `save_skill`). Decided in code, for the owner to confirm: the agent
   cannot save a skill from anywhere a page can reach (an ask with a page, and every conversation), so
   only the Skills screen's own question box can; the panel says so. Seen: Go tests against a stand-in
   that streams (the loop, a conversation's rules, the route's events, a failure part-way), the reader
   of the stream in `npm test`, and the panel in mock mode at 1280 px and on a narrow window (explain, a
   follow-up, stop, a failure, the page taken off, another database, no key). On a separate copy of the
   built exe with its own empty data folder and no key: the help icon, the panel's "AI is off", and the
   stream route refusing in kakapo's own words through the guard. The database page's new text was read
   on the test server (about 4,000 characters) and its card counts reworded to the card's own. Not seen:
   any real call to Anthropic, so the panel has never drawn a real answer, and a streamed answer through
   a real browser (mock mode does not use the route; the route's events are seen in Go tests). Answers are drawn as Markdown since 2026-12-11 (headings, lists, code, tables; no image, no link to click, no HTML), seen in `npm test` and in mock mode, not on a real answer. Not built: an Explain
   button on one finding; a skill built from a conversation (the agent proposes, a person saves); a
   conversation kept past kakapo's exit, or its id in `ai_call`.
5. Case-file history: earlier reads, changes and decisions. Built 2026-12-11: one tool, `read_history`,
   at the strict level, with one field: `changes`, `decisions` or a card's id. It reads the store only
   and takes no server or database: it reads the ask's own, a database's question sees that database's
   history and what is server-wide and never another database's, an ask about the server with no
   database sees the server's whole change list (as the What changed? page lists it) and no card's
   reads or decisions, and an ask about no server is told there is none. Each
   kind is said in words kakapo already has: the What changed? list built from the case file alone, each
   row as the screen's Copy line (the screen and the tool now share that half of `Service.Changes`); a
   database's decision records as the decision row says them; a card's stored reads, newest first, each
   as the database page says a card, with the newest read's findings as their Copy blocks, written at
   read time, and the earlier reads' as their first lines. One call returns at most 20,000 characters
   and 60 changes, 20 decisions or 8 reads, in whole items, and says what it left out. Decided in code,
   for the owner to confirm: the tool is offered only where `save_skill` is not (every conversation and
   an ask with a page), because its text comes partly from a SQL Server and from people; so the Skills
   screen's question box cannot read the history, and no request carries both. The answer and `ai_call`
   (a new column, `history_read`) say what was read, and the panel shows it; the strict level's words now
   say that the history leaves the machine. Both pinned requests were updated on purpose: the one without
   a page is unchanged, the one with a page gained the tool. Seen: Go tests against a store filled with
   neutral rows (each kind, the caps, no server, no database, another database's rows of every source
   left out, the tool and `save_skill` never in one request) and an ask through the stand-in; the panel's
   step line and its "Read ..." line in mock mode; and the tool run once over a copy of a real case
   file, where every kind answered within its cap (the longest, a card's eight reads, about 18,600
   characters). Not seen: any real call to Anthropic. Not built: what an earlier read's findings said
   (only the newest read has them in full; an earlier one has each finding's first line, so the agent
   sees a finding come and go but not its value move); the stored reports (deadlocks, the
   blocking history, CHECKDB room and runs, the live sample, memory snapshots, Query Store snapshots); a
   card's check statuses (only its findings); the statements and rollbacks of a change (only its line);
   what is read live beside the What changed? list (the last log backups, so a change to the full
   recovery model stays flagged red; and the actions another kakapo install wrote on the server); the
   decision row as built from a fresh read; and a search or a time window over the history.
6. A read-only query: one validated statement, bounded and logged. **First step built 2026-12-11**: the
   level is each server's own, off (strict) by default, set on the AI screen; and `query_sql`, one SELECT
   of the agent's own over SQL Server's views, checked twice before it runs (kakapo's reading of the text
   against its own lists, then SQL Server's estimated plan, which runs nothing), bounded (30 seconds, 200
   rows, 12 statements a question), kept in the case file and shown in the panel (ARCHITECTURE section 7,
   "Asking the SQL Server"). The owner's decisions (2026-12-11): per server; an option of *System only*
   or *System and schema*; system statements run and are shown; schema statements (how the database is
   built, never rows) ask first, each one; object code may go to Anthropic. Seen: both checks in unit
   tests, each alone; on a real SQL Server 2025 Express through `TestRunAgentStatementLive` and
   `TestAgentQueryLive` (what runs, the plan refusing a table, a view over one, a subquery, two statements,
   SELECT INTO, a histogram and another database with the text check left out, the row cap, the time
   limit stopping the statement on the server); the AI screen and the panel in mock mode. Not seen: any
   real call to Anthropic, so no statement a model wrote; a server other than that one version. **Second
   step built 2026-12-11**: the *System and schema* option, a level of its own per server. There the
   agent can propose one statement at a time about how the database is built; the panel shows it with
   Run and Don't run, and only Run runs it, through a path no tool can reach, under the same two checks
   and limits; what it returned goes to the agent as data in its own block, and the case file keeps the
   statement and its outcome (asked, ran, declined, lapsed), never the code (ARCHITECTURE section 7, "A
   schema statement asks first"). Seen: the flow against the stand-in for Anthropic
   (`TestASchemaStatementWaitsForThePerson`: refused at system only and outside a conversation, one at a
   time, Run runs once, a lowered level or a later question stops it); schema statements on the real
   server through the person's path (`sys.columns`, `sys.sql_modules`, `OBJECT_DEFINITION`, keys and
   constraints; an allowed statement over a table still refused by the plan); the panel in mock mode.
   Not seen: a model proposing one. Not
   built: the methods of a value (`.value`, `.nodes`), so a plan is read as text; XML
   or JSON shaping; a value longer than 4,000 characters (16,000 for an allowed schema statement); msdb's job steps and mail (they can hold a
   password); Availability Group and Extended Events views. Two reviews of the first draft found three
   kinds of statement that passed the text check and read a sensitive system view (a number run into
   `FROM`, in two forms, and `WINDOW` used as an alias); all are closed, each with a test that fails
   without its fix, and with a second net in each check. The text
   check stays the only guard for the sensitive system views other than the password hash and the
   histogram, so any change to it needs its refusals extended first. The split, confirmed by the owner on 2026-12-11:
   object names and sizes, indexes, query text and plans are *system* (the pages show them already) and
   run without asking; columns, keys, constraints and stored code are *schema*. He confirmed it knowing
   that query text and plans show part of the schema without the ask: a plan names tables, columns and
   indexes, and the text of a statement that ran inside a procedure is the procedure's whole code. The
   level's words say so.
7. A proposed change: the AI drafts, a person's Apply runs it.

The owner's requirement for the AI's access (2026-12-10), three levels, each a longer list of tools offered
to the model. The AI never holds a connection: every level goes through the application layer.

1. Strict read-only: only what kakapo already holds (items 2 to 5).
2. Read-only: the AI may also read SQL Server through kakapo (item 6).
3. Full access: the AI may also draft a change, which only a person's Apply runs (item 7), with guardrails
   by severity still to design.

Decided 2026-12-10 for level 2: the AI may write its own statement (validated, bounded, logged), and only
metadata and statistics may leave the machine, never row data. So the read-only query reads SQL Server's
own catalog, management views and Query Store, not the tables of the database. Query text and plans may
go to the AI, although a literal in a query or a parameter in a plan can be a real value; statistics
histograms, which are sampled column values, may not. The AI screen says so in plain words. Removing
literals from query text before it leaves is a possible later tightening.

Also wanted by the owner (2026-12-10), not designed: the same help at the level of a database or an
instance ("which query costs most, and how do we fix it"); skills built out of a conversation; and a
second arrangement of the navigation tree by SQL object (views, procedures, tables), where opening an
object shows how it performs, what changed on it and what depends on it. The object view needs new reads
(a list of objects, performance for each object, dependencies), built once for the page and the AI.

## 3. Open decisions

Decided 2026-12-10: knowledge is kept as Go records, not YAML files (review section 5.5); step 5 built it.

Decided 2026-12-10: what counts as a source for a check. A Microsoft page only when it was opened and read,
cited with its address; a published script only when the repo or the reference scripts already name it for
that check; everything else is kakapo's own, with its reasoning in a sentence. A test in
`domain/knowledge_test.go` holds every record to it. As built: 107 Microsoft, 32 published, 64 kakapo's own
across the 91 checks; eight checks rest on kakapo's own reasoning alone (SRV04, CPY01, STO05, IDX01, IDX10,
STO12, MNT02, CHG02).

| Decision | Why it matters | Recommendation |
|---|---|---|
| May the agent replace a skill the user wrote? | Today the same name and scope adds a version marked as the agent's, and nothing flags it. | Allow it and show it, since versions are kept. Not decided. |
| How far to take SOLID. The owner asked for compliance; the review (section 9) recommends against interfaces over `collect` and `store` and against splitting `Service`, because each adds parts without a second consumer (SCOPE rule 1), and for narrow interfaces only where the AI's tools meet the service. | It decides the shape of steps 3 to 5. SCOPE itself rules out only a DI framework, an ORM and a plugin system. | Follow the review. Not decided: the owner has not answered it. |
| What counts as a changed card read? Since step 4 a read is stored when anything it stores differs, the evidence included. Setup and Performance findings carry live numbers (megabytes in use, a share of CPU, waits a day), so those two cards still store a row on every read. | It decides how fast the case file grows on the two busiest cards, and what "history" means for them. | Now due: step 5 is built, so a finding's judgement (severity, object, what to do) can be told apart from its measured numbers, and a read can count as changed only when the judgement does. Step 5 did not change the fingerprint. Not decided. |
| Is the AI's access level set for each server or once for the install? | It decides where the setting is kept and shown. | For each server, strict by default. The owner will decide later (2026-12-10). |
| Does the six-card grid stay on the database page now that the tree is there? | Open since phase 5x. | Not looked at yet. |
| Are the mock fixtures' names neutral enough for a public repository (SCOPE rule 4)? | Only the owner can say; none was found in the toolkit. | Not decided. |

## 4. Planned, or recorded as intent

| What | Where it is written | State |
|---|---|---|
| Nightly summary email | `docs/nightly-summary-email.md`, and the row below | Requirement noted |
| Share and polish: export a case file, open it offline, a standalone HTML report, hide query text | SCOPE section 3 item 7, and the row below | Out of version 1 since 2026-12-09; built when a client asks. When it is built, "hide" covers the AI's stored questions, answers and skills as well as query text |
| Over-indexed tables (IDX02) and covered indexes (IDX08), design review D2b | `docs/phase5r-contract.md` | Contract only, nothing built |
| Design review D3 to D6: unused indexes, constraints SQL Server no longer trusts, "which objects are yours?", code notes on costly views and procedures | `docs/phase5n-contract.md` | Not built |
| The change session, a second installed helper | `docs/phase5g-contract.md` | Build only when a real client needs it |
| The scheduled version (in T-SQL) of Reorganise selected | `docs/phase5t-contract.md` | Recorded follow-up |
| The tree's second arrangement (as SQL Server is built) and the switch between the two | `docs/phase5x-contract.md` | Recorded as intent |
| What to build next for the query page from the views case study | `docs/troubleshooting-review-views.md` | The small parts of item 2 are built; the rest is ranked there |
| Retention of the case file beyond step 4 (card reads stored only on change) | `docs/architecture-review-2026-12-09.md` section 13 | Can wait; export comes with Share |
| The last 13 fixes into the registry, a handler helper, colour tokens, a connection kept per server, the module rename | The same review, sections 5.8 and 13 | Can wait |

The two rows SCOPE held for these, as written there:

| Phase | Done when |
|---|---|
| **Planned: nightly summary email** (requirement noted 2026-11-10) | `docs/nightly-summary-email.md`: a nightly job, part of the maintenance plan, emails after the night's maintenance what ran and whether it worked, then yesterday's performance against the short-term usual (5k), so a recap needs neither the server nor kakapo. To plan: produced on the SQL side (Agent and Database Mail) because kakapo is not running at night. |
| **5. Share and polish** | Export a server's slice to a case file, open a case offline, standalone HTML export, hide query text. |

## 5. Built, not yet proven live

Each of these is built and unit-tested; what is listed has not been seen working against a real server or
service. Prove it before leaning on it at a client. The list is taken from the contracts' own notes: a phase
that is not listed here is not proven by that.

| Phase | Not proven |
|---|---|
| 5p, the maintenance procedure | Ola Hallengren's branches, the physical-only check from 200 GB, a real Windows Task Scheduler task, and kakapo's own screens against Express (`docs/phase5p-contract.md`, Built) |
| 5q, index work | The verdict's split at kakapo's own change; anything on a real Express; "the job disabled: MNT09 silent" (`docs/phase5q-contract.md`) |
| 5t, Reorganise selected | A client-sized batch (hours), and the verdict's split at the change on the real server (`docs/phase5t-contract.md`) |
| 5u, Ola's IndexOptimize | The whole install: run `TestPhase5uLive` on a test instance without Ola before relying on it (`docs/phase5u-contract.md`) |
| 5v, the Memory screen | A cache of client size, Lock Pages in Memory, NUMA with more than one node, a login without `VIEW SERVER STATE`, any red signal (`docs/phase5v-contract.md`) |
| 5w, the change audit | The lists under "Not proven" in `docs/phase5w-contract.md`: among them a refused `started` write, an `ended` row put back by the next read, a repaired trigger, two installs on one server, a long run's `ended` row |
| 5y, the AI | Any live call to Anthropic: the key check, the model check, the test message and an agent ask (`docs/phase5y-contract.md`) |
| Review step 1, the preview token | On the test database 22 fix previews gave the same token every time; 35 could not be built there (nothing to fix, options only a finding gives, or no Agent on Express), so their tokens are not proven. `TestPreviewTokenLive` names each one it skips |

Known limits of the preview token, which are by design: a fix that creates a job puts the server's date in the
job's description, so a preview opened before midnight and applied after is refused once and then applies; a
statistics preview on a busy server can be refused once when the list of stale tables moved; the Query Store
fix reads the server once to check and once more to run.

## 6. Built, by phase

The rows that came from SCOPE.md are as they were written there, so "section" in them means a section of
SCOPE.md. Rows for the phases SCOPE never listed are one line with their contract.

| Phase | Done when |
|---|---|
| **0. First run** | `sqlmonitor.exe` starts, opens (or creates) `sqlmonitor.duckdb` beside itself, serves the embedded React UI on localhost and opens Edge in app mode. It sees the `server` table is empty and shows a setup screen: server, auth (Windows or SQL login), optional database, encrypt. **Test** tests the connection with go-mssqldb and shows the SQL Server version. **Save** writes the row to DuckDB (password to Credential Manager). Restart the exe: it finds the row, skips setup, shows the server. That is all. It proves Go + CGO DuckDB + go-mssqldb + embedded React + app-mode window on Windows. |
| **1. Database setup: Query Store** | The server card lists the user databases with their Query Store state as in SCOPE section 3a. **Apply recommended settings** previews the exact statement, runs it on confirmation, reads the options back, and writes a `change` row. Done when, on a database with Query Store off, the card goes from red to green in one click and the `change` table holds the statement and its rollback. Proves: reading a stored SQL password back from Credential Manager, a per-database connection, the fix pattern (target, current, preview, apply, verify, log), and the first write to DuckDB from a collector. |
| **2. Database page skeleton** | The four levels from `docs/landing-page.md`: home tiles, the instance's database picker (skipped when the registration remembers a database), the database page with the header, six cards and Recent changes, and the card page. Only Setup is live (Query Store from phase 1); the other five are grey. Contract in `docs/phase2-contract.md` (revision 2: database first). |
| **3. One card at a time** | Backups, Setup in full, Storage, Upkeep, Performance, Design: each card built with its reference script and README open, taking only the checks that card needs (`Checks.csv` gets a Card column). The quick scan is mined, never run whole. Done when a DBA agrees with each card's verdict on a real site. |
| **3a. The Backups card** (2026-11-03) | `docs/phase3a-contract.md`: the first real card. It brought the finding model and the card detail endpoint that every later card reuses. |
| **3b. The Storage card** (2026-11-03) | `docs/phase3b-contract.md`: the Storage card with the new STO10 room-for-CHECKDB check, STO11 log usage and STO12 disk forecast from stored samples. |
| **3c. The Setup card in full** (2026-11-03) | `docs/phase3c-contract.md`: the Setup card in full with the general fix pattern and ten fixes. |
| **3d. The Upkeep card** (2026-11-03) | `docs/phase3d-contract.md`: the Upkeep card with the statistics fix. |
| **3e. The Performance card** (2026-11-03) | `docs/phase3e-contract.md`: two clocks, Query Store top queries, the deadlock report on request. |
| **3f. The DarlingData adopt-now batch** (2026-11-03) | `docs/phase3f-contract.md`, `docs/darlingdata-review.md`: nine corrections and twelve additions across five cards. Phases 3a to 3f were built and tested the same day against a local SQL Server 2022. |
| **3g. Backup schedule fix** (built 2026-11-03) | SCOPE section 3b: on a database with no backup job, the Backups card's fix creates the full and log jobs (Ola when present or installed, native otherwise), reads them back, logs them, and the card goes from red to green by the next day. The remove fix deletes them. |
| **4a to 4e. Every finding ends in a button** (2026-11-03/04) | SCOPE section 3 item 10. 4a: Copy on every finding (a hand-over block by owner) and Copy script on every preview. 4b: the backup schedule's time, interval, retention and compression as inputs. 4c: Investigate on QRY01 (the query page: plans, history, waits, parameters, the procedure's statements, the tables and their statistics), on ACT01/ACT02 (the blocking chain, watched for 30 seconds) and the live sample on the Performance card; fixes create-index (guards from IDX02/04/08/09), drop-index, kill-session, rcsi, force-plan, unforce-plan, evict-plan, update-statistics-table. 4d: multi-user, reconfigure, trace-flag-off, scoped-config-reset, min-server-memory, operator-alerts, maintenance-job, remove-shrink-step, autogrowth, add-tempdb-files, recovery-model, checkdb-job, checkdb-now, suspect-pages-clear. 4e: tempdb-files (equalise and pre-size every TempDB file, growth evidence from the default trace on TMP02) and a progress bar in the dialog for CHECKDB, index builds, statistics, a backup started now and the TempDB fix. |
| **4f. Long fixes run in the background** (2026-11-04) | `docs/phase4f-contract.md`: a long fix answers at once with a pending run the dialog polls. Two root causes of the sandbox's frozen CHECKDB fixed: the socket deadline from `connection timeout=30` and the driver's message queue. Built and verified live. |
| **4. Right now and did it help** | The 30-second live sample on the Performance card (samplers with deltas over SSE); the tuning report behind Recent changes. |
| **5a. Archive old rows** (2026-11-04) | `docs/phase5a-contract.md`: `archive-table` from an IDX10 finding or the Storage card's Tables row and picker; the preview reads size, age, keys, triggers, features, identity and room before anything runs; an Agent job moves rows nightly in batches with `DELETE … OUTPUT INTO` (or deletes, with the red warning), options with defaults, a first batch on request; `remove-archive` deletes the job and keeps the archive. The fix dialog's "More options" fold (rule 5). |
| **5b. Maintenance plan** (2026-11-04) | `docs/phase5b-contract.md`: the Upkeep card's Maintenance plan row (full and log backups, integrity check, statistics, index work as optional, history cleanup, alerts, archives) with status, cadence, last and next run and the source of each cadence; MNT08 and the `history-cleanup` fix; `maintenance-plan`, a composite that previews and creates the missing pieces through their own fixes in one apply, Sunday check 01:00, index 03:00, cleanup 05:00, full backup 22:00, statistics 01:00 on the other nights. |
| **5c. Tuning report** (2026-11-04) | `docs/phase5c-contract.md`: `/tuning` from Recent changes ("Did it help?") and the Performance card; the toolkit's windows (business hours after a change against the same day or the five working days before, sums not averages, change hours and the hour in progress never compared), four tiles, per-query faster/slower/new/gone with the 20-run floor, the toolkit's plan-regression rule, failures, idle hours shown as a timeline; Record a change made by hand. |
| **5d. Blocking history** (2026-11-04) | `docs/phase5d-contract.md`: on request, the week's blocked-process reports from system_health's five-minute snapshots, grouped by the head of the chain (a head holding a transaction while waiting counts even when the snapshot lists no victim), kinds, a heat line by hour, BLK01 per leader, stored and carried on the Performance card. The limit is stated (blocks shorter than five minutes are missed) and phase 5e's session removes it. |
| **5e. Installed helper: the event session** (2026-11-04) | `docs/phase5e-contract.md`: `install-xe-session` (blocked_process_report and xml_deadlock_report to `kakapo*.xel` beside the error log, 50 MB x 4, starts with SQL Server; blocked process threshold 5 s) and `remove-xe-session`, both through the fix pattern with the pending-RECONFIGURE warning; the instance page's Installed helpers row; the blocking history and deadlock reads take kakapo's files first and system_health for the days before. |
| **5f. The change log fills itself from the server** (2026-11-05) | `docs/phase5f-contract.md`: changes made outside kakapo (a release, an index added in SSMS, an altered procedure) are harvested from the server's default trace into the change log, with CHG01 when the trace cannot answer. |
| **5h. Did my change help?** (2026-11-05) | `docs/phase5h-contract.md`: the changed object's own numbers before and after the change, beside the tuning report's answer for the whole database. |
| **5i. The load strip and red flags** (2026-11-05) | `docs/phase5i-contract.md`: at the top of the database page, how loaded the database is now against the last few days, and whether anything is badly wrong right now. |
| **5j. The query page answers first** (2026-11-05) | `docs/phase5j-contract.md`: "is it still a problem?" leads the query page. |
| **5k. Performance, better or worse than usual** (2026-11-05) | `docs/phase5k-contract.md`: the Performance screen says whether the database is better or worse than usual and what made the difference. |
| **5l. Room before change** (2026-11-06) | `docs/phase5l-contract.md`: the free space on the drive in every preview that uses it. |
| **5m. Database decisions** (2026-11-06) | `docs/phase5m-contract.md`: settings that are decisions, made for one database and reviewed later, with row versioning (READ COMMITTED SNAPSHOT) as the first. |
| **5n. Design review starts: foreign keys without an index** (2026-11-08) | `docs/phase5n-contract.md`: the Design card comes back to life ("Does the way it is built cost you anything?") with IDX14, foreign keys whose referencing table has no index for them, read database-wide and raised only when rows were deleted from the referenced table since the restart, restore or creation; the keys that would cost work if rows were deleted under a fold ("Too early to tell" while the window is 7 days or less); the create-index fix with IDX14 as its check and the preview's first line; the query page's foreign-key sentence points at IDX14. D2 to D6 follow. |
| **5o. Duplicate indexes** (2026-11-08) | `docs/phase5o-contract.md`: IDX04 on the Design card from every user table's indexes (the index fixes' own read with a NULL table), the triage's grouping, keeper and safe rule; the `disable-index` fix (disable, never drop; refused for the clustered index, unique indexes, keys and any index a foreign key references; held back while the database's code, a plan guide or a query Query Store ran in 30 days names it), read back with no pages left and logged for IDX04; copies with different columns end in Copy; the query page's tables name a safe copy with the same Apply. |
| **5p. The maintenance plan as one procedure (Express)** (2026-11-10) | `docs/phase5p-contract.md`: `install-maintenance-proc` puts `master.dbo.kakapo_Maintenance` with its settings and log tables in master (an installed helper, type HELPER) and adds the database it is applied from; any scheduler calls it every 15 minutes and it does what is due: the check, statistics and index work within 6 hours of their time and once per time, backups catching up, one lock for the heavy work and the full backup and another for the log, a failed task logged and raised at the end. Backups are compressed by edition (never on Express). On Express the Upkeep card's plan row offers the one install and then reads each piece's last run from the log, with "Not run since ...: is the scheduled task calling it?"; the Installed helpers row lists it with Remove (everything, or one database's row). The procedure is signed with a certificate whose login is sysadmin (private key removed, a new certificate at every apply), so the scheduled task runs as NT AUTHORITY\SYSTEM with EXECUTE on it and nothing else; the history cleanup deletes msdb's job history itself because `sp_purge_jobhistory` refuses the certificate's rights (Erland Sommarskog, "Packaging Permissions in Stored Procedures"; Microsoft Learn, "Module signing"). Proven live as SYSTEM on SQL Server 2022 Developer and 2025 Express (no compression, `xp_delete_file`); Ola's branches, a real scheduled task and kakapo's screens on Express are unproven. |
| **5q. Index work only where a query shows the need** (2026-11-10) | `docs/phase5q-contract.md`: MNT09 finds a home-grown procedure that rebuilds indexes on a schedule (its code, the Agent jobs that run it, or the fingerprint of big indexes rebuilt in one hour); MNT03 asks for a statistics job, not any maintenance job, and fires on Express offering the 5p procedure; kakapo's own index work uses Brent Ozar's 50% / 80% and never rebuilds offline; the query page marks the indexes a plan reads in full, measures one on request (pages, how full, how out of order, the pages a reorganise would save), offers `reorganize-index`, and splits its before/after verdict at kakapo's own change. Proven live on Developer; the verdict split and Express are unit-tested only. |
| **5s. Tables without a primary key** (2026-11-10) | `docs/phase5s-contract.md`: DES01 on the Design card and the `add-primary-key` fix, a long fix. |
| **5t. One lens over the indexes worth reorganising** (2026-11-11) | `docs/phase5t-contract.md`: the Upkeep card's "Indexes worth reorganising" page lists the indexes of 1,000 pages or more that the 100 slowest queries of the last 7 days (Query Store) read in full, with those queries as the evidence; Measure all (5q's SAMPLED read, 20 per click, never on page load) shows pages, density, fragmentation and the pages a reorganise would save; measured gains are pre-ticked (statistics first where stale, a 20 GB size bound); `reorganize-indexes` runs 5q's reorganize-index once per ticked index as a long fix that goes on after a failure, can be stopped, and writes one change row per index so the 5q verdict works per index. The scheduled version (in T-SQL) is the recorded follow-up. |
| **5u. kakapo installs Ola Hallengren's IndexOptimize** (2026-11-11) | `docs/phase5u-contract.md`: an Install button puts IndexOptimize in master, so the maintenance plan's Index maintenance row can be used. |
| **5v. The Memory screen, version 1** (2026-11-12) | `docs/phase5v-contract.md`: where SQL Server's memory goes and whether anything is short of it. |
| **5w. The change audit** (2026-11-12) | `docs/phase5w-contract.md`: "did we cause this?" The settings baseline on every read and around every action, kakapo's own log of every action with a started and an ended row, the same log on the server in `master.dbo.kakapo_ChangeLog`, and the What changed? screen. |
| **5x. A navigation tree on the left** (2026-11-25) | `docs/phase5x-contract.md`: a panel on every page under an instance with a tree of kakapo's topics, in arrangements over one list of topics. Arrangement 1, by responsibility: the instance, the database, the six cards as categories (label opens the card's page, chevron shows its topics, the card's dot and "to do" count), each card's topics below (the Maintenance plan, Indexes worth reorganising, Tuning report, Memory and the rest), then Decisions, Recent changes and What changed?. One overview read per database open, owned by the instance's layout. Arrangement 2, as SQL Server is built (instance, SQL Server Agent with the maintenance plan as a topic of its own, database, tables, indexes, queries), and the switch between the two, are recorded as intent. Open: whether the six-card grid stays on the database page. |
| **5y. AI client, SQL agent and skills** (2026-11-25) | `docs/phase5y-contract.md`: the Anthropic client (official Go SDK, nothing read from the environment, a free key check, refusal fallbacks, plain-word errors); the API key in Windows Credential Manager under the install's target, never in the case file or sent back to the browser, only its hint kept; a model picked from a short list (Claude Opus 5.5 by default) and a test message; the SQL agent, one question in and one answer out, with `read_skill` and `save_skill` as its only tools and no access to SQL Server yet; skills as SKILL.md documents (name, description, Markdown) in three scopes (global, server, database), insert-only with who made each version, uploaded by the user or written by the agent as it learns; every ask logged in `ai_call`; app-wide AI and Skills screens from the top bar with one "Ask the agent" box. Built the same day; tested against a stand-in Anthropic server and a real Credential Manager round trip. No live call to Anthropic proven yet. |
| **Query page: views, other databases, TempDB** (2026-12-09) | `docs/troubleshooting-review-views.md`, the small parts of item 2, from a case study of a manual troubleshooting session; no contract of its own. The query page says three more things: TempDB per run of the plan in use, from QRY01's bar of 1,000 pages ("Other Disk IO" waits now name sorts and joins written to TempDB); the tables a query reads in another database, named in one sentence instead of "not found" rows, with no index offered on them (a plan that names one other database is a restored copy only when its tables are found here); and the changes made outside kakapo to an object the query uses (a view, function or procedure its text names, its own procedure, a table its plans read or an index of one) as events of a new kind `seen`, in "What changed" and on the chart. The page harvests the default trace first, as the database page does, so a view altered a minute ago is there. |
| **Worth looking at** (2026-12-09) | No contract of its own. A change counts only when it adds up: `TuningVerdict` keeps its ratio (1.25 x slower, 0.8 x faster) and also needs 10 seconds of CPU added or saved in total (the difference per run times the runs since the change); under that the verdict is "too small" ("Too small to matter"), on the query page, the tuning report and the Performance card's movers. The 10 seconds is Microsoft's figure: automatic plan correction acts when "the estimated CPU gain is higher than 10 seconds" (Microsoft Learn, Automatic tuning); Microsoft multiplies the difference by the runs of both plans, kakapo only by the runs since the change, which is stricter. WRK05's compile wait is Low under 60 seconds a day; the thread and memory poison waits are not lowered. The Performance card shows Critical, High and Medium and folds Low and Info behind one line with a count and a switch the browser remembers; on that card only Medium and worse count as things to do (`Severity.NeedsAttention`), so a card with only Low findings is green; checks that could not run stay in the checks list. A tile, day or trend figure judged the same says "same" or "As usual", not a percent. Known limits: soon after a change a real gain or loss reads "too small" until enough runs add up; the fold and the Medium-and-worse count are on the Performance card only, the other cards still count Low. |
| **Review step 1: the localhost guard and the preview token** (2026-12-09) | `docs/architecture-review-2026-12-09.md` sections 5.1 and 5.2; no contract of its own. kakapo answers only its own page on this machine (`internal/api/local.go`), and Apply runs only the change its preview showed: a preview carries a token, Apply sends it back, and a statement that differs now is refused with nothing run. The phase 1 route `query-store/apply` is gone. Tried in the app against a test server. Known limits: see "Built, not yet proven live". |

### Phase 1 pieces, as planned on 2026-11-03

Kept as history: the first brief that was split into pieces small enough for one agent. The `apply` route named
here has since been replaced by `fixes/query-store/apply` (`docs/phase1-contract.md`).

| Piece | Where | Done when |
|---|---|---|
| Credentials back | `service`, `cred` | `service.connect(serverID)` returns an open `*sql.DB` for a registered server, reading the SQL password from Credential Manager. |
| Read Query Store | `collect`, `store`, `domain` | `collect.QueryStoreOptions(db, database)` returns every column in section 3a; `domain` compares it to the target and names the drift; the snapshot lands in `db_query_store`. |
| Build and apply the fix | `domain` (statement builder, version-aware, drift-only, with tests), `collect` (execute, read back), `store` (`change` table) | The builder's tests cover: off on 2016, off on 2022, on with the default interval, on and matching (no statement). |
| API | `api` | `GET /api/servers/{id}/databases`, `POST .../databases/{db}/query-store/preview`, `POST .../apply`. |
| Card and preview | `web` | The server card expands to its databases; the line, the colours, the button, the preview dialog with the statement and the warnings, the result. |
