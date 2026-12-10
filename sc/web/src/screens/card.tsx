import { useCallback, useEffect, useState, type ReactNode } from "react"
import { Link, useParams } from "react-router-dom"
import { Check, Copy, Loader2, RotateCw, XCircle } from "lucide-react"

import type { CardDetail, Card as CardData, Finding, Fix, Overview, Owner } from "@/api"
import { kitFor } from "@/cards"
import type { ApplyChoice, CardKit, CardLink, CardPartProps, FixAsk, Investigate } from "@/cards/kit"
import { ChecksList } from "@/components/checks-list"
import { FindingCard } from "@/components/finding-card"
import { FixDialog } from "@/components/fix-dialog"
import { StillRunningNotice } from "@/components/fix-progress"
import { CardStatusLine } from "@/components/instance-card"
import { PageCrumbs } from "@/components/page-crumbs"
import { NotFound, PageShell } from "@/components/page-shell"
import { CopyFallback } from "@/components/statement-block"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"
import { Skeleton } from "@/components/ui/skeleton"
import { useCardDetail } from "@/hooks/use-card-detail"
import { useScrollToHash } from "@/hooks/use-scroll-to-hash"
import { useSharedOverview, type SharedOverview } from "@/hooks/use-shared-overview"
import { useServers } from "@/hooks/use-servers"
import { FindingContext } from "@/lib/finding-context"
import { formatWhen } from "@/lib/format"
import { usePageText } from "@/lib/assistant"
import { cardPageText, findingsFor, handoverAll, type HandoverContext } from "@/lib/handover"
import { useCopy } from "@/lib/use-copy"
import { twoWaysChoices } from "@/lib/two-ways"
import { databasePagePath, instancePath } from "@/lib/paths"

// "/instances/:id/databases/:db/cards/:card": the frame of one card (title, question, status, verdict)
// and what sits behind it, for one database (docs/phase3a-contract.md). The card detail is read on load
// and on Refresh; the frame shows the cached overview's card until it arrives.
//
// This page is the same for every card. What one card adds (its rows and panels, its header links, how
// its fixes are titled) is that card's kit, in src/cards, picked by the card's id: no card, fix or check
// is named here (docs/architecture-review-2026-12-09.md, section 6).
export function CardScreen() {
  const params = useParams()
  const id = Number(params.id)
  const database = params.db ?? ""
  const shared = useSharedOverview(id, database)
  if (!Number.isInteger(id) || id <= 0) return <NotFound what="There is no such instance." />
  if (!database) return <NotFound what="There is no such database." />
  if (!shared) return <NotFound what="This card is outside its instance." />
  return (
    <CardPage
      key={`${id}/${database}/${params.card}`}
      serverId={id}
      database={database}
      cardId={params.card ?? ""}
      ov={shared}
    />
  )
}

function CardPage({
  serverId,
  database,
  cardId,
  ov,
}: {
  serverId: number
  database: string
  cardId: string
  ov: SharedOverview
}) {
  const { load } = useServers()
  const kit = kitFor(cardId)
  const followsOverview = !!kit.followsOverview
  // Phase 5x: the overview is the instance layout's one read of this database, which a kit may follow
  // (Setup's Query Store row) and every card borrows for the frame while its detail loads. The card a
  // detail carries goes back to the layout, so the tree's dot follows it (docs/phase5x-contract.md).
  const det = useCardDetail(serverId, database, cardId)
  const { updateCard, updatePlan } = ov
  useEffect(() => {
    if (!det.detail) return
    updateCard(det.detail.card)
    if (det.detail.maintenancePlan?.summary) updatePlan(det.detail.maintenancePlan.summary)
  }, [det.detail, updateCard, updatePlan])
  useScrollToHash(!!det.detail)
  // A result one of the card's panels just read (a report, an estimate) shows at once, laid over the
  // detail until a detail read carries it itself: the kit says how.
  const [overlay, setOverlay] = useState<((d: CardDetail) => CardDetail) | null>(null)
  const patch = useCallback((change: (d: CardDetail) => CardDetail) => setOverlay(() => change), [])
  const detail = det.detail && overlay ? overlay(det.detail) : det.detail
  // The fix being previewed (a finding's Apply or one of the card's rows), and the overview that was on
  // screen when one was applied.
  const [fixing, setFixing] = useState<FixAsk | null>(null)
  const [appliedOn, setAppliedOn] = useState<Overview | null | undefined>(undefined)
  // Phase 4f: the dialog was closed while its long fix still runs in the background.
  const [stillRunning, setStillRunning] = useState<string | null>(null)

  // What the assistant is handed when the person asks about this page: every block the page draws.
  const card = det.detail?.card ?? ov.cards?.find((c) => c.id === cardId)
  usePageText(card?.title ?? "", detail && card ? cardPageText(card, pageFindings(detail, kit), detail.maintenancePlan?.handover) : null)

  const server = load.kind === "ready" ? load.value.find((s) => s.id === serverId) : undefined
  if (load.kind === "ready" && !server) return <NotFound what="This instance is not registered (any more)." />
  if (det.notFound) return <NotFound what="There is no such card." />

  // Where the page is, for the two words the finding card shows itself (its object and its "Do this" label):
  // @@SERVERNAME from the overview when there is one, else the registered host. Every Copy block is written
  // by kakapo and says where and when itself.
  const handover: HandoverContext = {
    server: ov.overview?.instance.serverName || server?.host || "",
    database,
    machine: ov.overview?.instance.machineName || undefined,
    onServer: ov.overview?.instance.onServer,
  }
  const copyAll = detail && card ? copyAllBlocks(card, detail, kit) : []

  const loading = det.loading || (followsOverview && ov.loading)
  const error = det.error ?? (followsOverview ? ov.error : null)
  const refresh = () => {
    det.refresh()
    if (followsOverview) ov.refresh()
  }

  // After an apply the card is read again, so the finding goes (or changes) and the status line
  // follows; the dialog stays open on its result until closed. A kit that follows the overview waits
  // for the overview read after the apply, so it never shows the old state under a fresh detail.
  const applied = () => {
    if (followsOverview) setAppliedOn(ov.overview)
    refresh()
  }
  // A finding's fix is titled by the finding, unless the card's kit titles it.
  const applyFinding = (f: Finding, options?: Record<string, string>, fixId = f.fixId) => {
    if (!fixId) return
    const title = kit.fixTitle?.(f, fixId, detail?.fixes) ?? f.title
    setFixing({ fixId, title, options: options ?? fixOptionsFor(f, detail?.fixes, fixId) })
  }
  const parts: CardPartProps | null = detail
    ? {
        serverId,
        database,
        detail,
        overview: appliedOn === ov.overview ? null : ov.overview,
        handover,
        fix: setFixing,
        patch,
      }
    : null
  const Top = kit.Top
  const Middle = kit.Middle

  return (
    <PageShell>
      <div className="grid gap-3">
        <PageCrumbs
          crumbs={[
            { label: server?.name ?? ov.overview?.instance.name ?? null, to: instancePath(serverId) },
            { label: database, to: databasePagePath(serverId, database) },
            { label: card?.title ?? null },
          ]}
        />
        {card ? (
          <CardFrame
            card={card}
            checking={loading}
            onRefresh={refresh}
            copyAll={copyAll}
            links={kit.links?.(serverId, database)}
          />
        ) : (
          loading && <FrameSkeleton />
        )}
      </div>

      {error && (
        <Alert variant="destructive">
          <XCircle />
          <AlertTitle>Could not read the card</AlertTitle>
          <AlertDescription className="break-words">
            <p>{error}</p>
            <Button variant="outline" size="sm" className="mt-2" onClick={refresh} disabled={loading}>
              Try again
            </Button>
          </AlertDescription>
        </Alert>
      )}

      {stillRunning && <StillRunningNotice notice={stillRunning} onDismiss={() => setStillRunning(null)} />}

      {/* The card's answer first, when its kit has one. */}
      {parts && Top && <Top {...parts} />}

      <FindingContext.Provider value={handover}>
        {detail && parts ? (
          <DetailBody
            detail={detail}
            kit={kit}
            onApply={applyFinding}
            investigate={(f) => kit.investigate?.(f, serverId, database)}
            startedAt={ov.overview?.instance.startedAt}
            between={Middle && <Middle {...parts} />}
          />
        ) : (
          det.loading && <BodySkeleton />
        )}
      </FindingContext.Provider>

      {fixing && (
        <FixDialog
          // A next step (preview.next) opens another fix in its place: a fresh dialog, not the old one's state.
          key={fixing.fixId}
          serverId={serverId}
          database={database}
          fixId={fixing.fixId}
          title={fixing.title}
          options={fixing.options}
          onClose={(notice) => {
            setFixing(null)
            if (notice) setStillRunning(notice)
          }}
          onApplied={applied}
          onNext={(fixId, title) => setFixing({ fixId, title })}
        />
      )}
    </PageShell>
  )
}

// "Copy all for IT" and "Copy all for the vendor" (docs/phase4a-contract.md): one block per owner with
// actionable findings on the page, the panels' findings included; none when the owner has none.
interface CopyAll {
  label: string
  text: string
}

const copyAllOwners: { owner: Owner; label: string }[] = [
  { owner: "Client IT", label: "Copy all for IT" },
  { owner: "Vendor", label: "Copy all for the vendor" },
]

// Every finding the page shows: the list (without the one a panel draws) and the panels' findings.
function pageFindings(detail: CardDetail, kit: CardKit): Finding[] {
  return [...listFindings(detail, kit), ...(kit.panelFindings?.(detail) ?? [])]
}

// The findings the list draws: all of them, but for the check a panel of the card draws.
function listFindings(detail: CardDetail, kit: CardKit): Finding[] {
  return kit.panelCheck ? detail.findings.filter((f) => f.checkId !== kit.panelCheck) : detail.findings
}

function copyAllBlocks(card: CardData, detail: CardDetail, kit: CardKit): CopyAll[] {
  const findings = pageFindings(detail, kit)
  return copyAllOwners.flatMap(({ owner, label }) => {
    const mine = findingsFor(findings, owner)
    return mine.length > 0 ? [{ label, text: handoverAll(card, mine) }] : []
  })
}

function CardFrame({
  card,
  checking,
  onRefresh,
  copyAll = [],
  links = [],
}: {
  card: CardData
  checking: boolean
  onRefresh: () => void
  copyAll?: CopyAll[]
  // The card's own pages, from its kit.
  links?: CardLink[]
}) {
  const { status, fallback, copy, dismiss } = useCopy()
  const [copiedLabel, setCopiedLabel] = useState("")
  return (
    <header className="grid gap-2">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="grid gap-0.5 min-w-0">
          <h1 className="text-xl font-semibold">{card.title}</h1>
          <p className="text-muted-foreground">{card.question}</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {copyAll.map(({ label, text }) => {
            const copied = status === "copied" && copiedLabel === label
            return (
              <Button
                key={label}
                variant="outline"
                onClick={() => {
                  setCopiedLabel(label)
                  copy(text)
                }}
              >
                {copied ? <Check /> : <Copy />}
                {copied ? "Copied" : label}
              </Button>
            )
          })}
          {links.map(({ label, to, icon: Icon }) => (
            <Button key={to} variant="outline" asChild>
              <Link to={to}>
                <Icon />
                {label}
              </Link>
            </Button>
          ))}
          <Button variant="outline" onClick={onRefresh} disabled={checking}>
            {checking ? <Loader2 className="animate-spin" /> : <RotateCw />}
            Refresh
          </Button>
        </div>
      </div>
      {fallback && <CopyFallback text={fallback} onClose={dismiss} />}
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <CardStatusLine status={card.status} text={card.statusText} checking={checking} className="text-sm" />
        {card.asOf && <span className="text-xs text-muted-foreground">as of {formatWhen(card.asOf)}</span>}
      </div>
      {card.verdict && <p>{card.verdict}</p>}
      {/* A grey card's note says why it could not be read; the body says that. */}
      {card.note && card.status !== "grey" && (
        <p className="text-sm text-muted-foreground">{card.note}</p>
      )}
    </header>
  )
}

function FrameSkeleton() {
  return (
    <div className="grid gap-2" aria-busy>
      <Skeleton className="h-7 w-72 max-w-full" />
      <Skeleton className="h-5 w-56 max-w-full" />
      <Skeleton className="h-4 w-32" />
    </div>
  )
}

function BodySkeleton() {
  return (
    <div className="grid gap-3" aria-busy>
      <Skeleton className="h-5 w-24" />
      <Skeleton className="h-48 w-full rounded-xl" />
      <Skeleton className="h-32 w-full rounded-xl" />
    </div>
  )
}

// A card with findings: the findings as ranked (the actionable ones, then the Info notes, quieter),
// then what was checked. A grey card: its note, and the checks list if any were skipped with a reason.
// `between` sits between the two: the card's own rows and panels, from its kit. A finding a panel draws
// (kit.panelCheck) is left out of the list. A finding with a fixId gets Apply (onApply). A kit may draw
// the findings its own way (kit.Findings); startedAt (from the overview, when there is one) is for it.
function DetailBody({
  detail,
  kit,
  between,
  onApply,
  investigate,
  startedAt,
}: {
  detail: CardDetail
  kit: CardKit
  between?: ReactNode
  onApply?: (f: Finding, options?: Record<string, string>, fixId?: string) => void
  investigate?: (f: Finding) => Investigate | undefined
  startedAt?: string
}) {
  const { card, checks } = detail
  // A finding with two ways out has one Apply for each, named for what it does; a kit may add its own.
  const choices = (f: Finding): ApplyChoice[] | undefined => twoWaysChoices(f, detail.fixes) ?? kit.choices?.(f, detail.fixes)
  const findings = listFindings(detail, kit)
  // The checks list marks a panel's check amber only when it sees an actionable finding for it.
  const checkFindings = pageFindings(detail, kit)
  if (card.status === "grey") {
    const skipped = checks.some((c) => c.status === "skipped" && c.note)
    return (
      <>
        <NotCheckedBody card={card} />
        {between}
        {skipped && <ChecksList checks={checks} findings={checkFindings} />}
      </>
    )
  }

  const Findings = kit.Findings
  if (Findings) {
    return (
      <>
        <Findings findings={findings} startedAt={startedAt} onApply={onApply} investigate={investigate} />
        {between}
        {checks.length > 0 && <ChecksList checks={checks} findings={checkFindings} />}
      </>
    )
  }

  const toDo = findings.filter((f) => f.severity !== "Info")
  const info = findings.filter((f) => f.severity === "Info")
  return (
    <>
      <section className="grid gap-3" aria-label="Findings">
        <h2 className="font-medium">Findings</h2>
        {toDo.length === 0 && (
          <p className="rounded-xl border border-dashed p-4 text-muted-foreground">
            No findings. Nothing on this card needs doing.
          </p>
        )}
        {/* Two IDX14 findings can share a table (two foreign keys on it): the index keeps the keys apart. */}
        {toDo.map((f, i) => (
          <FindingCard
            key={`${f.checkId}/${f.object}/${i}`}
            finding={f}
            onApply={onApply}
            choices={choices(f)}
            investigate={investigate?.(f)}
          />
        ))}
        {info.length > 0 && (
          <>
            <h3 className="pt-1 text-sm text-muted-foreground">For information</h3>
            {info.map((f, i) => (
              <FindingCard
                key={`${f.checkId}/${f.object}/${i}`}
                finding={f}
                onApply={onApply}
                choices={choices(f)}
                investigate={investigate?.(f)}
              />
            ))}
          </>
        )}
      </section>
      {between}
      {checks.length > 0 && <ChecksList checks={checks} findings={checkFindings} />}
    </>
  )
}

// A grey card: why it could not be read.
function NotCheckedBody({ card }: { card: CardData }) {
  if (!card.note) return null
  return (
    <Card>
      <CardContent className="grid gap-1">
        <p className="font-medium">Why it could not be read</p>
        <p className="text-muted-foreground break-words">{card.note}</p>
      </CardContent>
    </Card>
  )
}

// The options a finding's fix needs (docs/phase4c-contract.md): the detail's fixes entry with this id whose
// options name the finding's object (a table, an index suggestion, a flag), else the first with this id.
// A costly query's archive fix also names its query hash, which the finding's evidence holds.
function fixOptionsFor(f: Finding, fixes?: Fix[], fixId = f.fixId): Record<string, string> | undefined {
  const mine = fixes?.filter((x) => x.id === fixId) ?? []
  const onObject = mine.filter((x) => Object.values(x.options ?? {}).includes(f.object))
  // Two suggestions on one table (WRK03): the evidence names the columns, so the entry whose column
  // options all appear in it is the finding's own. Two costly queries on one object (QRY01): the hash. Two
  // foreign keys on one table (IDX14): the key's name.
  const text = `${f.finding} ${f.evidence ?? ""}`
  const byColumns = onObject.find((x) =>
    ["equality", "inequality", "included", "queryHash", "foreignKey"].every((k) => !x.options?.[k] || text.includes(x.options[k])),
  )
  const match = byColumns ?? onObject[0] ?? mine[0]
  return match?.options
}
