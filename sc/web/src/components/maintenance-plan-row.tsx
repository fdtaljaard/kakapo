import { Check, ChevronRight, Copy } from "lucide-react"

import type { Fix, MaintenancePlan, PlanPiece, PlanStatus } from "@/api"
import { CopyFallback } from "@/components/statement-block"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible"
import { planJobWords, planStatusWord } from "@/lib/plan-words"
import { useCopy } from "@/lib/use-copy"

// The colour of a line's status word: green when the piece runs, amber when it needs doing, red when it
// fails, quiet when nothing is asked. The word itself is in lib/plan-words.ts.
const statusTones: Record<PlanStatus, string> = {
  "in-place": "text-emerald-600 dark:text-emerald-400",
  "other-job": "text-emerald-600 dark:text-emerald-400",
  "never-ran": "text-sky-600 dark:text-sky-400",
  missing: "text-amber-600 dark:text-amber-400",
  disabled: "text-amber-600 dark:text-amber-400",
  failing: "text-destructive",
  "not-needed": "text-muted-foreground",
  optional: "text-muted-foreground",
  unknown: "text-muted-foreground",
  overdue: "text-destructive",
}

// Phase 5p: on SQL Server Express the plan is one procedure kakapo installs, so the row's one button says so.
const installProcFixId = "install-maintenance-proc"
// Phase 5u: the Index maintenance row installs Ola Hallengren's IndexOptimize first; its button says so.
export const installOlaFixId = "install-ola-index"

// The Upkeep card's Maintenance plan row (docs/phase5b-contract.md): one line per piece of regular maintenance
// with its status word in colour, the job and its last and next run, and Create where kakapo can make it (the
// piece's own fix, with the options that fit the plan's times); "Set up the maintenance plan" when anything is
// missing (the composite fix); "Copy for IT", the whole plan as a table with its sources, as kakapo wrote it
// (MaintenancePlan.handover); and a "Why these times" fold.
export function MaintenancePlanRow({
  plan,
  fixes,
  onCreate,
  onSetUp,
}: {
  plan?: MaintenancePlan
  fixes?: Fix[]
  onCreate: (piece: PlanPiece) => void
  onSetUp: (fix: Fix) => void
}) {
  const { status, fallback, copy, dismiss } = useCopy()
  if (!plan) return null
  const setUp = plan.fixId ? fixes?.find((f) => f.id === plan.fixId) : undefined
  const inPlace = plan.pieces.filter((p) => p.status === "in-place" || p.status === "other-job").length
  const description = plan.note
    ? plan.note
    : plan.missing > 0
      ? `${plan.missing === 1 ? "One piece" : `${plan.missing} pieces`} of the regular maintenance this server needs ${plan.missing === 1 ? "is" : "are"} missing. Create previews one piece; Set up the maintenance plan previews creating every missing piece in one go, at times that do not overlap.`
      : `${inPlace} of ${plan.pieces.length} pieces run on a schedule; nothing is missing.`
  return (
    <Card>
      <CardHeader>
        <CardTitle>Maintenance plan</CardTitle>
        <CardDescription className="break-words">{description}</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-3">
        <ul className="grid divide-y rounded-xl border" aria-label="Pieces of the maintenance plan">
          {plan.pieces.map((p) => (
            <PieceLine key={`${p.id}/${p.title}`} piece={p} onCreate={() => onCreate(p)} />
          ))}
        </ul>
        <div className="flex flex-wrap items-center gap-2">
          {setUp && (
            <Button size="sm" onClick={() => onSetUp(setUp)}>
              {setUp.id === installProcFixId ? "Install the maintenance procedure" : "Set up the maintenance plan"}
            </Button>
          )}
          {plan.handover && (
            <Button variant="outline" size="sm" onClick={() => copy(plan.handover ?? "")}>
              {status === "copied" ? <Check /> : <Copy />}
              {status === "copied" ? "Copied" : "Copy for IT"}
            </Button>
          )}
        </div>
        {fallback && <CopyFallback text={fallback} onClose={dismiss} />}
        <Collapsible>
          <CollapsibleTrigger asChild>
            <Button variant="ghost" size="sm" className="group -ml-2.5 w-fit text-muted-foreground">
              <ChevronRight className="transition-transform group-data-[state=open]:rotate-90" />
              Why these times
            </Button>
          </CollapsibleTrigger>
          <CollapsibleContent className="grid gap-2 pt-1 text-sm">
            <p className="break-words">{plan.order}</p>
            <dl className="grid gap-2">
              {sourcesOf(plan).map((p) => (
                <div key={p.id} className="grid gap-0.5">
                  <dt className="font-medium">
                    {p.title} <span className="font-normal text-muted-foreground">({p.cadence})</span>
                  </dt>
                  <dd className="text-muted-foreground break-words">{p.source}</dd>
                </div>
              ))}
            </dl>
          </CollapsibleContent>
        </Collapsible>
      </CardContent>
    </Card>
  )
}

function PieceLine({ piece: p, onCreate }: { piece: PlanPiece; onCreate: () => void }) {
  const tone = statusTones[p.status] ?? "text-muted-foreground"
  const creatable = !!p.fixId && (p.status === "missing" || p.status === "disabled" || p.status === "optional")
  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-1 px-3 py-2">
      <div className="grid min-w-0 flex-1 gap-0.5">
        <div className="flex flex-wrap items-baseline gap-x-2">
          <span className="font-medium break-words">{p.title}</span>
          <span className={`text-sm font-medium ${tone}`}>{planStatusWord(p.status)}</span>
          <span className="text-xs text-muted-foreground break-words">kakapo proposes {p.cadence}</span>
        </div>
        {p.job && <p className="text-sm break-words">{planJobWords(p)}</p>}
        {p.note && <p className="text-xs text-muted-foreground break-words">{p.note}</p>}
      </div>
      {creatable && (
        <Button variant="outline" size="sm" onClick={onCreate}>
          {p.fixId === installOlaFixId ? "Install" : "Create"}
        </Button>
      )}
    </li>
  )
}

// The sources once per kind of piece (the archive lines share one).
function sourcesOf(plan: MaintenancePlan): PlanPiece[] {
  const seen = new Set<string>()
  return plan.pieces.filter((p) => {
    if (seen.has(p.id)) return false
    seen.add(p.id)
    return true
  })
}
