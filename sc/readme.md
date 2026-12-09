# kakapo

*You don't need to fly to keep a database running.* The product is **kakapo**; the Go module and the
`cmd/sqlmonitor` folder keep the working name `sqlmonitor`. An old `sqlmonitor.duckdb` beside the exe is renamed
to `kakapo.duckdb` on first start.

A portable SQL Server monitor: one `kakapo.exe`, one `kakapo.duckdb` beside it, nothing installed on the
server. What it is for and what is in or out: [SCOPE.md](SCOPE.md). How the code is built and how to add a
check, a fix or a page: [ARCHITECTURE.md](ARCHITECTURE.md). What is built and what is next:
[ROADMAP.md](ROADMAP.md).

## Run

Download `kakapo.exe` (or the zip) from the repository's Releases page, or build it (below). Double-click
`kakapo.exe`. It serves the UI on `http://127.0.0.1:7331` and opens it as an app window in Edge. Closing the window stops the app. Flags:

```
kakapo.exe -port 7331 -data <folder> -no-browser
```

On first run the database is empty, so the app asks for a SQL Server. **Test connection** connects and shows the
version and edition. **Save** tests again and stores the server in DuckDB; a SQL login's password goes to
Windows Credential Manager, never into the file.

The server card then lists the user databases with their Query Store state (green: recommended settings; amber:
differs; red: off). **Apply recommended settings** shows the exact `ALTER DATABASE` it will run and its rollback,
runs it on confirmation, reads the options back, and writes a row to the `change` table in DuckDB. Every change
kakapo makes to a monitored server goes through such a fix: preview, confirm, apply, read back, log. Everything
else is a SELECT. The target settings and rules are in `SCOPE.md` section 3a; the API shapes in
`docs/phase1-contract.md`.

**Slow first start.** Antivirus scans the exe the first time a new build runs, which can take over a minute
before the window appears (measured: 72 s cold, under 3 s warm). Later starts are fast. If a machine scans
every start, add the folder to the antivirus exclusions. `kakapo.log` beside the exe shows when the app
actually started; a second double-click while it is running just opens its window again.

## Build

Needs Go 1.25+, Node 22+, and a MinGW-w64 gcc on `PATH` (the DuckDB driver is CGO; the gcc is a build-time
dependency only, the exe is static).

```powershell
.\build.ps1
```

Frontend only, with live reload against a running backend (`kakapo.exe -no-browser`):

```powershell
cd web; npm run dev
```

## Release

`release.ps1` builds the exe stamped with the version, zips it with this readme and the third-party notices,
tags the commit `v<version>` and publishes a GitHub release with `kakapo.exe` and the zip attached. It needs
the GitHub CLI (`gh`) logged in, and refuses unless `main` is committed, pushed and the tag is new.

```powershell
.\release.ps1 0.2.0 -DryRun   # build and package into dist\ only
.\release.ps1 0.2.0           # then tag, push the tag and publish
```

## Layout

```
cmd/sqlmonitor/   main: flags, DuckDB path, HTTP listener, Edge app window
internal/api/     HTTP JSON routes, the localhost guard and the embedded single-page UI
internal/service/ use cases; the only entry point for api (and for the AI's tools)
internal/collect/ SQL Server side: every read, and the statements of fixes
internal/store/   DuckDB: schema migrations, single writer, queries
internal/cred/    Windows Credential Manager for SQL login passwords and the AI key
internal/domain/  the model and every judgement, no I/O
internal/ai/      the Anthropic client and the agent's loop
web/              React + TypeScript + Tailwind + shadcn/ui; web/dist is embedded by web/embed.go
```

[ARCHITECTURE.md](ARCHITECTURE.md) has the rules these parts keep.

Every batch kakapo sends to a server starts with `/* kakapo */`, so its own reads never show up as costly
queries. Rules taken closely from Erik Darling's scripts are marked in the code and listed in
`THIRD_PARTY_NOTICES.md` (MIT).

Every finding ends in a button (SCOPE section 3 item 10): **Apply** runs a fix through preview, confirm, apply,
read-back and the change log, with inputs where there is a choice; **Investigate** opens the next read (a query's
page, the blocking chain, the live sample); **Copy** puts the finding as a hand-over block on the clipboard for
whoever owns it. Every preview also offers Copy script. Fixes register themselves in `internal/service/fixreg.go`
from their own files, so adding one never edits the dispatch.
