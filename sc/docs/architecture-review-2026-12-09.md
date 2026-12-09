# Architecture, design and scope review, 2026-12-09

A second pause, before the AI work goes further. It follows `docs/architecture-review.md` (2026-11-04) and
asks three things: is the code sound, does it still fit the scope, and what must change before AI is built in.
Numbers are from the working tree on `main` at `6307188` plus the uncommitted phase 5y work.

## 1. Verdict

The foundation is sound and worth keeping. The layering holds, the build is clean and the tests pass. The
product does what the scope asks on screen: a sentence first, an action at the end of every finding.

Three things need fixing before AI goes further:

1. **The API trusts any caller on the machine.** Nothing checks where a request comes from, and what Apply
   runs is not tied to what the preview showed. AI raises the cost of both.
2. **The AI was started as an ask box, not as a tool layer.** The last review said to do it the other way
   round. What was built is small and can be kept, but its tool mechanism has to change before a third tool
   is added.
3. **The four doors the last review asked for are still missing.** There is no single body of knowledge, no
   server-side text of what the user sees, no read-only query path and no proposed-change fix. Rule 3 of the
   scope cannot be met without them.

The rest is ordinary upkeep: files that grew, five copies of one helper, a card page that knows every card, a
scope document that stopped describing the product.

## 2. What I measured against

- **The scope's own rules, not textbook SOLID.** SCOPE section 1a rules 1 to 5, section 6 rules 1 to 4, the
  non-functional table, and the "deliberately not there" list (no DI framework, no plugin system, no ORM).
  Where SOLID purism and rule 1 (fewer moving parts) disagree, I side with the scope and say so.
- **"Future scale" means more checks, fixes, pages and AI tools, and a case file that grows.** The scope
  rules out more users, a service and a central store, so I did not review for those.
- **How:** read the core of every package; `go build`, `go vet`, `go test ./...`, `tsc` and `oxlint`; the
  import graph; four read-only fact-finding passes whose main numbers I re-checked; the main screens opened
  in mock mode.

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./...` | clean |
| `go test ./...` | all packages pass; `internal/ai` has no tests |
| `tsc -b` | clean |
| `oxlint` | 0 errors, 10 warnings |
| `go mod tidy -diff` | the Anthropic SDK is marked `// indirect` but is imported directly |

## 3. What is sound and should stay

- **The layering is real.** `domain` imports only the standard library. `collect` and `store` import only
  `domain`. `api` calls only `service` (one stray type import, section 5.8). Nothing imports upward.
- **The fix pattern.** Preview, confirm, apply, read back, change row, and since 5w a started and ended row in
  kakapo's own log. 41 of 54 fixes plug in through the registry without touching the dispatch.
- **Safety on the server.** Every batch starts with `LOCK_TIMEOUT` and `DEADLOCK_PRIORITY LOW` (93 uses). It
  is set per batch, which is right for a connection pool.
- **The store.** Every write takes the one mutex (I checked every function that inserts, updates or deletes). The audit tables are
  append-only and a test asserts it.
- **Tests.** 149 Go test files, 702 tests, live tests gated by environment variables.
- **The screens.** The database page opens with one roll-up sentence, cards sorted by status, and a tree that
  says why a card needs attention. The fix dialog has no per-fix branches: it is driven by the preview.
  Production builds carry no mock code.
- **The AI key.** In Credential Manager, never in the case file, the log or an answer to the browser; a test
  greps the data file for it.

## 4. Follow-through on the 2026-11-04 review

| # | Item | Now | Evidence |
|---|---|---|---|
| 1 | Knowledge as one body | Not done | `Check` (`domain/finding.go:204`) has id, title, question, owner, then-check. No why, rule or source. 183 why/do constants across the domain files. `docs/knowledge-base.md` is still "a proposal". |
| 2 | Server-side text of the page | Partly | Go builds hand-over text for five pages (query, tuning, memory, blocking, index lens). A card's findings are still worded in the browser (`web/src/lib/handover.ts`). No one renderer. |
| 3 | Read-only query path | Not done | No `ReadOnlyQuery`, validator or `query_log`. |
| 4 | Proposed-change fix | Not done | Every registered fix is a fixed, named fix. |
| 5 | Three-level UI rule | Partly | `DESIGN.md` says sentence first and fold expert detail. The query page folds; the blocking page and the live sample have no fold at all. |
| 6 | Retention and export | Not done | Nothing is ever pruned. No export, no offline open. |
| 7 | AI as a tool layer | Not done | Phase 5y built the ask box with two skill tools inside the loop. |
| 8 | One finding builder, smaller files | Not done, and worse | Still five builders with diverged `add` signatures. `storage.go` 1,562 to 2,201 lines, `query.go` 1,430 to 2,083, `card.tsx` 638 to 868, `api.mock.ts` 2,451 to 2,676. The Design card is real now. |
| 9 | Four documents | Partly | `DESIGN.md` and `PRODUCT.md` exist at the repository root. No `ARCHITECTURE.md` or `ROADMAP.md`. SCOPE's status line is 3,798 characters and stops at phase 5e. |

Between that review and this one, about 25 phases of features were built and none of the nine items was
finished. That is the main finding of this review: each item was cheaper then than it is now.

## 5. Backend findings

Ordered by how much the AI work depends on them.

### 5.1 Any web page on the machine can call the API (fix before AI)

The server listens on 127.0.0.1 only, which keeps other machines out. It does not check the `Host` or
`Origin` header, and the handlers do not check `Content-Type` (no match for any of them in `internal/api`).
What that allows, in two steps:

- **A page open in any browser on the consultant's machine** can send a plain POST without a preflight. It
  cannot read the answer. That reaches Apply (it needs a database name, which it would have to guess), the
  live sample, and with 5y the endpoint that spends the user's Anthropic key.
- **A DNS-rebinding page** is treated as same-origin, so it can also read answers and use the PUT routes:
  server names, query text, skills, and saving or replacing the AI key.

I read this from the code; I did not run an exploit. Browsers are adding their own guards for loopback
addresses, but the server should not lean on the browser.

**Change:** one middleware in `api`: accept a request only when `Host` is the listening address, and when an
`Origin` is present it must match. About twenty lines and one test.

### 5.2 What runs is not tied to what was shown (fix before AI)

`ApplyFixWithOptions` (`service/setup.go:212`) takes a fix id and options, reads the server again and builds
the statement again. So the statement that runs can differ from the one the human read, if the server
changed in between. For a named fix the gap is seconds and the risk is small. For a change an AI drafted, the
human must be approving the exact text.

**Change:** the preview returns a short token, a hash of the statement and rollback. Apply requires it and
refuses when the statement it rebuilt hashes differently: "the server changed since the preview, look again".
Previews are built without clocks or random values (the one `NEWID()` is inside the T-SQL of the
maintenance procedure), so the hash is stable.

**What the token does not do.** It does not prove a person clicked: anything that can ask for a preview gets
the token. Rule 3 ("the AI never applies anything itself") is enforced a different way: the AI's tool table
has no apply tool, and a test asserts that. Both are needed.

### 5.3 Adding a card means editing six places

The fix registry gave "one way to add a fix". Cards never got the same. `CardDetail` switches on the card id
(`service/card.go:42`). `Overview` repeats each card's read, build and store sequence by hand
(`service/overview.go:49` onward). `domain.CardDetail` is one struct with nine optional fields, each for one
card, and a custom `MarshalJSON`. `card.tsx` branches on the card id 14 times.

**Change:** one table in `service`, card id to a function that reads and builds that card. `CardDetail`
dispatches through it and `Overview` loops over it. This is also the one place an AI tool asks "give me this
card as the user sees it".

### 5.4 Every page view writes the same read again

There are 12 `InsertCardRead` call sites and opening a database page writes six card reads with their
findings and checks. Nothing is pruned. An agent that reads cards as a tool will multiply this.

**Change:** store a card read only when it differs from the last one for that card, as the settings baseline
already does ("kept only when something changed"), and keep a light "seen at" time otherwise. This removes
most of the growth without a retention policy. It is safe for today's code: the only reader of these tables
is `LastFindings` (`store/card.go:59`), which takes the latest read. The history the scope promises is kept,
one row per real change.

### 5.5 Knowledge is not one body (rule 2, and rule 3's "one and the same thing")

Sources live in comments and in 40 phase contracts (6,994 lines). An AI cannot cite what the code cannot
look up. The earlier proposal was YAML files with placeholders and a loader.

**Change, simpler than proposed:** keep it in Go. Add `Rule`, `Why` and `Sources` to the `Check` record, one
`knowledge_<card>.go` per card, and a test that every check has at least one source. The texts that carry
numbers stay in the builders. No loader, no placeholder language. One function renders a record as text for
Copy, a glossary and the AI. Four do-this texts still say "see INS17" style ids; they become titles.

### 5.6 One finding builder

`backupBuild`, `perfBuild`, `setupBuild`, `storageBuild` and `upkeepBuild` each have their own `add`,
`skipAll` and `checks`, and the signatures have drifted apart. One builder in `finding.go`, done card by card
together with 5.5, since both touch the same lines.

### 5.7 `Service` is one struct with 109 methods

52 are exported, and 5y added more plus its own state (`ai aiConfig`) and a second setter (`SetAI` beside
`SetBusy`). In Go, methods spread over files in one package is normal, and splitting it into several
services with interfaces would add parts without a second consumer for most of them. So:

- **Do not split `Service`.**
- **Do give the AI its own type** with its own state, and let the tool layer depend on a few narrow
  interfaces that `*Service` already satisfies. The AI layer is the one real second consumer (section 6 of
  the scope: "three faces").
- **Turn the five package-level function variables used as test seams into fields.**
  `changeLogWriter`, `changeLogKeysReader`, `changeLogInstalledReader`, `planPieceFor` and `readPlanFor` are
  global state; `s.runs.progress` already shows the field pattern.

### 5.8 Smaller items

| Item | Where | Change |
|---|---|---|
| The fix registry is three-quarters done (41 of 54) | `service/setup.go:119-143`, `:163`, `:212` | Query Store is special-cased twice; ten Setup settings and the two backup-schedule fixes go through a `switch` on the card. Register them when next touched, so there is one way. |
| `api` imports `collect` | `api/progress.go:6` | One type, `collect.Progress`. Move it to `domain`. |
| A connection per request | `service/querystore.go:40` | Open, ping (up to 20 s), close on every call. Fine for a person; an agent making ten tool calls logs in ten times. Keep one `*sql.DB` per server with an idle timeout when the agent gets SQL access. |
| Scope section 6 rule 1 is not what was built | `api/events.go`, `store/store.go` | SSE carries only keep-alive pings; a sample is one blocking POST; the single writer is a mutex, not a goroutine on a channel. What was built is simpler and works. Change the scope's wording, not the code. |
| Fifty handlers repeat the same five lines | `internal/api` | One small helper (`parse, call, statusFor, write`) would halve the package. Can wait. |
| Errors dropped | `service/ola_fix.go:46`, `service/queries_fix.go:64,128,185`, `service/audit.go:142` | The first drops a change-log write after a partly failed install; log it at least. |
| Domain files of 2,000 lines | `storage.go`, `query.go`, `performance.go` | Split by check group as 5.5 and 5.6 pass through. Keep `domain` one flat package. |
| Naming | module `sqlmonitor`, `cmd/sqlmonitor`, `SQLMONITOR_TEST_*` | 296 import lines. Cosmetic; do it once on a clean tree or not at all. Leave the Credential Manager target as it is: stored passwords are keyed by it. |

## 6. Frontend findings

- **`card.tsx` is not a frame.** 868 lines, 40 imports, 14 branches on the card id, 9 literal fix ids and 8
  literal check ids. Make it a frame with one module of extras per card, picked from a map. Same idea as 5.3,
  and best done together.
- **No shared way to load data.** The same `{kind: "loading" | "ready" | "error"}` union is declared in at
  least eight files, one of them with `"failed"`, beside three other shapes. Cancellation is a `cancelled`
  flag almost everywhere; only the memory screens abort the request. One 30-line `useAsync` hook and one
  exported type cover it. A query library is not needed.
- **Mocks have fallen behind.** In mock mode the Skills screen shows "mock: GET /api/skills is not mocked" and
  the database page shows "Could not read the load just now". There is no mock for the AI, skills, load or
  memory clients. The mocks are how screens are built without a server, so the AI screens need one.
- **Types are written by hand and nothing guards them.** I compared `Finding`, `FixPreview`, `FixResult` and
  `CardDetail` field by field and found no drift, and there is no `any` or `@ts-ignore` in the source. So
  generating types can wait, as the scope says. One loose end: four `CardDetail` fields are typed without
  `| null`.
- **One frontend test.** `scripts/handover.test.ts` under Node's runner; no test script in `package.json`.
- **Lint checks two rules.** Four `eslint-disable` comments silence `exhaustive-deps`, a rule that is not
  switched on. Two screens set state inside an effect (`memory.tsx:56`, `memory-database.tsx:56`).
- **Colour is defined more than once.** Card status colour lives in `instance-card.tsx:13` and
  `nav-tree.tsx:15`; `red-flags.tsx:52` has its own severity colour; raw amber classes are in 27 files.
  `DESIGN.md` promises one meaning per colour; a token per status would keep that promise.

## 7. Design, from the screens

Looked at in mock mode: home, the database page, the Design and Performance cards, a query page, Skills.

- **The answer-first rule holds** on the database page and the cards. The finding card reads well: what was
  found, why it matters, do this, then check, evidence, with Copy and Apply on the same line.
- **Two sentences on one page disagree in tone.** The database page says "5 things to do, nothing to act on
  today" and, just below, the load strip says "Nothing to act on today". A novice reads "5 things to do" and
  "nothing to act on" as a contradiction. One sentence should own this.
- **Jargon in a lead sentence.** The Performance card's first line is "the top wait is PAGEIOLATCH_SH at
  22%". The plain words ("waiting on disk reads") should lead and the wait name follow.
- **The query page leads with the numbers.** Runs, average, slowest, the SQL text and the chart come first;
  "What it means" and its buttons are a screen down. The approved "is it still a problem now" lead belongs at
  the top. This is item 5 of the last review, still open for the query, blocking and sample pages.
- **AI and Skills sit outside the instance.** They are top-bar pages with no server in view, while rule 3
  says the AI sees what the user is looking at. When the assistant gets context, its home is a panel on the
  page being read, not a separate screen.

## 8. Scope

**Built well beyond version 1.** 91 checks, 54 fixes, 16 screens, installed helpers, a maintenance procedure
for Express, an archive job, a change audit, a navigation tree and an AI client.

**Still not built from section 3:**

| Scope item | State |
|---|---|
| 7. Share: export a case file, open it offline, standalone HTML report, CSV, hide query text | Nothing built |
| 5. Investigate a procedure, plan XML stored | Not built as its own page |
| 6. `known` and `changes` editable in the app | Changes yes; an accepted-findings list no |
| `--serve` for a jump box | `-no-browser` does this; the document names a flag that does not exist |

The scope's one line still says the case file is what you "read, share and re-open anywhere, with or without
the server". None of that exists. The product that was built is "see, understand and act from one place".
That is a good product, but the one line and the code now describe different things.

**This needs a decision before AI**, because the two meet: every question and answer is stored in full in
`ai_call`, and skills are in the same file. If the case file is still meant to be handed to someone else,
that text needs the same "hide" option as query text. If sharing has moved out of version 1, say so in
SCOPE and the AI design gets simpler.

**The document itself.** Its title still says SQLMonitor. The status line is one 3,798-character paragraph
that stops at 5e. The "Out" list still says the event session comes "later". There is no `CLAUDE.md` or
`ARCHITECTURE.md`, so every agent brief has to rediscover how to add a check, a fix or a page from the
contracts.

**Rule 4.** No user-visible text names Granite. Two test files use Granite-named databases as fixtures
(`compat_fix_test.go`, `memory_test.go`), which breaks the letter of "fixtures use neutral names" in a public
repository. Ten minutes to rename. The frontend mocks use warehouse-flavoured names; I searched the toolkit
for them and found none, so they look invented, but only the owner can say whether they are neutral enough.

## 9. SOLID, honestly

| Principle | State | Where it bites | What to do |
|---|---|---|---|
| Single responsibility | Good between packages, weak inside them | `Service` (109 methods), domain files that hold facts, judgement, texts and statement builders together, `card.tsx` | Split files by check group; AI gets its own type; card page becomes a frame. Do not split `Service`. |
| Open/closed | Good for fixes, absent for cards and AI tools | Six places to add a card; three places in `agent.go` to add a tool; 13 fixes outside the registry | A card table (5.3), a tool table (10), finish the registry |
| Liskov | Not a concern | Three small interfaces, each with honest implementations | Nothing |
| Interface segregation | Barely used | `api` takes the whole `*Service` | Narrow interfaces only for the AI tool layer |
| Dependency inversion | Deliberately not followed | `service` calls `collect` functions and a concrete `*store.Store`; tests use live servers and five global function variables | Keep the direct calls (the scope rules out a DI framework). Move the global seams to fields. |

A `Collector` interface with 107 methods, or a `Store` interface with 49, would satisfy the textbook and
break rule 1. I do not recommend either.

## 10. The uncommitted AI work (phase 5y)

**State of the tree.** Two weeks uncommitted, in files every refactor will touch (`api.go`, `service.go`,
`store.go`, `main.go`, `go.mod`). Four more files show as modified with no content change (line endings or
timestamps). A stale agent worktree sits under `.claude/worktrees` although the work is meant to be on
`main` only.

**Worth keeping as built:** the client and its plain-word errors, the key in Credential Manager with only a
hint stored, skills as versioned insert-only rows, `ai_call` as the log, the tests against a stand-in server.

**To change before more is built on it:**

| Finding | Evidence | Change |
|---|---|---|
| Tools are wired into the loop | `ai/agent.go:160` builds the schemas, `:194` switches on the name, `AskInput` carries a closure per tool | A tool is a small record: name, description, input schema, run function. The loop takes a list. Tools are defined beside the service functions they wrap, in plain types with no SDK import, so an MCP face can reuse them. |
| `service` imports the Anthropic SDK | `service/ai.go:9`, for `option.RequestOption` | Keep the SDK inside `internal/ai`; pass a base URL for tests instead. |
| AI state lives on `Service` | `service/service.go`, `SetAI` | Its own type, built in `main`. |
| The agent can replace a user's skill | Same name and scope adds a version marked as the agent's; nothing flags it | Decide: allow and show it, or refuse and save under another name. |
| Skill text goes back to the model unmarked | `runTool` returns the body as written | Harmless while the agent has no tools on the server. Once it can read the server or draft a change, treat skill text as untrusted and say so in the prompt. |
| Full questions and answers in the case file | `ai_call.question`, `.answer` | Tied to the Share decision in section 8. |
| No tests in `internal/ai` | Covered only through `service/ai_test.go` | Add loop tests when the tool table lands: max rounds, max tokens, a failing tool. |
| One blocking request, up to five minutes | `aiAskTimeout`, no streaming | Stream the answer when the assistant becomes a panel. The model list comes from the server already, which is right. |

## 11. Refactor before AI, in order

Sizes are agent working time with review, as in the last plan.

| # | Step | Size | Why first |
|---|---|---|---|
| 0 | Commit or park 5y, fix `go.mod`, clear the phantom changes and the stale worktree | 1 hour | Nothing else can be done safely on a dirty tree |
| 1 | Localhost guard (5.1) and the preview token on Apply (5.2) | half a day to a day | Safety; the AI depends on both |
| 2 | `ARCHITECTURE.md` with "to add a check, a fix, a card, a page, an AI tool"; `ROADMAP.md`; trim SCOPE's status line and Out list; decide Share | 2 to 3 hours | Every later brief starts here |
| 3 | The tool table and the AI's own type (section 10), with a test that no tool applies a fix | half a day to a day | Before a third tool exists |
| 4 | One card path (5.3) with the card page as a frame (6), and card reads stored only on change (5.4) | 1.5 days | Gives the AI "this card" in one call without filling the file |
| 5 | Knowledge records and one finding builder, one card at a time (5.5, 5.6) | 2 to 3 days | The AI's reference, and rule 2 made true by a test |
| 6 | Finding hand-over text built in Go; the browser copies what the server wrote | half a day | One wording; the AI's page context reuses it |
| 7 | A safety net: CI that runs build, vet, tests, `tsc` and `oxlint` on push; mocks for the AI, skills, load and memory clients; one `useAsync` hook | 1 day | Refactors of this size need it |

About six to eight days in all. Steps 0 to 3 are the minimum; 4 to 7 can interleave with the first AI tools
but should not be skipped.

## 12. Then the AI, as tools

In this order, each a tool over something the service already does:

1. **Knowledge**: the record for a check or a fix (from step 5).
2. **Page context**: the card, query, blocking tree or sample as text (steps 4 and 6).
3. **Case-file history**: earlier reads, changes and decisions.
4. **Read-only query**: one validated statement under the safe session, row and time caps, every call in a
   `query_log` table. The validator is the security boundary and stays as plain as possible.
5. **Proposed change**: the AI drafts a statement and rollback and can only preview it; the human's Apply,
   with the token of 5.2, is the only way it runs.
6. **The assistant as a panel** on the page being read, with streaming.

## 13. Can wait

- Registering the last 13 fixes, the handler helper, the colour tokens.
- A connection kept per server (needed at step 12.4).
- Retention beyond 5.4, and export, until Share is decided.
- Generated TypeScript types: no drift found.
- The module rename.

## 14. What I would not do

- Interfaces over `collect` or `store`, a DI container, or splitting `Service` into several services.
- YAML or a rules language for the knowledge. Go records with a test are enough.
- A data-fetching library in the frontend.
- Build SSE streaming for samples to match the scope. Change the scope.
- Add another AI capability on the current loop before step 3.
