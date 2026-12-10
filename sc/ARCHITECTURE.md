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
  thing before the answer leaves, after the read was stored, so the case file keeps none. "Copy all" joins
  those blocks in `lib/handover.ts`, because the page shows a panel's fresh result before any card read
  carries it. Still worded in the browser: the decision row's block, the maintenance plan's, what the
  blocking page adds to the server's chain text (the chains it saw while watching, "As of"), and the build
  line the query, tuning and blocking pages put under theirs.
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
  key store and owns the key, the model, the test message and `AskAgent`, and logs every ask in `ai_call`. It
  lives in package `service` because its errors are `service` errors and `service` already imports `ai`.
- **`service.AgentReach`** is everything of kakapo the agent's tools can reach: today, reading skills and
  saving a skill the agent wrote. `*Service` satisfies it, and `main` passes the service in. It is a narrow
  interface `service` defines for itself where the AI meets it, as the review recommends (5.7); the only
  other one is `Busy` (`service/runs.go`).
- **Skills** are case-file data like any other and stay on `Service` (`service/ai.go`, lower half).

The agent has two tools, `read_skill` and `save_skill`, and no access to SQL Server.

Two rules hold whatever is built next:

- **No tool applies a fix.** The AI may read, and may draft a change that goes through the preview of
  section 4; only a person's Apply runs it. This is kept by what the tools can reach: `agentTools` is built
  from `AgentReach`, which has no way to change a SQL Server, never from `Service`.
  `service/ai_tools_test.go` lists what every tool and every method of `AgentReach` changes, and fails for a
  new one until its line is written.
- **A tool wraps something `service` already does.** The AI is a second face on the same code, not a second
  design. `ai.Tool` has nothing of Anthropic's in it, so another face (an MCP server) can offer the same
  records.

What the agent sends is pinned whole in `service/testdata/agent_request.json` (`TestAgentRequestIsPinned`): no
live call has proven it yet, so a change to the request is a deliberate update of that file.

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

### 8.5 An AI tool

A tool is one record in `agentTools` (`service/ai_tools.go`): name, description, input fields, `Run`.

1. Write (or find) the `Service` method the tool wraps. It reads, or it writes to the case file, or it
   drafts a change for the fix preview. It does not change a SQL Server.
2. If the tool needs something `AgentReach` does not have, add that method to `AgentReach` and write what it
   changes in `agentReachChanges` (`service/ai_tools_test.go`).
3. Add the record to `agentTools`. Describe the fields with `ai.Text` and `ai.OneOf`, and list every field
   in `Required`, as both tools do today: the tools are sent strict, with no field the record did not name.
   `Run` returns the text the model reads; an error is told to the model and the
   ask goes on. Note what the tool did in `agentUse` if the answer or the `ai_call` row should show it.
4. Write what the tool changes in `agentToolChanges`, give it an input in `TestNoAgentToolAppliesAFix`, and
   update the pinned request on purpose: `KAKAPO_UPDATE_GOLDEN=1 go test ./internal/service -run
   TestAgentRequestIsPinned`, then read the diff of `testdata/agent_request.json`.
5. Nothing that names a client leaves the machine: the model is told "this server" and "this database".

The loop (`ai/agent.go`) is not touched.

## 9. Tests and checks

| What | How |
|---|---|
| Everything | `.\check.ps1`: in `web` the lint (`oxlint`), the test and the build (`tsc -b`, then vite), then `go build ./...`, `go vet ./...`, `go test ./...`. It stops at the first step that fails |
| Judgement and statements | `domain` unit tests with fixed facts |
| Routes | `api` tests against a real store and no SQL Server (a server that cannot be reached answers 502) |
| Cards | Every card has a reader (`service/card_test.go`); a stored report never changes a card's colour (`domain`); a card read is stored only on change, also after the file is reopened and on a file that held reads before (`store/card_test.go`) |
| The AI | `ai` and `service` tests against a stand-in for Anthropic on this machine; none reaches Anthropic. The loop's limits in `ai/agent_test.go`, rule 3 in `service/ai_tools_test.go`, the request pinned in `service/ai_pinned_test.go` |
| A real server | Live tests in `collect` and `service`, skipped unless `SQLMONITOR_TEST_HOST` (and usually `SQLMONITOR_TEST_DB`) is set; each phase's own switch (`SQLMONITOR_TEST_5W`, `SQLMONITOR_TEST_TOKEN`, ...) is named in its test |
| Screens without a server | Mock mode (section 6) |
| A finding's Copy text | `domain/handover_test.go`; on a real server, `service/handover_live_test.go` (every finding sent has its text; no stored card read or report has one, as far as that server has findings in them) |
| The frontend's one test | `npm test` in `web` (`node --experimental-strip-types --test scripts/handover.test.ts`): what the page still words about Copy, and the two rules it shares with Go's text, pinned with the same cases |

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
