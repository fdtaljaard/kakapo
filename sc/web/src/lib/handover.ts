// Copy on the card page. A finding's block is written by kakapo (Finding.handover, internal/domain/handover.go)
// and copied as it is. What is left here: the label of the Copy button, the two words the finding card shows
// on screen by the same rule as the block (findingObject, machineWords), "Copy all" as a join of the blocks,
// a fix preview's Copy script, and the decision row's block, which is still worded here. Pure functions with
// type-only imports, so web/scripts/handover.test.ts can run them under plain node.

import type { Card, Decision, Finding, Owner } from "@/api"

// Where the page is: the server and database, the card's as-of as the card shows it ("09:21", "yesterday
// 16:40"), and the kakapo build stamp. The finding card uses the names; the decision row and the maintenance
// plan put all of it in their own Copy blocks. An empty field leaves its part out.
export interface HandoverContext {
  server: string
  database: string
  asOf: string
  version: string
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

function section(label: string, text: string | undefined): string {
  const body = text?.trim()
  return body ? `${label}\n${body}` : ""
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

// Phase 5m: a decision's row as a hand-over block (docs/phase5m-contract.md, section 1): the verdict and its
// sentence, what kakapo found, what to do first, what it costs, the record and the sources.
export function decisionHandoverText(d: Decision, ctx: HandoverContext): string {
  const where = [ctx.server, ctx.database].filter(Boolean).join(" / ")
  const head = [`${d.title} (${d.checkId}): ${d.tag}${where ? ` on ${where}` : ""}`]
  if (ctx.asOf) head.push(`As of ${ctx.asOf}`)
  const lines = (ls: { label: string; text: string; window?: string }[]) =>
    ls.map((l) => `- ${l.label}: ${l.text}${l.window ? ` (${l.window})` : ""}`).join("\n")
  return [
    head.join("\n"),
    section("Question", d.question),
    section("Verdict", d.sentence),
    section("What kakapo found", lines(d.found)),
    section("Do first", d.doFirst.map((s) => `- ${s.text}`).join("\n")),
    section("What it costs", [lines(d.costs), d.notMeasured ?? "", lines(d.facts)].filter(Boolean).join("\n")),
    section("Decision", d.recordLine ? `${d.recordLine}${d.reviewDue ? " (review due)" : ""}` : ""),
    section("Then check", d.thenCheck),
    section("Sources", d.sources.join("\n")),
    ctx.version ? `From kakapo build ${ctx.version}` : "",
  ]
    .filter(Boolean)
    .join("\n\n")
}
