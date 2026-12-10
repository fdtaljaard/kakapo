// On SQL Server Express, which has no SQL Server Agent, a finding's Apply installs kakapo's maintenance
// procedure in place of an Agent job (docs/sql-express-backups.md). The fix is titled by itself, on
// whichever card the finding sits (Backups and Upkeep); undefined for any other fix.
export function expressFixTitle(fixId: string): string | undefined {
  return fixId === "install-maintenance-proc" ? "Install the maintenance procedure" : undefined
}
