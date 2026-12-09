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
  internal/ai       the Anthropic client and the agent's loop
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
   status (`statusFor` in `api/api.go`) and writes JSON. The AI's tools call the same methods.
4. **Reads never change the server. Writes go only through a fix** (section 4).
5. **One writer.** Every insert, update or delete in `store` takes the store's one mutex. Migrations are a
   list in `store/store.go`, applied in order, once each, additive only. The audit tables (`baseline`,
   `baseline_read`, `action_log`) are append-only and a test asserts it; `skill_version` is insert-only too.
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
  files listed in `featureMocks`. Production builds carry no mock code. The AI, skills, load and memory
  clients have no mock yet.
- **The fix dialog** (`components/fix-dialog.tsx`) has no per-fix code: it draws whatever the preview carries.
- **A finding** is drawn by `components/finding-card.tsx` for every card; its Copy text is built in
  `lib/handover.ts`.
- **The dev server** proxies `/api` to `localhost:7331` and must keep the page's `Host` (`changeOrigin: false`
  in `vite.config.ts`), or the guard of section 5 refuses its POSTs.

## 7. The AI

As built (phase 5y): `ai.Client` wraps the Anthropic SDK; `ai.Client.Agent` runs the loop for one question;
`service/ai.go` holds the key, the model, the skills and `AskAgent`, and logs every ask in `ai_call`. The agent
has two tools, `read_skill` and `save_skill`, and no access to SQL Server.

Two rules hold whatever is built next:

- **No tool applies a fix.** The AI may read, and may draft a change that goes through the preview of
  section 4; only a person's Apply runs it.
- **A tool wraps something `service` already does.** The AI is a second face on the same code, not a second
  design.

Step 3 of the review replaces the wiring described in section 8.5, gives the AI its own type instead of state
on `Service`, takes the SDK import out of `service`, and adds the test that no tool applies a fix.

## 8. How to add things

Each recipe was checked against a commit that did it. Names are files and functions, not line numbers.

### 8.1 A check (a finding on an existing card)

1. `domain/finding.go`: one entry in `Checks` (id, card, title, question, owner, then-check).
2. `collect/<card>.go`: read what the check needs into the card's facts struct. The query is a constant that
   starts with `safeSession`; a read that fails sets the facts' error text for that read, it does not fail the
   card. A new read function is called from the card's `read<Card>Facts` in `service`, which both the card
   page and the overview use.
3. `domain/<card>.go`: in the card's build function, judge the facts and add the finding through the card's
   builder (`add`, with its rank or severity, when, effort, the finding sentence, why, do this and evidence), and mark
   the check skipped when its read failed. The threshold is a named constant with its source in the comment
   beside it: a number without a source does not ship (SCOPE rule 2).
4. Tests: `domain/<card>_test.go` with fixed facts (fires, does not fire, skipped). A live test, switched on by
   `SQLMONITOR_TEST_HOST` and `SQLMONITOR_TEST_DB`, when the read is new.
5. The frontend needs nothing: the finding card draws any finding. Add to `api.mock.ts` so the screen can be
   seen without a server.

If the finding ends in a fix, set its fix id in the builder call and see 8.2. If it ends in Investigate, see
8.4.

Step 5 of the review changes this: the check record gains its rule, why and sources, and the five card
builders become one.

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

### 8.3 A card (as built; step 4 of the review replaces this with one table)

Adding a card today touches all of these:

1. `domain/overview.go`: an entry in `CardDefs` (id, title, question).
2. `domain/<card>.go`: the facts struct and `Build<Card>Card(facts, def)` returning the card, its findings and
   its check statuses; `domain/finding.go` for its checks, and a field on `CardDetail` if the card carries
   something of its own.
3. `collect/<card>.go`: the reads.
4. `service/card.go`: a `<card>Detail` method and a case in `CardDetail`'s switch.
5. `service/overview.go`: the card's read, build and `InsertCardRead` in `Overview`.
6. `web`: the card in `navCards` (`lib/nav-topics.ts`), its extras in `screens/card.tsx`, types in `api.ts`,
   and the mocks.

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

### 8.5 An AI tool (as built; step 3 of the review replaces this with a tool table)

Today a tool is wired in three places in `ai/agent.go`: its schema in `agentTools`, its case in `runTool`, and
whatever it needs from the service as a field or a function on `AskInput`, filled in by `Service.AskAgent`.
Do not add a third tool this way: do step 3 first.

## 9. Tests and checks

| What | How |
|---|---|
| Everything | `go build ./...`, `go vet ./...`, `go test ./...`; in `web`: `npx tsc -b`, `npx oxlint` |
| Judgement and statements | `domain` unit tests with fixed facts |
| Routes | `api` tests against a real store and no SQL Server (a server that cannot be reached answers 502) |
| A real server | Live tests in `collect` and `service`, skipped unless `SQLMONITOR_TEST_HOST` (and usually `SQLMONITOR_TEST_DB`) is set; each phase's own switch (`SQLMONITOR_TEST_5W`, `SQLMONITOR_TEST_TOKEN`, ...) is named in its test |
| Screens without a server | Mock mode (section 6) |
| The frontend's one test | `node --experimental-strip-types --test scripts/handover.test.ts` in `web` |

Nothing runs these on push yet (step 7 of the review).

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
