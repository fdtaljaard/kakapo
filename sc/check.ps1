# Runs every check kakapo has, the way a push is checked (.github/workflows/check.yml calls this script):
# the frontend's types, lint, test and build, then the Go build, vet and tests. The frontend is built first
# because the Go binary embeds web/dist. Stops at the first step that fails, with a non-zero exit code.
# Needs what build.ps1 needs: Go, Node, and a MinGW gcc for the DuckDB driver.
# No live test runs: those need SQLMONITOR_TEST_HOST, which this script never sets.
$ErrorActionPreference = 'Stop'
$root = $PSScriptRoot
if (Test-Path 'C:\msys64\ucrt64\bin') { $env:PATH = "C:\msys64\ucrt64\bin;$env:PATH" }
$winlibs = Get-ChildItem "$env:LOCALAPPDATA\Microsoft\WinGet\Packages" -Directory -Filter 'BrechtSanders.WinLibs*' -ErrorAction SilentlyContinue |
    ForEach-Object { Join-Path $_.FullName 'mingw64\bin' } | Where-Object { Test-Path $_ } | Select-Object -First 1
if ($winlibs) { $env:PATH = "$winlibs;$env:PATH" }
if (Test-Path 'C:\Program Files\Go\bin') { $env:PATH = "C:\Program Files\Go\bin;$env:PATH" }
$env:CGO_ENABLED = '1'

# One step: say what runs, run it through cmd (which keeps a tool's warnings on stderr from being turned
# into PowerShell errors), and stop when it fails.
function Invoke-Check([string]$What, [string]$Command) {
    Write-Host "== $What"
    cmd /c $Command
    if ($LASTEXITCODE -ne 0) { throw "$What failed (exit code $LASTEXITCODE): $Command" }
}

Push-Location "$root\web"
try {
    if (-not (Test-Path node_modules)) { Invoke-Check 'frontend: install' 'npm ci' }
    Invoke-Check 'frontend: lint' 'npm run lint'
    Invoke-Check 'frontend: test' 'npm test'
    Invoke-Check 'frontend: types and build' 'npm run build'
} finally { Pop-Location }

Push-Location $root
try {
    Invoke-Check 'go: build' 'go build ./...'
    Invoke-Check 'go: vet' 'go vet ./...'
    Invoke-Check 'go: test' 'go test ./... -count=1'
} finally { Pop-Location }
Write-Host 'every check passed'
