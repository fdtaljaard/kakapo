import { Loader2 } from "lucide-react"

import type { Overview } from "@/api"
import { DatabaseLine } from "@/components/database-list"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { memoryPath } from "@/lib/paths"

import { Part, type CardKit, type CardPartProps } from "./kit"

// The Setup card's own parts: the Query Store row, which is the overview's line for this database.
export const setupKit: CardKit = {
  followsOverview: true,
  Middle: SetupMiddle,
  // Phase 5v: the memory findings open the Memory screen (docs/phase5v-contract.md, decision 1).
  investigate: (f, serverId) =>
    f.checkId === "INS02" || f.checkId === "INS03" || f.checkId === "INS12"
      ? { label: "Memory", to: memoryPath(serverId) }
      : undefined,
}

function SetupMiddle({ detail, overview, fix }: CardPartProps) {
  // The Query Store row only when DBC10 did not fire: otherwise its finding and Apply cover it.
  if (detail.findings.some((f) => f.checkId === "DBC10")) return null
  return (
    <Part id="query-store">
      <QueryStoreRow
        overview={overview}
        onFix={() => fix({ fixId: "query-store", title: "Apply recommended Query Store settings" })}
      />
    </Part>
  )
}

// This database's Query Store line from the overview, with Apply (the generic fix dialog, "query-store").
// Without an overview (the first read, or the read after an apply) it says it is reading.
function QueryStoreRow({ overview, onFix }: { overview: Overview | null; onFix: () => void }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>Query Store</CardTitle>
        <CardDescription>
          Query Store keeps the query history that tuning needs. Apply previews the exact statement first.
        </CardDescription>
      </CardHeader>
      <CardContent>
        {overview ? (
          <ul>
            <DatabaseLine db={overview.database} onFix={onFix} />
          </ul>
        ) : (
          <div className="flex items-center gap-2 text-sm text-muted-foreground py-2">
            <Loader2 className="size-4 animate-spin" />
            Reading the database…
          </div>
        )}
      </CardContent>
    </Card>
  )
}
