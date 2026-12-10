import { useState } from "react"
import { ChartColumn } from "lucide-react"

import type { CardDetail, DeadlockReport, Finding } from "@/api"
import { archiveTableFixId } from "@/api-tables"
import { BlockingHistoryPanel } from "@/components/blocking-history-panel"
import { DeadlocksPanel } from "@/components/deadlocks-panel"
import { FindingCard } from "@/components/finding-card"
import { PerformanceTrendBlock } from "@/components/performance-trend"
import { SamplePanel } from "@/components/sample-panel"
import { FindingContext } from "@/lib/finding-context"
import { formatUptime, formatWhen } from "@/lib/format"
import type { HandoverContext } from "@/lib/handover"
import { blockingPath, queryPath, tuningPath } from "@/lib/paths"

import { Part, type CardFindingsProps, type CardKit, type CardPartProps } from "./kit"

// The Performance card's own parts: better or worse than usual first, the findings by clock, then the
// live sample, the deadlock report (DLK01 shows in its panel only) and the blocking history.
export const performanceKit: CardKit = {
  // Phase 5c: the Performance card's "Tuning report" (docs/phase5c-contract.md).
  links: (serverId, database) => [{ label: "Tuning report", to: tuningPath(serverId, database), icon: ChartColumn }],
  Top: PerformanceTop,
  Middle: PerformanceMiddle,
  Findings: ClockSections,
  panelCheck: "DLK01",
  panelFindings: (detail) => [...(detail.deadlocks?.findings ?? []), ...(detail.blockingHistory?.findings ?? [])],
  // A deadlock finding has its own as-of: when the report was read.
  contextFor: (f, detail, card) => (detail.deadlocks?.findings.includes(f) ? deadlockContext(detail, card) : undefined),
  // A costly query's archive is titled by itself ("Archive or delete old rows"), not by the finding.
  fixTitle: (f, fixId, fixes) =>
    f.checkId === "QRY01" && fixId === archiveTableFixId ? fixes?.find((x) => x.id === fixId)?.title : undefined,
  // Where a finding's next read lives (docs/phase4c-contract.md): a costly query opens its page, a
  // blocking or open-transaction finding opens the chain.
  investigate: (f, serverId, database) => {
    if (f.checkId === "QRY01") {
      const hash = /Query hash: (0x[0-9A-Fa-f]+)/.exec(f.evidence ?? "")?.[1]
      return hash ? { to: queryPath(serverId, database, hash) } : undefined
    }
    if (f.checkId === "ACT01" || f.checkId === "ACT02") return { to: blockingPath(serverId, database) }
    return undefined
  },
}

function deadlockContext(detail: CardDetail, card: HandoverContext): HandoverContext {
  return detail.deadlocks ? { ...card, asOf: formatWhen(detail.deadlocks.capturedAt) } : card
}

// Phase 5k: better or worse than usual, and what made the difference (docs/phase5k-contract.md).
function PerformanceTop({ serverId, database, detail }: CardPartProps) {
  if (!detail.trend) return null
  return (
    <Part id="trend">
      <PerformanceTrendBlock trend={detail.trend} serverId={serverId} database={database} />
    </Part>
  )
}

function PerformanceMiddle({ serverId, database, detail, handover, patch }: CardPartProps) {
  return (
    <FindingContext.Provider value={deadlockContext(detail, handover)}>
      <Part id="sample">
        <SamplePanel serverId={serverId} database={database} />
      </Part>
      <Part id="deadlocks">
        {/* A report just read shows at once, until a detail read carries it (or a newer one) itself. */}
        <DeadlocksPanel
          serverId={serverId}
          database={database}
          report={detail.deadlocks}
          onResult={(report) => patch((d) => (hasDeadlocksSince(d, report) ? d : withDeadlocks(d, report)))}
        />
      </Part>
      {/* Phase 5d: a week of blocking from system_health (docs/phase5d-contract.md). */}
      <Part id="blocking-history">
        <BlockingHistoryPanel serverId={serverId} database={database} report={detail.blockingHistory} />
      </Part>
    </FindingContext.Provider>
  )
}

// The Performance card after a deadlock report run: the report, and DLK01 in the checks list following
// it (no findings passed, any finding a finding).
function withDeadlocks(detail: CardDetail, report: DeadlockReport): CardDetail {
  const status = report.findings.length === 0 ? "passed" : "finding"
  return {
    ...detail,
    deadlocks: report,
    checks: detail.checks.map((c) => (c.checkId === "DLK01" ? { ...c, status, note: "" } : c)),
  }
}

function hasDeadlocksSince(detail: CardDetail, report: DeadlockReport): boolean {
  const stored = detail.deadlocks?.capturedAt
  return !!stored && new Date(stored).getTime() >= new Date(report.capturedAt).getTime()
}

// The Performance card's two clocks, kept apart (docs/phase3e-contract.md): what is happening now, the
// counters since the restart, and the 7-day history (Query Store, deadlocks). A finding without a clock
// counts since the restart.
const clockHeadings: { clock: NonNullable<Finding["clock"]>; title: string }[] = [
  { clock: "now", title: "Right now" },
  { clock: "since-restart", title: "Since restart" },
  { clock: "window", title: "Last 7 days" },
]

// The Performance card's findings under "Right now", "Since restart (5 days)" and "Last 7 days", each in
// the ranked order; a heading without findings is left out. startedAt (from the overview, when there is
// one) says how long "since restart" is.
function ClockSections({ findings, startedAt, onApply, investigate }: CardFindingsProps) {
  // Only what needs attention shows at first: Critical, High and Medium. Low and Info are the smaller
  // things, folded behind one switch that the browser remembers. The severity is judged by the checks;
  // the screen only folds. Checks that could not run are in the checks list below and never fold.
  const [everything, setEverything] = useState(() => localStorage.getItem(showSmallerKey) === "1")
  if (findings.length === 0) {
    return (
      <section className="grid gap-3" aria-label="Findings">
        <h2 className="font-medium">Findings</h2>
        <p className="rounded-xl border border-dashed p-4 text-muted-foreground">
          No findings. Nothing on this card needs doing.
        </p>
      </section>
    )
  }
  const smaller = findings.filter(isSmaller).length
  const shown = everything ? findings : findings.filter((f) => !isSmaller(f))
  const flip = () => {
    localStorage.setItem(showSmallerKey, everything ? "0" : "1")
    setEverything(!everything)
  }
  return (
    <>
      {smaller > 0 && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-dashed px-4 py-2 text-sm text-muted-foreground">
          <span>
            {everything
              ? `Showing everything, with ${smaller} smaller ${smaller === 1 ? "thing" : "things"} that need no action now.`
              : shown.length === 0
                ? `Nothing here needs attention now. ${smaller} smaller ${smaller === 1 ? "thing is" : "things are"} folded away.`
                : `Showing what needs attention. ${smaller} smaller ${smaller === 1 ? "thing is" : "things are"} folded away.`}
          </span>
          <button type="button" className="text-primary hover:underline" onClick={flip} aria-pressed={everything}>
            {everything ? "Show only what needs attention" : "Show everything"}
          </button>
        </div>
      )}
      {clockHeadings.map(({ clock, title }) => {
        const group = shown.filter((f) => (f.clock ?? "since-restart") === clock)
        if (group.length === 0) return null
        const heading = clock === "since-restart" && startedAt ? `${title} (${formatUptime(startedAt)})` : title
        return (
          <section key={clock} className="grid gap-3" aria-label={title}>
            <h2 className="font-medium">{heading}</h2>
            {group.map((f, i) => (
              <FindingCard key={`${f.checkId}/${f.object}/${i}`} finding={f} onApply={onApply} investigate={investigate?.(f)} />
            ))}
          </section>
        )
      })}
    </>
  )
}

// showSmallerKey remembers the Performance card's switch in the browser.
const showSmallerKey = "kakapo.showSmaller"

// isSmaller: a finding of Low or Info severity, as its check ranked it.
const isSmaller = (f: Finding) => f.severity === "Low" || f.severity === "Info"
