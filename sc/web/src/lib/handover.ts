// Copy on the card page. Every Copy text is written by kakapo (internal/domain/handover.go) and copied as it
// is: a finding's block, the decision row's, the maintenance plan's. What is left here: the label of the Copy
// button, the two words the finding card shows on screen by the same rule as the block (findingObject,
// machineWords), "Copy all" and the decision row's Copy as joins of the blocks, and a fix preview's Copy script. Pure functions with
// type-only imports, so web/scripts/handover.test.ts can run them under plain node.

import type { Card, Decision, DecisionRecord, Finding, Owner } from "@/api"

// Where the page is, for the two words the finding card shows itself: the server and the database. An empty
// field leaves its part out.
export interface HandoverContext {
  server: string
  database: string
  // The machine SQL Server runs on, and whether kakapo runs there too: a step done on the server names it.
  machine?: string
  onServer?: boolean
}

// Where a step that needs hands on the server is done: "on the SQL Server machine, SQL01". The label on the
// finding card; the block says the same (MachineWords in internal/domain/handover.go).
export function machineWords(ctx: Pick<HandoverContext, "machine">): string {
  return `on the SQL Server machine${ctx.machine ? `, ${ctx.machine}` : ""}`
}

// The Copy button on a finding, named after who the block is for.
export function copyLabel(owner: Owner): string {
  if (owner === "Client IT") return "Copy for IT"
  if (owner === "Vendor") return "Copy for the vendor"
  return "Copy"
}

// What the finding is about (the table, file, column or job: Finding.object), or "" when it only repeats
// the database or the server the page already names. Without it "a heap with no index, 409 MB" leaves
// the reader asking which table. The block follows the same rule (HandoverObject in
// internal/domain/handover.go); the two are pinned with the same cases.
export function findingObject(f: Pick<Finding, "object">, ctx: Pick<HandoverContext, "server" | "database">): string {
  const o = f.object?.trim() ?? ""
  const bare = (s: string) => s.trim().replace(/^\[(.*)\]$/, "$1").toLowerCase()
  if (!o || bare(o) === bare(ctx.database) || bare(o) === bare(ctx.server)) return ""
  return o
}

export const DASHES = "-".repeat(40)

// The findings one owner gets in a "Copy all" block: theirs, without the Info notes.
export function findingsFor(findings: Finding[], owner: Owner): Finding[] {
  return findings.filter((f) => f.owner === owner && f.severity !== "Info")
}

// "Copy all for IT" / "Copy all for the vendor": the card title and question, the verdict, then every
// finding's block as kakapo wrote it, separated by a line of dashes. It is joined here, not sent, because
// the page shows a panel's result at once (a deadlock report just read), before any card read carries it.
export function handoverAll(card: Pick<Card, "title" | "question" | "verdict">, findings: Finding[]): string {
  const head = [card.title, card.question, card.verdict].filter(Boolean).join("\n")
  return [head, ...findings.map((f) => f.handover ?? "").filter(Boolean)].join(`\n\n${DASHES}\n\n`)
}

// A card's page as text, for the assistant (lib/assistant.ts): the card's head, every finding's block as
// kakapo wrote it, the Info notes too, and the maintenance plan's text when the card shows the plan. A join,
// as "Copy all" is: nothing is worded here.
export function cardPageText(card: Pick<Card, "title" | "question" | "verdict">, findings: Finding[], plan?: string): string {
  return [handoverAll(card, findings), plan ?? ""].filter(Boolean).join(`\n\n${DASHES}\n\n`)
}

// A fix preview's Copy script: the statement, then the rollback when there is one. The rollback lines are
// commented out, so running the whole copied script applies the change and does not undo it at once.
export function scriptText(statement: string, rollback: string): string {
  if (!rollback.trim()) return statement
  const commented = rollback
    .trim()
    .split(/\r?\n/)
    .map((line) => (line ? `-- ${line}` : "--"))
    .join("\n")
  return `${statement}\n\n-- Rollback:\n${commented}`
}

// The decision row's Copy: the block kakapo wrote when the page was read, then what it wrote for each record
// made on the page since, oldest first. A record the block already carries is left out: once the page was read
// again, the block's own "Decision" section says it, and "Decided since" under a later "As of" would be false.
// The page joins and words nothing.
export function decisionCopyText(
  decision: Pick<Decision, "handover" | "history">,
  recorded: Pick<DecisionRecord, "id" | "handover">[],
): string {
  const known = new Set(decision.history.map((r) => r.id))
  const since = recorded.filter((r) => !known.has(r.id)).reverse()
  return [decision.handover ?? "", ...since.map((r) => r.handover ?? "")].filter(Boolean).join("\n\n")
}
