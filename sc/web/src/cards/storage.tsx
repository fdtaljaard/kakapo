import type { CardDetail, CheckdbRoom, Fix } from "@/api"
import { archiveTableFixId } from "@/api-tables"
import { CheckdbRoomPanel } from "@/components/checkdb-room-panel"
import { StorageDrivesBlock } from "@/components/room-line"
import { TablesRow } from "@/components/tables-row"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { FindingContext } from "@/lib/finding-context"
import { formatWhen } from "@/lib/format"
import type { HandoverContext } from "@/lib/handover"

import { Part, type CardKit, type CardPartProps } from "./kit"

// The Storage card's own parts: the drives first, then TempDB, the tables kakapo archives and Room for
// CHECKDB, whose finding (STO10) shows in its panel only.
export const storageKit: CardKit = {
  Top: StorageTop,
  Middle: StorageMiddle,
  panelCheck: "STO10",
  panelFindings: (detail) => (detail.checkdbRoom ? [detail.checkdbRoom.finding] : []),
  // The room result has its own as-of: when the estimate was read.
  contextFor: (f, detail, card) =>
    detail.checkdbRoom && f === detail.checkdbRoom.finding ? roomContext(detail, card) : undefined,
}

function roomContext(detail: CardDetail, card: HandoverContext): HandoverContext {
  return detail.checkdbRoom ? { ...card, asOf: formatWhen(detail.checkdbRoom.capturedAt) } : card
}

// Phase 5l: the Storage card answers its question first, one bar per drive (docs/phase5l-contract.md).
function StorageTop({ database, detail }: CardPartProps) {
  if (!detail.drives) return null
  return (
    <Part id="drives">
      <StorageDrivesBlock drives={detail.drives} database={database} />
    </Part>
  )
}

function StorageMiddle({ serverId, database, detail, handover, fix, patch }: CardPartProps) {
  return (
    <>
      <Part id="tempdb">
        <TempdbRow fix={detail.fixes?.find((f) => f.id === "tempdb-files")} onFix={(x) => fix({ fixId: x.id, title: x.title })} />
      </Part>
      {/* Phase 5a: the tables kakapo archives, and "Archive a table…" (docs/phase5a-contract.md). */}
      <Part id="tables">
        <TablesRow
          serverId={serverId}
          database={database}
          fixes={detail.fixes}
          findings={detail.findings}
          onArchive={(table) => fix({ fixId: archiveTableFixId, title: "Archive or delete old rows", options: { table } })}
          onRemove={(x) => fix({ fixId: x.id, title: x.title, options: { table: x.options?.table ?? "" } })}
        />
      </Part>
      <FindingContext.Provider value={roomContext(detail, handover)}>
        <Part id="checkdb-room">
          {/* A Room for CHECKDB run shows at once, until a detail read carries that result (or a newer one) itself. */}
          <CheckdbRoomPanel
            serverId={serverId}
            database={database}
            room={detail.checkdbRoom}
            onResult={(room) => patch((d) => (hasRoomSince(d, room) ? d : withCheckdbRoom(d, room)))}
          />
        </Part>
      </FindingContext.Provider>
    </>
  )
}

// The Storage card after a Room for CHECKDB run: the result, and STO10 in the checks list following
// its verdict (Info passed, anything else a finding).
function withCheckdbRoom(detail: CardDetail, room: CheckdbRoom): CardDetail {
  const status = room.finding.severity === "Info" ? "passed" : "finding"
  return {
    ...detail,
    checkdbRoom: room,
    checks: detail.checks.map((c) => (c.checkId === "STO10" ? { ...c, status, note: "" } : c)),
  }
}

function hasRoomSince(detail: CardDetail, room: CheckdbRoom): boolean {
  const stored = detail.checkdbRoom?.capturedAt
  return !!stored && new Date(stored).getTime() >= new Date(room.capturedAt).getTime()
}

// The Storage card's standing row (docs/phase4e-contract.md): TempDB's files as they are and the week's
// growth history, whatever TMP02 says, with Set up the TempDB files, which previews equalising and
// pre-sizing the set. Nothing when the files could not be read.
function TempdbRow({ fix, onFix }: { fix?: Fix; onFix: (fix: Fix) => void }) {
  if (!fix) return null
  const summary = fix.options?.summary ?? fix.current
  return (
    <Card>
      <CardHeader>
        <CardTitle>TempDB</CardTitle>
        <CardDescription className="break-words">
          {summary} Set up previews making every file the same size and growth, pre-sized to what the
          workload has reached, before anything runs.
        </CardDescription>
      </CardHeader>
      <CardContent>
        <Button variant="outline" size="sm" onClick={() => onFix(fix)}>
          Set up the TempDB files
        </Button>
      </CardContent>
    </Card>
  )
}
