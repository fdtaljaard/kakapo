# kakapo: architecture

How the code is built and how to add to it. What kakapo is for and what is in or out is in
[SCOPE.md](SCOPE.md); what is built and what comes next is in [ROADMAP.md](ROADMAP.md); how the screens look and
read is in `../DESIGN.md` and `../PRODUCT.md`. The phase contracts under `docs/` are the history of each
feature: read the one a file's comments name when you change that file.

This document describes the code as it is. Where a review has planned a change, it says so and names the step
of `docs/architecture-review-2026-12-09.md` section 11 that replaces it. Whoever does that step updates this
file in the same change.

## 1. One picture

```
kakapo.exe (Go module "sqlmonitor")
  cmd/sqlmonitor    main: flags, the data file, the listener on 127.0.0.1, the Edge app window
  internal/api      HTTP JSON routes, the localhost guard, the embedded UI, the presence stream
  internal/service  use cases: the only thing api calls
  internal/collect  everything that talks to SQL Server: reads, and the statements of fixes
  internal/domain   the model and every judgement: facts in, findings, previews and texts out. No I/O
  internal/store    the DuckDB case file: schema, the one writer, queries
  internal/cred     Windows Credential Manager: SQL passwords and the AI key
  internal/ai       the Anthropic client, the agent's loop and the tool record; the only importer of the SDK
  web               React + TypeScript; web/dist is embedded into the exe by web/embed.go
```

A read goes: route in `api` → one `service` method → `collect` reads facts from SQL Server → `domain` turns
facts into a card, findings or a page → `store` keeps what was read → JSON to the browser.

## 2. The rules the parts keep

1. **Imports point one way.** `domain` imports only the standard library. `collect` and `store` import only
   `domain`. `service` imports all of them. `api` imports `service` and `domain`. Nothing imports upward.
   (One stray: `api/progress.go` imports a type from `collect`; it moves to `domain` when next touched.)
2. **`domain` has no I/O.** No SQL connection, no file, no clock: the time comes in with the facts
   (`ServerNow`). So every judgement and every statement builder is tested with fixed facts, without a server.
3. **`service` is the only entry point.** A route parses, calls one `Service` method, maps the error kind to a
   status (`statusFor` in `api/api.go`) and writes JSON. The AI is a second type in the same package
   (`service.AI`, section 7); its tools call the same `Service` methods, through `AgentReach`.
4. **Reads never change the server. Writes go only through a fix** (section 4).
5. **One writer.** Every insert, update or delete in `store` takes the store's one mutex. Migrations are a
   list in `store/store.go`, applied in order, once each, additive only. The audit tables (`baseline`,
   `baseline_read`, `action_log`) are append-only and a test asserts it; `skill_version` is insert-only too.
   A card read is stored only when it differs from the last stored read of that card of that database
   (`store.KeepCardRead`, by `domain.CardReadFingerprint` over everything a read stores); a read that is the
   same moves that row's `seen_at` and adds nothing. No stored read is deleted.
6. **No secret in the case file.** SQL passwords and the AI key go to Credential Manager through `cred`; the
   file keeps only a hint of the key.

Errors: `service.Error` carries a `Kind` and a message a person can read. `KindInvalid` is 400, `KindNotFound`
404, `KindConflict` 409, `KindUnreachable` 502; anything else is 500.

## 3. Reading SQL Server safely

Every batch `collect` sends:

- starts with `safeSession` (`SET LOCK_TIMEOUT 10000; SET DEADLOCK_PRIORITY LOW;`), set per batch because the
  connection comes from a pool. Two reads have their own preamble on purpose (the CHECKDB run and the progress
  poll);
- is tagged `/* kakapo */` (`collect.Tag`, `collect.TagStatements`), so kakapo's own reads never show up as
  costly queries;
- runs under a context with a timeout the service sets.

A read that fails is reported and skipped: the card says which check could not run and why, and the rest of
the card still shows. `service.connect` opens a connection per call and closes it; there is no connection kept
between calls yet.

## 4. Changing the server: the fix pattern

Preview, confirm, apply, read back, log. In code:

1. **Preview.** `Service.PreviewFixWithOptions` reads the facts now and `domain` builds a `FixPreview`: the
   current and target values, the exact statement, the rollback, warnings, inputs, and a `token`
   (`domain.PreviewToken`, a hash of the fix id, database, statement and rollback).
2. **Confirm.** The person reads the preview in the fix dialog and clicks Apply. The dialog sends the options
   the preview echoed and its token.
3. **Apply.** `Service.ApplyPreviewedFix` reads the facts again and rebuilds the statement. If its token
   differs from the one sent, nothing runs and the answer is 409: the dialog shows the preview as it is now.
   Without a token the answer is 400 before anything is dialled.
4. **Read back.** The fix reads the value from the server after the statement ran and reports what it is now.
5. **Log.** A row in `change` (the statement, the rollback, the read-back), and a started and an ended row in
   kakapo's own `action_log` (`startAction`, `endAction` in `service/audit.go`).

A fix is declared in `domain.FixDefs` (id, title, scope, the check it answers). 41 of the 54 register how they
are prepared and applied with `registerFix` or `registerLongFix` from their own file's `init()`
(`service/fixreg.go`). The other 13 (Query Store, ten Setup settings, the two backup-schedule fixes) are
branches inside `prepareGenericFix` and `applyFix` in `service/setup.go`; they move to the registry when next
touched.

A **long fix** (CHECKDB, an index, statistics, a batch) runs in the background: apply answers at once with a
pending run, the dialog polls it, and a completion check reads the outcome from the server if the connection
was lost (`service/runs.go`).

The token ties what runs to what was shown. It does not prove that a person clicked. That rule is kept
another way: the AI has no tool that applies a fix (section 7).

## 5. What the exe serves, and to whom

`api.App` wraps the routes and the presence stream in `api.LocalOnly` (`api/local.go`): a request is let in
only when its `Host` is `127.0.0.1`, `localhost` or `::1`, and an API request only when its `Origin` (if sent)
names that same host and its `Sec-Fetch-Site` (if sent) is `same-origin` or `none`. A program without a
browser sends neither header and is let in. The listener itself binds to 127.0.0.1 only.

`/api/events` is a Server-Sent Events stream that carries only keep-alive pings: it tells the exe a window is
open, and the exe stops when the last window has been gone for ten seconds. Data is not pushed over it: a live
sample is one request that answers when the sample is done.

## 6. The frontend

- **Routes** are in `web/src/App.tsx`; every page under an instance is a child of `InstanceLayout`, which owns
  the navigation tree and the one overview read per database. Paths are built in `lib/paths.ts`.
- **Clients.** `api.ts` holds `request`, the shared types and the core client; each feature has its own
  `api-<feature>.ts`. Types are written by hand to match the Go JSON.
- **Mocks.** `VITE_MOCK_API=1 npm run dev` serves fixtures from `api.mock.ts` and the `api-<feature>.mock.ts`
  files listed in `featureMocks`. Production builds carry no mock code. Every client has a mock except the
  presence stream (`/api/events`), which answers 502 in mock mode and is ignored. A mock's switches are
  `localStorage` keys named at the top of its file (`mock.aiNoKey`, `mock.memoryFails`, ...).
- **A read from the server** that a screen simply shows (loading, ready, failed, try again) goes through
  `hooks/use-async.ts`: `useAsync(read, deps)` gives `{ load, reload, set }`, and a failure carries the
  server's status so a screen can tell "no such thing" from "could not read". Four reads keep their own
  code because they keep the last answer on screen while a newer one is read: the card
  (`use-card-detail.ts`), the overview (`use-overview.ts`), the load strip (`use-load.ts`) and the What
  changed? list (`screens/changes.tsx`). The fix dialog's steps are a wizard, not a read.
- **The fix dialog** (`components/fix-dialog.tsx`) has no per-fix code: it draws whatever the preview carries.
- **A finding** is drawn by `components/finding-card.tsx` for every card. Its Copy text is not built here:
  Go writes it (`domain/handover.go`, `Finding.Handover`) and the page copies it. The service puts it on every
  finding it sends (a card's list, the deadlock report, the blocking history, the CHECKDB room) as the last
  thing before the answer leaves, after the read was stored, so the case file keeps none.
- **Every Copy text is written in Go** and the page copies what it was given, so a page's text is the same
  on screen, in a pasted mail and as the AI's page context (section 7). The database page has a text too,
`Overview.Handover`, with no Copy button: it is what that page hands the assistant. Beside a finding's: the decision
  row's (`Decision.Handover`, on the database page's answer), the maintenance plan's
  (`MaintenancePlan.Handover`, on the Upkeep card's answer, after the read was stored), and the texts of the
  query, tuning, blocking, memory and index pages, each ending with when it was read and the build where the
  page says them. The page still does three things, none of them wording. It joins blocks kakapo wrote:
  "Copy all" (`lib/handover.ts`), because the page shows a panel's fresh result before any card read
  carries it, and the decision row (`decisionCopyText`), which adds what the server wrote for a record made
  since the page was read (`DecisionRecord.Handover`) and leaves out a record the block already carries. It builds a fix preview's Copy script from the statement and the
  rollback. And the blocking page adds the chains it saw while watching (`blocking-text.ts`, `seenText`):
  those exist only in the page, which polls, and kakapo keeps none of what a watch saw. The words the
  Maintenance plan row shows on screen (`lib/plan-words.ts`) are also said in the plan's text; the two are
  pinned with the same cases, as the finding card's two rules are.
- **The card page** (`screens/card.tsx`) is a frame, the same for every card: header, findings, checks, the
  fix dialog. What one card adds is its kit, one file per card in `src/cards` (`CardKit` in `cards/kit.tsx`),
  picked by the card's id in `cards/index.ts`. The frame names no card, fix or check, and a kit imports
  nothing from the frame.
- **The dev server** proxies `/api` to `localhost:7331` and must keep the page's `Host` (`changeOrigin: false`
  in `vite.config.ts`), or the guard of section 5 refuses its POSTs.

## 7. The AI

Phase 5y, as reshaped by step 3 of the review (2026-12-09):

- **`internal/ai`** is the only package that imports Anthropic's SDK. `ai.Client` makes the calls;
  `ai.Client.Agent` runs the loop for one question over a list of `ai.Tool` records and knows no tool by name.
  The client calls Anthropic and nothing else: the address is never read from the environment or a setting,
  and only tests point it at a stand-in (`ai.Endpoint`).
- **`service.AI`** is the AI as its own type beside `Service`, built in `main` (`service.NewAI`). It holds the
  key store and owns the key, the model, the test message, the ask (`Ask`) and the conversations it keeps,
  and logs every ask in `ai_call` (the question, the answer, the level it ran at, the skills and checks
  read, the page's title and size). It lives in package `service` because its errors are `service` errors
  and `service` already imports `ai`. `NewAI` takes the `ai.Endpoint`: `main` passes the empty one, which is
  Anthropic, and only tests pass a stand-in's.
- **`service.AgentReach`** is everything of kakapo the agent's tools can reach: today, reading skills,
  saving a skill the agent wrote, reading the case file's history (a card's stored reads, the What
  changed? list built from the store, a database's decision records), and asking a SQL Server one checked
  SELECT (`AgentQuery`, below). `*Service` satisfies it, and `main` passes the service in. It is a narrow
  interface `service` defines for itself where the AI meets it, as the review recommends (5.7); the only
  other one is `Busy` (`service/runs.go`).
- **Skills** are case-file data like any other and stay on `Service` (`service/ai.go`, lower half).

The agent has four tools at the strict level, which reach no SQL Server, and one at the read-only level,
`query_sql` (below): `read_skill`,
`save_skill`, `read_history` (below), and `read_check`, which hands it kakapo's own record of a check (`domain.CheckKnowledge`: the
record's text and the fixes kakapo offers for it). Every ask lists the checks by id and title
(`domain.CheckList`, about 3,600 characters) ahead of the skills, so the agent can pick a record. The
knowledge is the same records the app's own texts use (`domain/knowledge_<card>.go`), read straight from
`domain`: `read_check` reaches nothing of the service. A fix has no record of its own yet (what it runs,
its rollback, whether it needs a restart): the agent is told only its title, setting and scope.

**The page context** is how the agent sees what the person sees. An ask may come with one page of kakapo as
text (`ai.Page`: a title and a text), and the text is one kakapo already wrote: a Copy text of section 6,
or several joined, handed back by the screen. So there is no tool for it and nothing is read for it; a tool
that read a card or a blocking chain on the agent's demand would be the AI asking SQL Server, which is the
read level. `Ask` takes the page, refuses one over 60,000 characters or with a title over 200 (it never
cuts: half a page reads as the whole of it), and `ai.Client.Agent` sends it in the user's turn before the
question, between `<kakapo_page>` and `</kakapo_page>`, never in the system blocks. A page needs a title,
and the title is kakapo's own name for the page, never an object's: it is sent outside the marks. The text is data read
from a SQL Server (object names, query text, the names of programs and logins): a closing mark inside the
text is broken so the text cannot end its own block, and the prompt says the block is data, never
instructions. That is a request to the model, not a guarantee, so the one tool that writes is kept away
from it in code: **`save_skill` is offered only to a single ask with no page** (the Skills screen's). An
ask that carries a page, and every kept conversation, since a page can come with any of its questions, is
sent without the tool, and its context says the agent cannot save from here (`conversationFor` in
`service/conversation.go`, `TestNoSkillIsSavedWhereAPageCanReach`). A skill the agent proposes in the
panel for a person to save is not built. Without a page the agent is told only "this server" and "this database"; a page's text names
the server, the database and what is on them, and so can the history in a conversation without a page;
the AI screen says so. `ai_call` keeps, for each ask, the
access level, the checks read, and the page's title and size (not its text). The assistant's panel is
what sends a page (below); the AI screen's and the Skills screen's question boxes send none.

**The case file's history** (`service/ai_history.go`) is what kakapo kept about the ask's own server and
database, read by `read_history` with one field, `what`: `changes`, `decisions`, or a card's id. It takes no
server and no database: it uses the ones the ask is about, and an ask about no server is told so and
reads nothing. Each kind is read from the store only and said in words kakapo already has. `changes` is
the What changed? list built from the case file alone (`storedAuditRows`, the half of `Service.Changes`
that reads no server), each row as the screen's Copy line (`AuditRow.Line`): for a database's question the
server-wide rows and that database's own, never another database's; for a question about the server as a
whole, every row, as the What changed? page it is asked from lists them. `decisions` are the database's decision records
(`Service.Decisions`), each as the decision row says it (`domain.DecisionHistoryLine` over `RecordLine`).
A card's id gives that card's stored reads of the database (`store.CardReads`): each read's head as the
database page's text says a card (`domain.CardReadHead`), the newest read's findings as their full blocks
(`FindingHandover`, written at read time, so the case file still keeps no Copy text) and the earlier
reads' as their first lines. A block names the database as its place, without the server (its own name is
read live, and nothing is read live here), but a finding about the server itself names it as its object,
and a change's line names it where kakapo's own log wrote it ("... on SQL01"). So the history names
the server, the database, its objects and the logins and machines involved, as a page's text does, and
the strict level's words on the AI screen say so. The context of an ask that has the tool says what it
reads and that it is what was found then (`historyWords`). An ask about the server with no database sees the whole change list and is told, for a card's reads or the
decisions, to start a new conversation from that database's page.
One call returns at most 20,000 characters, its "left out" line included, and 60 changes, 20 decisions
or 8 reads, newest first, in whole items, and says what it left out. The text comes partly from a SQL Server and from people (object
names, logins, notes typed with a decision), so the tool is offered **exactly where `save_skill` is
not**: every kept conversation and a single ask with a page. The single ask with no page, the Skills
screen's, can save and cannot read the history; no request carries both (`conversation.tools`,
`TestNoSkillIsSavedWhereAPageCanReach`). The answer and `ai_call` (`history_read`) say what was read.

**A conversation** (`service/conversation.go`) is a run of questions and answers kakapo keeps, so the
person can go on from an answer. The server keeps it, in memory, under an id it makes: the browser sends
the id and the next question and never an earlier turn, so nothing a page holds can rewrite what was said.
Its place (server and database), access level, list of skills, context text and tools are fixed when it
starts, which is also what keeps the request's first part the same and cached; a question from another
place or after the level changed is refused with words that say to start a new one. It is append-only: an
ask that fails or is stopped adds nothing, one question runs at a time, and at 40 questions or 200,000
tokens the next is refused, never trimmed. A page equal to the last one sent is not sent again (the server
compares, not the browser). kakapo keeps eight, drops the one unused longest, and keeps none past its own
exit: `ai_call` still logs each ask, without a conversation's id. `ai.Conversation` holds the turns as
Anthropic wants them back, thinking blocks included, and `ai.Client.Agent` writes to it only when an ask
ends in an answer.

**The answer is streamed.** Every call to Anthropic streams (`send` in `ai/client.go`), so a long answer
cannot run into a request timeout, and `ai.Progress` hands on each piece of text as it is written. Text
written before a tool call is a note, not the answer: the loop says so (`Reset`) and the page drops it. A
reply that changed model part-way (a `fallback` block) is sent back without the thinking and tool calls
before that block, and such tool calls are not run (`turnOf`, `lastFallback`). `POST /api/agent/ask/stream`
answers as server-sent events, one JSON object each: `text`, `reset`, `step` (what the agent is doing, in
kakapo's words), and last `done` with the whole answer or `error` with the words. An ask refused before
anything was written is answered as plain JSON with its status, as `POST /api/agent/ask` answers every
ask. Closing the request stops the ask.

**The assistant's panel** is the help icon in the top bar of every page (`components/page-shell.tsx`,
`assistant-panel.tsx`, `assistant-provider.tsx`, `lib/assistant.ts`). It opens beside the page from the
large breakpoint up and over it on a narrower window, and opening it sends nothing. A screen says what it
shows with `usePageText(title, text)`: the title is kakapo's own name for the page and the text is one
kakapo wrote (section 6); nothing is read from the screen itself, and a screen with no such text registers
nothing. The panel names the page above the question box each time it will be sent and lets the person
take it off; "Explain this page" asks a question the server words (`explain`, `explainQuestion`). On a page
about another server or database the next question starts a new conversation. An answer is drawn as the
Markdown the agent writes (`components/answer-text.tsx`, on the Skills screen too; `react-markdown` with
`remark-gfm`), under rules kept in `lib/answer-markdown.ts` because an answer is built from text that comes
from a SQL Server and from people: an image is not drawn (drawing one fetches its address), a link is its
words with the address beside them and cannot be clicked, and HTML in an answer is never HTML. The person's
own question stays plain text. What registers what:

| Screen | Title | Text |
|---|---|---|
| A card | the card's title | the card's head, every finding's block and the maintenance plan's text when the card carries it (`cardPageText`, a join) |
| The database page | Database overview | `Overview.Handover` (`overviewHandover` in `domain/handover.go`): the state, the red flags, each card's answer, the plan's state, each decision's block |
| Blocking | Blocking | the Copy text, with the chains seen while watching |
| A query, the tuning report, Indexes, Memory, Memory of one database, Changes | its name | its Copy text |
| The instance page, Home, the AI and Skills screens, the forms | | nothing |

**The access level** (`ai/access.go`) is how far the AI may reach: strict read-only (only what kakapo
holds), read-only (also reads SQL Server through kakapo), full access (also drafts a change for a person's
Apply). Every tool's record says the lowest level it needs, and `offeredTools` (`service/ai_tools.go`) hands
the model only the tools the level allows: this is the one place the level is applied. A tool that says no
level is offered at none. The level is each server's own (the owner, 2026-12-11): a column of the server's
row (`server.ai_access`, so it goes when the server does), read by `AI.access` and set by `SetAIAccess`
(`PUT /api/ai/access` with the server's id). Raising one server raises no other; a question about no server
is strict. Nothing saved, or a saved value that is not a built level, is strict. Strict and read-only are
built, in two steps (system only, then system and schema): `SetAIAccess` refuses full access, so a server never holds a level whose tools arrive later without
anyone choosing them. A kept conversation holds the level it started at and is refused once its server's
level changes. The words the AI screen shows for each level (what the AI sees, what leaves
the machine) are in `ai.AccessLevels` and must stay true of what is built.

Two rules hold whatever is built next:

- **No tool applies a fix.** The AI may read, and may draft a change that goes through the preview of
  section 4; only a person's Apply runs it. This is kept by what the tools can reach: `agentTools` is built
  from `AgentReach`, which has no way to change a SQL Server, never from `Service`.
  `service/ai_tools_test.go` lists what every tool and every method of `AgentReach` changes, and fails for a
  new one until its line is written.
- **A tool wraps something `service` already does.** The AI is a second face on the same code, not a second
  design. `ai.Tool` has nothing of Anthropic's in it, so another face (an MCP server) can offer the same
  records.

**Asking the SQL Server** (`service/ai_query.go`, item 6) is `query_sql`: the agent writes one SELECT and
kakapo decides whether it runs. The AI never holds a connection; the statement goes through
`Service.AgentQuery` on kakapo's own connection to the ask's server, in the ask's database. The owner's rule
is that no row of a client's table and no statistics histogram leaves the machine, and "system views only"
does not give that by itself (they also hold password hashes, credentials and histograms), so there are two
checks and either refuses:

- `domain.CheckAgentStatement` (`domain/agentsql.go`) reads the text: one SELECT, no comment, variable or
  temporary table; every view or table function after FROM, JOIN, APPLY or a comma must be on kakapo's
  list (`agentSysObjects`, `agentMsdbObjects`) and named with its schema; every function called must be on
  `agentFunctions` (`LOGINPROPERTY` and `CERTPRIVATEKEY` are why that is a list of what is allowed); only
  the ask's database, master, msdb and tempdb may be named. What it does not know it refuses by name.
  It must see every keyword SQL Server sees, so it reads narrowly: a number is read by SQL Server's own
  greedy rule (`1.`, `1.e5`, `1e` and `1e+` are numbers to it) and a letter straight after one is refused
  (SQL Server reads `1FROM` as `1 FROM`); outside a string or a quoted name only plain ASCII is read; the
  words that end a FROM list are reserved words only (`WINDOW` can be an alias, so it is not one of
  them). As a second net, two rules hold wherever a name stands: a name with `sys`, `dbo` or an empty
  part names an object and must be on the list, and a bare name that begins with `sys` is refused
  (SQL Server finds its old system tables, `syscomments` and `syslogins` among them, with no schema).
- `domain.CheckAgentPlan` reads the estimated plan SQL Server gives for the same bytes
  (`SET SHOWPLAN_XML ON`, which runs nothing): exactly one statement, a plain SELECT, no object with a
  schema other than `sys` (or a listed table of msdb's `dbo`), no other database, no function of the
  database, no remote operator, and nothing that names SQL Server's own function for a login's
  password hash (how `sys.sql_logins` reads it). This is what catches a table reached through a view, a synonym or a
  subquery the text check misread. It cannot tell a harmless system view from a sensitive one: only the
  list can.

Each entry of a list has a group, as the owner split it: *system* (SQL Server about itself, and objects by
name and size) runs without asking; *schema* (columns, keys, constraints, the code of views and procedures)
asks the person first, each statement (below). Which views are in which group was put to the owner and confirmed (2026-12-11): names, sizes,
indexes, query text and plans are system; it is one field a view to change. `collect.RunAgentStatement` does the plan and the run on one pinned connection that is thrown away
afterwards, fails closed if SQL Server answers the plan's question with anything but a plan, and runs under
`LOCK_TIMEOUT 5000`, `DEADLOCK_PRIORITY LOW`, read uncommitted, 30 seconds (the statement is cancelled on
the server), 200 rows (the rest is not fetched), 4,000 characters a value and 20,000 in all; one question
runs at most 12 statements. Every statement is kept in `ai_statement` with its outcome (ran, refused,
failed), the reason, the rows and the time, never what came back; the answer carries them
(`AgentAnswer.Statements`) and the panel shows each one. What comes back is about the whole instance
(every database's name and backup history, every session's login and machine), which the level's words on
the AI screen say. Like `read_history` it is never offered beside `save_skill`.

**A schema statement asks first.** The owner's option (2026-12-11) is a level of its own between
read-only and full access, `ai.AccessReadSchema` ("Read-only, system and schema"), with no tool of its
own: it widens what `query_sql` may do, which `levelsThatWidenATool` in the tests writes down.

- *The agent only proposes.* `Service.AgentQuery` never runs a statement of the schema group. Its
  `SchemaRule` says whether one is put to the person (outcome `asked`, kept in `ai_statement`) or refused:
  refused on a server at the system-only level, in an ask that is not a kept conversation (there is
  nowhere for the answer to come back), and when one already waits. The conversation holds at most one
  (`conversation.pending`), by an id kakapo made.
- *Only the person runs.* Run in the panel sends an ask with `run` set to that id and nothing else that
  is used: the statement is the one kakapo kept, the question is kakapo's own words
  (`allowedQuestion`), no page rides along. `AI.Ask` refuses everything it can refuse first (level, key,
  conversation, length, the busy lock), then runs the statement through `Service.RunAllowedStatement`,
  which is not on `AgentReach`: the tools are handed `AgentReach`, so nothing they hold can run one. It
  takes the same path as any statement (`agentStatement`: both checks, the limits, the log), so allowing
  a statement does not widen what it may read. A value of such a statement keeps its line ends (a
  comment in code ends at one) and may be 16,000 characters.
- *What it returned is data.* It goes to the model in the user's turn as its own block (`ai.Read`,
  between `<kakapo_result>` marks, a closing mark inside it broken), never in the question, so
  `ai_call` keeps kakapo's words and never the code.
- *It lapses.* Any other question drops the waiting statement (`lapsed`); Don't run drops it
  (`declined`, `POST /api/agent/decline`). If the statement ran and the call to Anthropic then failed, it
  stays allowed for another Run. A statement whose run is refused or fails is dropped and the person is
  told why.

What the agent sends is pinned whole in `service/testdata/agent_request.json` (`TestAgentRequestIsPinned`),
the same ask sent with a page in `agent_request_page.json` (which has `read_history` in place of
`save_skill`), the same on a server set to read-only in `agent_request_read.json` (one more paragraph
of context and `query_sql`), and with the schema option in `agent_request_read_schema.json`: no live call has
proven any of them yet, so a change to the request is a deliberate update of those files. Both ask for a stream
and carry two cache marks: one on the second system block, and the request's own (`cacheTail`), which
caches up to the last block sent so a conversation's next question reads what was said from the cache.

## 8. How to add things

Each recipe was checked against a commit that did it. Names are files and functions, not line numbers.

### 8.1 A check (a finding on an existing card)

1. `domain/knowledge_<card>.go`: one record in the card's list (id, card, title, question, owner, then-check, and
   what kakapo knows: the rule in plain words, why it matters, and its sources). A source is a Microsoft page that
   was opened (`learn`, with its address), a published script the check was taken from (`published`), or kakapo's
   own reasoning in a sentence (`ours`); a test refuses a check without all three parts. `Checks` in
   `domain/finding.go` joins the cards' lists, and a test pins their order, which is the order of the checks list
   on screen.
2. `collect/<card>.go`: read what the check needs into the card's facts struct. The query is a constant that
   starts with `safeSession`; a read that fails sets the facts' error text for that read, it does not fail the
   card. A new read function is called from the card's `read<Card>Facts` in `service`, which both the card
   page and the overview use.
3. `domain/<card>.go`: in the card's build function, judge the facts and add the finding through the card's
   builder (`add`, with its rank or severity, when, effort, the finding sentence, why, do this and evidence), and mark
   the check skipped when its read failed (`skip`). The why is `fromRecord` unless this case needs its own words.
   Every card's builder embeds `findingBuild` (`domain/finding.go`), which holds the findings, the skips and the
   checks list; a check id the catalogue does not have stops the build at once. The threshold is a named constant with its source in the comment
   beside it: a number without a source does not ship (SCOPE rule 2).
4. Tests: `domain/<card>_test.go` with fixed facts (fires, does not fire, skipped). A live test, switched on by
   `SQLMONITOR_TEST_HOST` and `SQLMONITOR_TEST_DB`, when the read is new.
5. The frontend needs nothing: the finding card draws any finding. Add to `api.mock.ts` so the screen can be
   seen without a server.

If the finding ends in a fix, set its fix id in the builder call and see 8.2. If it ends in Investigate, see
8.4.

`Check.Text()` renders a record as plain text (question, rule, why, then-check, sources). It is the one
rendering for Copy, a glossary and the AI's knowledge tool; nothing calls it yet.

### 8.2 A fix

1. `domain/fix.go`: an id constant and one entry in `FixDefs`.
2. `domain/<name>_fix.go`: the facts the fix needs, and a pure function that builds the `FixPreview` (changes,
   statement, rollback, warnings, inputs with defaults under SCOPE rule 5) and refuses what must be refused.
   Unit tests with fixed facts.
3. `collect/<name>.go`: read those facts; run the statement; read the result back.
4. `service/<name>_fix.go`: `prepare` (read, build into `g.preview` and `g.fix`) and `apply` (run, read back,
   write the change row), registered in `init()` with `registerFix`, or `registerLongFix` with a timeout and a
   completion check when it can run for minutes.
5. Offer it: the card's `Available<Card>Fixes` in `domain` (`AvailableFixes` for Setup) puts it in the card
   detail's `fixes`, with the options a finding gives it (its table, its index, its session). A fix that creates something on the server comes with its remove fix.
6. The frontend needs nothing: the dialog is driven by the preview. Add the preview and result to the mocks.
7. The statement must be the same for the same facts: no clock value finer than the server's date and nothing
   random, or the preview token of section 4 refuses every Apply. `TestPreviewTokenLive` checks this on a
   real server.

### 8.3 A card

One table on each side: `cardRegistry` in `service/cardreg.go` (card id to the function that reads and builds
that card) and `cardKits` in `web/src/cards/index.ts` (card id to what its page adds). The card page and the
database page both go through the first: `CardDetail` runs one reader, `Overview` loops over `domain.CardDefs`,
and `readCard` is the only place a card read is stored.

1. `domain/overview.go`: an entry in `CardDefs` (id, title, question). The order there is the order on the
   database page.
2. `domain/<card>.go`: the facts struct and `Build<Card>Card(facts, def)` returning the card, its findings and
   its check statuses, through a builder that embeds `findingBuild`; `domain/knowledge_<card>.go` for its
   checks, joined into `Checks` in `domain/finding.go`; and a field on `CardDetail` if the card carries
   something of its own.
3. `collect/<card>.go`: the reads.
4. `service/<card>.go`: a reader, `read<Card>Card(ctx, s, run, def)`, registered in the file's `init` with
   `registerCard`. It reads, builds and returns the `CardDetail`; it does not store. What another card or the
   database page needs from this read goes on `cardRun` (the storage facts, the upkeep facts, the backup facts
   read once), never a second read of the server.
5. `web`: the card in `navCards` (`lib/nav-topics.ts`), a kit in `src/cards/<card>.tsx` and its line in
   `cards/index.ts`, types in `api.ts`, and the mocks. A card with nothing of its own needs an empty kit.

`TestEveryCardHasAReader` fails when a `CardDef` has no reader or a reader has no `CardDef`. In `web`,
`cardKits` is typed by `CardID`, so a card without a kit does not compile.

### 8.4 A page

1. `domain/<page>.go`: the page's type and the function that builds it from facts, with its first sentence
   (the answer comes first, `../DESIGN.md`).
2. `collect/<page>.go`: the reads. `store/<page>.go` and a migration in `store/store.go` only if the page
   keeps something.
3. `service/<page>.go`: one method per read or action.
4. `api/<page>.go`: a `<page>Routes(mux, svc)` function, called from `Handler` in `api/api.go`.
5. `web`: `api-<page>.ts` (client and types), `screens/<page>.tsx`, the route in `App.tsx`, the path in
   `lib/paths.ts`, a topic in `lib/nav-topics.ts` so the tree leads to it, and `api-<page>.mock.ts` added to
   `featureMocks`.
6. If the page has a Copy text, written in Go as every one is, the screen registers it for the assistant:
   `usePageText(title, text)` (`lib/assistant.ts`), under a title in kakapo's own words, never an object's
   name. Add the page to the table in section 7. A page with no such text registers nothing.

### 8.5 An AI tool

A tool is one record in `agentTools` (`service/ai_tools.go`): name, access level, description, input
fields, `Run`.

1. Write (or find) the `Service` method the tool wraps. It reads, or it writes to the case file, or it
   drafts a change for the fix preview. It does not change a SQL Server. Knowledge that is compiled into
   the program is read straight from `domain`, as `read_check` does: that needs no method at all.
2. If the tool needs something `AgentReach` does not have, add that method to `AgentReach` and write what it
   changes in `agentReachChanges` (`service/ai_tools_test.go`).
3. Add the record to `agentTools`, with the lowest access level it needs (`Access`): strict for what
   kakapo already holds, read for anything that asks SQL Server, full for a drafted change. The first tool
   of a level that is not built yet fails `TestAccessLevelsMatchTheTools` until the level is marked built
   in `ai.AccessLevels`; read that level's words again when you do, they are what the user is told.
   Describe the fields with `ai.Text` and `ai.OneOf`, and list every field
   in `Required`, as every tool does today: the tools are sent strict, with no field the record did not name.
   `Run` returns the text the model reads; an error is told to the model and the
   ask goes on. Note what the tool did in `agentUse` if the answer or the `ai_call` row should show it.
4. Write what the tool changes in `agentToolChanges`, give it an input in `TestNoAgentToolAppliesAFix`, and
   update the pinned requests on purpose: `KAKAPO_UPDATE_GOLDEN=1 go test ./internal/service -run
   TestAgentRequest`, then read the diff of `testdata/agent_request.json` and of
   `testdata/agent_request_page.json` (the same ask sent with a page: the two differ in the user's turn and in
   what a page can reach: no `save_skill`, `read_history` in its place, and the context's words saying
   both).
   The first tool above the strict level also comes with a test that an ask at strict does not carry it
   in the request: until such a tool exists, the level is tested as a function (`offeredTools`) and not
   where `AskAgent` applies it.
5. Nothing that names a client leaves the machine: the model is told "this server" and "this database".

The loop (`ai/agent.go`) is not touched.

## 9. Tests and checks

| What | How |
|---|---|
| Everything | `.\check.ps1`: in `web` the lint (`oxlint`), the test and the build (`tsc -b`, then vite), then `go build ./...`, `go vet ./...`, `go test ./...`. It stops at the first step that fails |
| Judgement and statements | `domain` unit tests with fixed facts |
| Routes | `api` tests against a real store and no SQL Server (a server that cannot be reached answers 502) |
| Cards | Every card has a reader (`service/card_test.go`); a stored report never changes a card's colour (`domain`); a card read is stored only on change, also after the file is reopened and on a file that held reads before (`store/card_test.go`) |
| The AI | `ai`, `service` and `api` tests against a stand-in for Anthropic on this machine, which answers as a stream (`ai/aitest`); none reaches Anthropic. The loop's limits, the stream and a model change part-way in `ai/agent_test.go`, rule 3 in `service/ai_tools_test.go`, the request pinned in `service/ai_pinned_test.go`, a conversation's rules in `service/conversation_test.go`, the case file's history (each kind, the caps, no server, no other database) in `service/ai_history_test.go` against a store filled with neutral rows, the streamed route in `api/ask_stream_test.go` |
| A real server | Live tests in `collect` and `service`, skipped unless `SQLMONITOR_TEST_HOST` (and usually `SQLMONITOR_TEST_DB`) is set; each phase's own switch (`SQLMONITOR_TEST_5W`, `SQLMONITOR_TEST_TOKEN`, ...) is named in its test |
| Screens without a server | Mock mode (section 6) |
| A Copy text (a finding's, a decision's, the plan's, a page's) | `domain/handover_test.go`; on a real server, `service/handover_live_test.go` (every finding sent has its text, and so have the plan, each decision and the blocking page; no stored card read or report has one, as far as that server has findings in them) |
| The frontend's tests | `npm test` in `web` (node's own runner over `scripts/handover.test.ts`, `scripts/ask-stream.test.ts` and `scripts/answer-markdown.test.ts`): what the page still does about Copy (its joins, the card's page text for the assistant among them, and the Copy script), the three rules it shares with Go's text (a finding's object, the server machine's words, the maintenance plan's words), pinned with the same cases, the reader of the ask's stream cut at every place (`lib/ask-stream.ts`), and an answer's Markdown: drawn as elements, with no image, no link to click and no HTML (`lib/answer-markdown.ts`) |

On push and on a pull request GitHub runs the same script on a Windows runner (`.github/workflows/check.yml`
at the repository root). The live tests do not run there: nothing sets `SQLMONITOR_TEST_HOST`. `gofmt` is
not part of the check: nine older files do not pass it yet.

Test fixtures and examples use neutral names. The repository is public: no client's server, database or
person is named in code, tests or documents.

## 10. Not there

**Ruled out by SCOPE section 6:** microservices, a message broker, an ORM, a DI framework, user accounts, a
plugin system.

**Not there today, and the review recommends keeping it so:** interfaces over `collect` or `store`, `Service`
split into several services, a rules language for the knowledge, a data-fetching library in the frontend. Each
would add parts without a second consumer (SCOPE rule 1); the review's reasons are in
`docs/architecture-review-2026-12-09.md` sections 9 and 14. This is a recommendation, not yet a decision: how
far to take SOLID is open in ROADMAP.md section 3.

The known debts are in the same review, sections 5 and 6.
