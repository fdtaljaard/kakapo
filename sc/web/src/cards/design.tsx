import { ForeignKeysFold } from "@/components/foreign-keys-fold"
import { NoKeyTablesFold } from "@/components/no-key-tables-fold"

import { Part, type CardKit, type CardPartProps } from "./kit"

// The Design card's own parts: the keys that would cost work if rows were deleted
// (docs/phase5n-contract.md) and the smaller tables without a primary key (phase 5s).
export const designKit: CardKit = {
  Middle: DesignMiddle,
  // Phase 5o: an IDX04 finding with two or more safe copies on one table has one disable-index entry per
  // copy (docs/phase5o-contract.md, section 2): one button each, "Disable IX_B".
  choices: (f, fixes) => {
    if (f.fixId !== "disable-index") return undefined
    const mine = (fixes ?? []).filter((x) => x.id === f.fixId && x.options?.object === f.object)
    if (mine.length < 2) return undefined
    return mine.map((x) => ({ label: `Disable ${x.options?.index ?? ""}`, options: x.options ?? {} }))
  },
}

function DesignMiddle({ detail }: CardPartProps) {
  return (
    <>
      {detail.foreignKeys && (
        <Part id="foreign-keys">
          <ForeignKeysFold fold={detail.foreignKeys} />
        </Part>
      )}
      {detail.noKeyTables && (
        <Part id="no-key-tables">
          <NoKeyTablesFold fold={detail.noKeyTables} />
        </Part>
      )}
    </>
  )
}
