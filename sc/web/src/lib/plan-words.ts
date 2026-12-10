// The Maintenance plan row's words: a piece's status and the job behind it. kakapo says the same in the
// plan's Copy block (PlanStatusWord and PlanJobWords in internal/domain/handover.go); the two are pinned
// with the same cases. Pure functions with type-only imports, so web/scripts/handover.test.ts can run them.

import type { PlanPiece, PlanStatus } from "@/api"

export const planStatusWords: Record<PlanStatus, string> = {
  "in-place": "in place",
  "other-job": "in place (another job)",
  "never-ran": "not run yet",
  missing: "missing",
  disabled: "disabled",
  failing: "failing",
  "not-needed": "not needed",
  optional: "optional",
  unknown: "not read",
  overdue: "not run",
}

// A status kakapo's page has no words for is shown as it is.
export function planStatusWord(status: string): string {
  return (planStatusWords as Record<string, string>)[status] ?? status
}

// "kakapo: Shop full backup, daily 22:00; last run 2026-11-03 22:00 (succeeded, 4 min); next 2026-11-04 22:00".
export function planJobWords(p: Pick<PlanPiece, "job" | "schedule" | "lastRun" | "lastOutcome" | "lastDuration" | "nextRun">): string {
  const parts = [`${p.job}${p.schedule ? `, ${p.schedule}` : ""}`]
  if (p.lastRun) {
    const how = [p.lastOutcome, p.lastDuration].filter(Boolean).join(", ")
    parts.push(`last run ${p.lastRun}${how ? ` (${how})` : ""}`)
  } else {
    parts.push("not run yet")
  }
  if (p.nextRun) parts.push(`next ${p.nextRun}`)
  return parts.join("; ")
}
