// What the page still words about Copy (docs/phase4a-contract.md). Every Copy block is written by kakapo and
// tested there (internal/domain/handover_test.go); here: the Copy label, "Copy all" as a join of the blocks,
// the decision row's Copy as a join too, the Copy script, and the words the page shares with a block, pinned with the same cases as in Go (the
// finding card's findingObject and machineWords, the Maintenance plan row's status and job words).
// vitest is not set up, so this runs under plain node, which strips the types:
//   node --experimental-strip-types --test scripts/handover.test.ts   (from web/; node 23.6+ needs no flag)

import { test } from "node:test"
import assert from "node:assert/strict"

import type { DecisionRecord, Finding } from "../src/api.ts"
import { cardPageText, copyLabel, decisionCopyText, findingObject, findingsFor, handoverAll, machineWords, scriptText } from "../src/lib/handover.ts"
import { planJobWords, planStatusWord } from "../src/lib/plan-words.ts"

const bak02: Finding = {
  checkId: "BAK02",
  title: "Transaction log backups",
  severity: "High",
  owner: "Client IT",
  when: "Online",
  effort: "Quick win",
  object: "GraniteTest",
  finding: "Database uses FULL recovery but its log has never been backed up.",
  why: "The log keeps growing until it is backed up.",
  doThis: "Schedule log backups every 15 minutes.",
  thenCheck: "Re-run: BAK02 gone.",
  evidence: "Log file size: 18432 MB.",
  handover: "Transaction log backups (BAK02, High)\n\nWhat was found\nNever backed up.",
}

test("labels by owner", () => {
  assert.equal(copyLabel("Client IT"), "Copy for IT")
  assert.equal(copyLabel("Vendor"), "Copy for the vendor")
  assert.equal(copyLabel("Us"), "Copy")
})

test("copy all: the owner's actionable findings under the card, each block as kakapo wrote it", () => {
  const info: Finding = { ...bak02, checkId: "BAK05", severity: "Info" }
  const vendor: Finding = { ...bak02, checkId: "DBC06", owner: "Vendor" }
  const mine = findingsFor([bak02, info, vendor], "Client IT")
  assert.deepEqual(mine, [bak02])
  const second: Finding = { ...bak02, handover: "The second block." }
  const unsent: Finding = { ...bak02, handover: undefined }
  const text = handoverAll({ title: "Backups and data safety", question: "Could you lose data?", verdict: "V." }, [bak02, unsent, second])
  const parts = text.split(`\n\n${"-".repeat(40)}\n\n`)
  assert.deepEqual(parts, ["Backups and data safety\nCould you lose data?\nV.", bak02.handover, "The second block."])
})

test("copy script: the statement, then the rollback commented out", () => {
  assert.equal(scriptText("ALTER X;", ""), "ALTER X;")
  assert.equal(scriptText("ALTER X;", "ALTER Y;\n\nGO"), "ALTER X;\n\n-- Rollback:\n-- ALTER Y;\n--\n-- GO")
})

test("a card's page as text for the assistant: every block, the Info notes too, then the plan", () => {
  const card = { title: "Upkeep", question: "Is it looked after?", verdict: "One thing to do." }
  const findings = [
    { handover: "Block one", owner: "ClientIT", severity: "High" },
    { handover: "A note", owner: "Vendor", severity: "Info" },
    { owner: "Vendor", severity: "Low" }, // sent with no text: left out
  ] as Finding[]
  const dashes = `\n\n${"-".repeat(40)}\n\n`
  const head = "Upkeep\nIs it looked after?\nOne thing to do."
  assert.equal(cardPageText(card, findings, "The plan"), [head, "Block one", "A note", "The plan"].join(dashes))
  assert.equal(cardPageText(card, [], undefined), head)
})

test("a decision's Copy: the block as read, then each record made since, and none the block already carries", () => {
  const block = "Row versioning (DEC01): Worth considering\n\nDecision\nKept off on 2026-11-06: vendor"
  const first = { id: 7, handover: "Decided since\nDecide later, on 2026-12-10" }
  const second = { id: 8, handover: "Decided since\nKept off on 2026-12-10: still the vendor's call" }
  // Nothing recorded on the page: the block alone. No block (an older answer): nothing to copy.
  assert.equal(decisionCopyText({ handover: block, history: [] }, []), block)
  assert.equal(decisionCopyText({ history: [] }, []), "")
  // Recorded on the page, newest first as the row keeps them: added oldest first.
  assert.equal(decisionCopyText({ handover: block, history: [] }, [second, first]), [block, first.handover, second.handover].join("\n\n"))
  // The page was read again: its block carries record 7 now, so only record 8 is "since".
  const reread = { handover: block, history: [{ id: 7 }] as DecisionRecord[] }
  assert.equal(decisionCopyText(reread, [second, first]), [block, second.handover].join("\n\n"))
  assert.equal(decisionCopyText({ ...reread, history: [{ id: 8 }, { id: 7 }] as DecisionRecord[] }, [second, first]), block)
})

// The Maintenance plan row's words, with the same cases as TestPlanWords in internal/domain/handover_test.go:
// kakapo says them in the plan's Copy block, the row says them on screen.
test("the maintenance plan's words (as PlanStatusWord and PlanJobWords in Go)", () => {
  const statuses: [string, string][] = [
    ["in-place", "in place"],
    ["other-job", "in place (another job)"],
    ["never-ran", "not run yet"],
    ["missing", "missing"],
    ["disabled", "disabled"],
    ["failing", "failing"],
    ["not-needed", "not needed"],
    ["optional", "optional"],
    ["unknown", "not read"],
    ["overdue", "not run"],
    ["something-new", "something-new"],
  ]
  for (const [status, want] of statuses) assert.equal(planStatusWord(status), want, `status "${status}"`)
  assert.equal(
    planJobWords({ job: "kakapo: Shop full backup", schedule: "daily 22:00", lastRun: "2026-11-03 22:00", lastOutcome: "succeeded", lastDuration: "4 min", nextRun: "2026-11-04 22:00" }),
    "kakapo: Shop full backup, daily 22:00; last run 2026-11-03 22:00 (succeeded, 4 min); next 2026-11-04 22:00",
  )
  assert.equal(planJobWords({ job: "Nightly", lastRun: "2026-11-03 01:00", lastOutcome: "failed" }), "Nightly; last run 2026-11-03 01:00 (failed)")
  assert.equal(planJobWords({ job: "Nightly", lastRun: "2026-11-03 01:00" }), "Nightly; last run 2026-11-03 01:00")
  assert.equal(planJobWords({ job: "Nightly", schedule: "Sunday 01:00" }), "Nightly, Sunday 01:00; not run yet")
})

test("the finding's object is shown unless it repeats the database or server (as HandoverObject in Go)", () => {
  const place = { server: "SQL01\\WMS", database: "Stock" }
  const cases: [string, string][] = [
    ["[Stock]", ""],
    ["sql01\\wms", ""],
    ["", ""],
    ["  ", ""],
    ["tempdb", "tempdb"],
    [" [dbo].[Bin] ", "[dbo].[Bin]"],
  ]
  for (const [object, want] of cases) assert.equal(findingObject({ object }, place), want, `object "${object}"`)
})

// BAK02 has two ways out, each its own Apply (docs/phase3g-contract.md, revision 3).
import { twoWaysChoices } from "../src/lib/two-ways.ts"

test("a finding with two fixes gets one named Apply for each", () => {
  const fixes = [
    { id: "backup-schedule", title: "Create a backup schedule", target: "kakapo: GraniteTest log backup (every 15 minutes)" },
    { id: "recovery-model", title: "Change the recovery model", target: "SIMPLE" },
  ]
  assert.deepEqual(twoWaysChoices({ fixId: "backup-schedule", altFixId: "recovery-model" }, fixes), [
    { label: "Schedule log backups", fixId: "backup-schedule" },
    { label: "Switch to SIMPLE", fixId: "recovery-model" },
  ])
  // On Express the log backups come from kakapo's maintenance procedure.
  assert.deepEqual(twoWaysChoices({ fixId: "install-maintenance-proc", altFixId: "recovery-model" }, fixes), [
    { label: "Install the maintenance procedure", fixId: "install-maintenance-proc" },
    { label: "Switch to SIMPLE", fixId: "recovery-model" },
  ])
  // One fix, or none: the ordinary single Apply.
  assert.equal(twoWaysChoices({ fixId: "backup-schedule" }, fixes), undefined)
  assert.equal(twoWaysChoices({ altFixId: "recovery-model" }, fixes), undefined)
  assert.equal(twoWaysChoices({}), undefined)
})

test("a step done on the SQL Server machine names the machine (as MachineWords in Go)", () => {
  assert.equal(machineWords({ machine: "SQL01" }), "on the SQL Server machine, SQL01")
  assert.equal(machineWords({}), "on the SQL Server machine")
})
