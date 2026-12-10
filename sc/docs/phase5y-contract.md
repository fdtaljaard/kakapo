# Phase 5y contract: an AI client, a SQL agent, and its skills

Agreed with Francois on 2026-11-25: the agent saves its skills itself, and the key goes to Credential Manager.
Francois asked for the first AI capabilities in kakapo: connect to Anthropic
with his own API key, configure it, store the key safely, and a first, basic agent. The agent is a SQL agent
with skills. The user can upload skills, and the agent writes its own as it learns about a server and a
database. What the AI does in kakapo's screens comes later. This phase builds the client, the agent and the
skills, and nothing more.

It follows SCOPE section 1a, rule 3 (AI with the human in the loop), and `docs/architecture-review.md` item 7
(the AI as a thin layer of tools, keys in Credential Manager, AI calls logged in the case file). The approach
is taken from Cockatoo, which already does the same with the same SDK. Where kakapo differs from Cockatoo, the
contract says so.

## What it is not

- **Not a chat assistant.** There is one "Ask the agent" box, so the agent and its skills can be tried. A chat
  that sits beside every page comes later, once the tools it needs exist (the review's warning: tools and
  knowledge first, or the assistant is confidently wrong).
- **No access to SQL Server.** In this phase the agent cannot read a server or a database. It knows only what
  the user tells it and what its skills say. Reading a live database needs the read-only query path
  (architecture review, item 3), which is a security boundary of its own and a phase of its own.
- **No changes to anything.** The agent changes nothing on a server. The only thing it writes is its own
  skills, in kakapo's data file.
- **Not a second copy of the knowledge.** Rule 2 says the checks' knowledge is one body that the app and the AI
  share. Skills are not a restatement of the checks. A skill holds what kakapo cannot know by itself: what the
  agent learned about this site, and how the user works.
- **One provider.** Anthropic only. The code keeps the provider in one place, so a second is a new client, not a
  redesign.

## The client

`internal/ai/client.go`, as Cockatoo's:

- The official Go SDK, `github.com/anthropics/anthropic-sdk-go/v2` (v2.14.0, the version Cockatoo uses, MIT).
- It reads nothing from the environment (`option.WithoutEnvironmentDefaults()`), so an `ANTHROPIC_API_KEY` set
  on the machine is never used without the user knowing. The key comes only from kakapo's own store.
- **Checking a key costs nothing.** It asks Anthropic about the chosen model (`Models.Get`). That proves the key
  is accepted and the model is open to it, and sends no message.
- **The Messages API, with the beta namespace**, for:
  - tool use;
  - server-side refusal fallbacks (`fallbacks: "default"`, so a request the chosen model declines is retried on
    the model Anthropic recommends, in the same call);
  - prompt caching of the system prompt and the skills list.
- **Effort is set explicitly.** It is `medium` for the agent and `low` for the test message. Thinking is left as
  the model's default (adaptive): Claude Opus 5.5 refuses "thinking disabled".
- **A refused request or a cut-off reply** is reported as such, and nothing from it is kept.
- **Claude Haiku 5.5 is not asked for a fallback.** It has none on Anthropic's side.
- **Errors are said in plain words**, as Cockatoo's `explain()` does:
  - key not accepted;
  - no credit;
  - model not allowed or not offered;
  - rate limited;
  - Anthropic busy or down;
  - no connection.
- The tests point the client at a stand-in server (`option.WithBaseURL`). No test reaches Anthropic.

**Why the Messages API and not Anthropic's Managed Agents.** Managed Agents runs the agent's loop on
Anthropic's side. kakapo's agent will need tools that only the consultant's machine can run, such as reading a
client's SQL Server from a jump box. It also needs the case file. A loop inside the exe, calling tools in the
exe, keeps one portable program and one place where every call is logged.

**Models.** A short list to pick from, with Claude Opus 5.5 as the default:

| Model | Id | When |
|---|---|---|
| Claude Opus 5.5 | `claude-opus-5-5` | Default. |
| Claude Sonnet 5.5 | `claude-sonnet-5-5` | Faster, about half the price. |
| Claude Haiku 5.5 | `claude-haiku-5-5` | Cheapest, for simple work. |
| Claude Fable 5.2 | `claude-fable-5-2` | Most capable, twice Opus's price. |

Changing the model checks it with the saved key first (free), so a model the key cannot use is never saved.

## The API key: configured and kept safe

- **Where the key lives: Windows Credential Manager, not the data file.** This is the same store as the SQL
  login passwords (`internal/cred`).
  - The target is `SQLMonitor:{install id}:ai:anthropic`. Like the password targets, it carries the install id,
    so two data files on one machine never share a key.
  - Credential Manager encrypts the key with the signed-in Windows user's DPAPI key.
  - The key is never written to DuckDB, to a config file, to `kakapo.log`, or to the change or AI log.
- **Where Cockatoo differs.** Cockatoo seals the key with DPAPI and stores the sealed bytes in its DuckDB file.
  kakapo's data file is a case file, made to be zipped and sent (SCOPE section 4: no credentials inside it). Even
  a sealed blob does not belong in it.
- **What the data file keeps** (the `setting` table):
  - the model;
  - the key's hint, its start and its last four characters, such as `sk-ant-…a1B2`, so the user can recognise
    which key is saved.
- **The key never goes back to the browser.**
  - It arrives once, on `PUT /api/ai/key`, and is only ever written.
  - Every answer carries `hasKey` and the hint, never the key.
- **Saving a key checks it first.** A key Anthropic does not accept changes nothing, and a key saved before
  stays.
  - Spaces and line breaks in a pasted key are removed.
  - AI is on when a key is saved, and off when there is none. There is no separate on/off switch in this phase:
    removing the key turns AI off.
- **Send a test message** proves a real request works end to end, which the free check does not. It costs a
  little on the user's key, and the screen says so.

## The SQL agent

`internal/ai/agent.go`. One question in, one answer out, with the agent free to use its tools in between
(at most 8 rounds).

- **Asking.** `POST /api/agent/ask` with the question and, optionally, a server and a database. Without them the
  agent works with the global skills only.
- **The system prompt** says who it is, kakapo's SQL agent. It helps a consultant understand and look after a
  Microsoft SQL Server. It also sets these rules:
  - It cannot see the server in this phase. It says so rather than guess, and it never invents a number.
  - When it learns something that will still be true next time, it saves it as a skill. Examples: how this site
    works, what a database is for, a decision the user has made, or how the user likes things done. It does not
    save what the user asked once or what changes daily.
  - A skill never holds a password, a key, a connection string or a person's details.
- **The skills it can use** are listed in the system prompt by name, description and scope: the global ones,
  plus this server's and this database's when given. This is how SKILL.md skills work, and it keeps the prompt
  small however many skills there are. The list sits in the cached part of the prompt.
- **Its tools in this phase**, defined with strict schemas:
  - `read_skill(name)` returns the skill's full text. The agent reads a skill only when it applies.
  - `save_skill(name, description, scope, body, note)` writes a new skill, or a new version of one with that
    name in that scope.
    - Scope is `global`, `server` or `database`. The last two are allowed only when the question was asked
      about a server or a database.
    - `note` says why it changed, for the history.
- **The answer** comes back with:
  - the model that answered;
  - the tokens used;
  - the skills it read;
  - the skills it saved.

  The screen names the skills saved, and they appear in the skills list at once.
- **What leaves the machine.** The question, the skill texts the agent is given or reads, and the agent's own
  messages, sent to Anthropic with the user's key. No server name, host or login: the agent is told "this
  server" and "this database", and kakapo resolves which ones locally. Nothing read from SQL Server, because
  nothing is read in this phase.
- **Logged in the case file.** Each ask is one row in `ai_call`:
  - when, and the purpose (`agent`, `test`);
  - the model, input and output tokens, and the rounds used;
  - the skills read and saved;
  - the question and the answer;
  - an error, if there was one.

  The architecture review asks that AI calls be logged like queries. A later screen can show the log.
- **Later tools plug in the same way.** These are a tool each, not a redesign:
  - the page's context;
  - the knowledge records;
  - the read-only query path;
  - a proposed change handed to the fix pattern.

## Skills

### What a skill is

A skill is a SKILL.md-style document: a short YAML header, then Markdown.

```markdown
---
name: month-end-load
description: When the sales database is slow at month end, and what is normal for it then.
---
The sales database runs its invoicing batch on the last working day of the month, from 18:00 to about 23:00.
Blocking between 18:00 and 19:00 is expected and has been accepted by the client. Treat blocking outside those
hours as a real problem.
```

- `name`: lowercase words joined by hyphens, at most 64 characters. Unique within its scope.
- `description`: when the skill applies, at most 1,024 characters. This is what the agent sees before it decides
  to read the skill, so it must say when to use it.
- The body: what to know or do, in plain words, at most 32 KB.
- Any other header field is kept with the text but not used in this phase.

### Where skills are kept, and their scope

In the data file (DuckDB), in one table `skill_version`, with three scopes:

| Scope | Holds | Keyed by |
|---|---|---|
| **Global** | How the user works and what they know, for any server. Uploaded skills usually start here. | — |
| **Server** | What is true of one SQL Server instance: its role, its maintenance window, accepted risks. | server id |
| **Database** | What is true of one database: what it is for, its busy hours, its odd tables. | server id and database name |

- The agent asked about a database sees the global skills, that server's skills and that database's skills.
  When two skills share a name, the narrower one wins.
- Skills are kept insert-only, as in Cockatoo:
  - every change is a new version, with who made it (`you`, `agent`) and why;
  - the latest version of a skill is the skill;
  - deleting a skill is a last version marked removed, so its history stays.
- **Skills in a shared case file.** Server and database skills belong to that server, so they travel with its
  slice when export is built (phase 5). Global skills are the consultant's own and stay out of an export unless
  chosen.
- **Client details stay in the data file.** A learned skill can hold a client's details. Skills live only in the
  data file, which the repository ignores, never in the repository or in its examples. The examples in this
  contract and in the tests use neutral names.

### Uploading a skill

On the Skills screen, as one of:

- a `.md` file;
- pasted text.

The user picks the scope, which is global unless chosen otherwise. Upload rules:

- The header is checked: name, description, sizes. The file is refused, with the reason, if it does not pass.
- Uploading a skill whose name already exists in that scope makes a new version of it.
- An uploaded skill is marked `you`.

### The agent building its own skills

The agent calls `save_skill` when it learns something worth keeping (the system prompt's rule above).

**Decided: the agent saves a skill itself** (rather than proposing one for the user to approve).

- **It saves directly.**
  - The skill is marked `agent`, and the answer names it.
  - It shows on the Skills screen as learned by the agent, with its history.
  - The user can delete it or upload a corrected version.

  This matches "the application will build skills as it is working with you". Nothing on a server changes, and
  every version is kept, so a wrong skill is visible and easy to undo.
- **The alternative, not taken, is Cockatoo's way.** The agent proposes and the user approves. It is safer against a wrong
  lesson, but every lesson costs a click, and the agent learns only as fast as the user approves.

## The screens

Two app-wide screens, reached from the top bar ("AI" and "Skills"), outside any instance. They are not in the
navigation tree, which belongs to an instance.

**AI (`/ai`)**

- The answer first: "AI is on: Claude Opus 5.5, key sk-ant-…a1B2", or "AI is off: no API key saved".
- The API key, as a password field, with **Check and save** ("checks the key with Anthropic; costs nothing").
  **Remove key** asks first.
- The model, from the list above. Changing it saves it.
- **Send a test message** (costs a little) shows Claude's reply, the model and the tokens.

**Skills (`/skills`)**

- A scope picker: "Global", or a registered instance, with a database box under it. The box starts with the
  registration's remembered database; left empty, the scope is the instance itself. The box is free text, so it
  reads nothing from the server, but a mistyped name makes a scope nobody else sees. A list of the databases read
  before is a later improvement. The list shows the skills the agent would see in that scope, each with:
  - its name and description;
  - its scope;
  - who made its latest version, and when.
- **Upload a skill**: a file or pasted text, saved into the chosen scope.
- **View**: the skill as SKILL.md text, with Copy, and its versions with who made each and why.
- **Delete**: asks first. The history stays.
- **Ask the agent**: one question box under the list, using the chosen scope. It shows:
  - the answer;
  - the skills read;
  - any skills saved, by name and scope; they appear in the list above at once.

  With AI off it says so and links to the AI screen.

Both screens follow DESIGN.md: sentence first, no shadows, light and dark.

## API

| Method and path | Does |
|---|---|
| `GET /api/ai` | The settings: `hasKey`, `keyHint`, `model`, the model list. Never the key. |
| `PUT /api/ai/key` | `{key}`: checks it, and on success stores it in Credential Manager. Returns the settings. |
| `DELETE /api/ai/key` | Removes the key. Returns the settings. |
| `PUT /api/ai/model` | `{model}`: checks it with the saved key, then saves it. |
| `POST /api/ai/test-message` | One short message, with Claude's reply, model and tokens. |
| `GET /api/skills?server=&database=` | The skills seen in that scope (latest versions). |
| `POST /api/skills` | `{text, scope, server, database}`: uploads one SKILL.md. |
| `GET /api/skills/{id}` | One skill with its text and its versions. |
| `DELETE /api/skills/{id}` | Removes it, as a last version. |
| `POST /api/agent/ask` | `{question, server?, database?}`: the answer, model, tokens, and the skills read and saved. |

## Where the code goes

Each part follows kakapo's layers.

- **`internal/ai`**: the client and the agent's loop over a list of tools (`ai.Tool`). It knows no tool by
  name and nothing of skills or the store, and it is the only package that imports Anthropic's SDK.
- **`internal/domain/skill.go`**: parsing and checking a SKILL.md, and choosing the skills a scope sees. This is
  pure code, unit-tested.
- **`internal/store`**:
  - `skill_version` and `ai_call` (a schema migration);
  - the AI settings rows in `setting`.
- **`internal/cred`**: one more target, for the provider key.
- **`internal/service`**: the skills on `Service`; the key, the settings, the client and the agent on `AI`,
  its own type built in `main`; the agent's tools in `ai_tools.go`, built from `AgentReach`
  (`ARCHITECTURE.md`, section 7; changed by step 3 of the review, 2026-12-09. What the agent sends and answers is the same, but for one
  thing: an ask refused before it starts answers with empty lists of skills, not null).
- **`internal/api/ai.go`**: the routes above.
- **The frontend**:
  - `web/src/api-ai.ts`;
  - `screens/ai.tsx`;
  - `screens/skills.tsx`;
  - two links in the top bar;
  - two routes in `App.tsx`.

## Done when

- A key can be entered on the AI screen and checked against Anthropic. It is stored in Credential Manager under
  the install's target. It appears nowhere in the data file, the log or any API answer, and the test asserts
  this.
- The model can be picked, and a test message comes back.
- A SKILL.md can be uploaded into each scope, listed, viewed with its versions, and deleted.
- An ask with skills in scope reads the one that applies, and its answer uses it.
- When told something lasting, the agent saves a skill, which then shows on the Skills screen as learned by the
  agent.
- Each ask writes one `ai_call` row.
- Go tests pass. The client and the agent are tested against a stand-in server, including a tool round trip,
  and nothing reaches Anthropic.
- `tsc -b` is clean and `sc/build.ps1` builds kakapo.exe.
- The live check against Anthropic is run by Francois with his key. The build session has no key and does not
  look for one.

## Built (2026-11-25)

Built the same day, and not committed. Checked:

- **Go tests:**
  - the client and the agent against a stand-in Anthropic server: the key check, a refused key, a test
    message, a refusal, Haiku without fallbacks, and a full read, save and answer round trip;
  - the requests carry neither the server's name nor the key, and the data file holds no key;
  - a real Credential Manager round trip;
  - parsing and scoping SKILL.md.
- **The build:** `tsc -b` is clean and `build.ps1` builds kakapo.exe.
- **The screens:** the AI screen, and upload, view and delete on the Skills screen, checked in the built exe on a
  scratch data file.

**Unproven:** any live call to Anthropic: the key check, the model check, the test message and an agent ask.
Francois runs these with his key.

## Open

- **Skill export** as a `.md` file, and moving a skill between scopes, are left for later. View and Copy give
  the text in the meantime.
