import { ListTree } from "lucide-react"

import { installOlaFixId, MaintenancePlanRow } from "@/components/maintenance-plan-row"
import { indexesPath } from "@/lib/paths"

import { expressFixTitle } from "./express"
import { Part, type CardKit, type CardPartProps } from "./kit"

// The Upkeep card's own parts: the maintenance plan row (docs/phase5b-contract.md), and the way to the
// Indexes page (docs/phase5t-contract.md).
export const upkeepKit: CardKit = {
  links: (serverId, database) => [
    { label: "Indexes worth reorganising", to: indexesPath(serverId, database), icon: ListTree },
  ],
  Middle: UpkeepMiddle,
  fixTitle: (_f, fixId) => expressFixTitle(fixId),
}

function UpkeepMiddle({ detail, handover, fix }: CardPartProps) {
  return (
    <Part id="maintenance-plan">
      <MaintenancePlanRow
        plan={detail.maintenancePlan}
        fixes={detail.fixes}
        context={handover}
        onCreate={(piece) =>
          fix({
            fixId: piece.fixId ?? "",
            title: piece.fixId === installOlaFixId ? "Install Ola Hallengren's IndexOptimize" : `Create: ${piece.title}`,
            options: piece.options,
          })
        }
        onSetUp={(x) => fix({ fixId: x.id, title: x.title })}
      />
    </Part>
  )
}
