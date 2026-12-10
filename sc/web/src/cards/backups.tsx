import type { Fix } from "@/api"
import { CheckdbRunPanel } from "@/components/checkdb-run-panel"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"

import { expressFixTitle } from "./express"
import { Part, type CardKit, type CardPartProps } from "./kit"

// The Backups card's own parts: the backup schedule row and the last CHECKDB run from kakapo.
export const backupsKit: CardKit = {
  Middle: BackupsMiddle,
  // The Backups card's fix is titled by itself ("Create a backup schedule"), not by the finding.
  fixTitle: (_f, fixId, fixes) => expressFixTitle(fixId) ?? fixes?.find((x) => x.id === fixId)?.title,
}

function BackupsMiddle({ database, detail, fix }: CardPartProps) {
  return (
    <>
      <Part id="backup-schedule">
        <BackupScheduleRow
          database={database}
          create={detail.fixes?.find((f) => f.id === "backup-schedule")}
          remove={detail.fixes?.find((f) => f.id === "remove-backup-schedule")}
          onFix={(x) => fix({ fixId: x.id, title: x.title })}
        />
      </Part>
      {/* The last CHECKDB run from kakapo, and Run CHECKDB now (docs/phase4d-contract.md). */}
      <Part id="checkdb-run">
        <CheckdbRunPanel
          run={detail.checkdbRun}
          onRun={() => fix({ fixId: "checkdb-now", title: "Run DBCC CHECKDB now" })}
        />
      </Part>
    </>
  )
}

// The Backups card's standing row (docs/phase3g-contract.md): Create a backup schedule whenever the fix
// can be created on this server, whatever the findings say; while kakapo's jobs exist, their names with
// Remove, which previews deleting them. Nothing when neither applies (a job already covers the database,
// or the jobs could not be read).
function BackupScheduleRow({
  database,
  create,
  remove,
  onFix,
}: {
  database: string
  create?: Fix
  remove?: Fix
  onFix: (fix: Fix) => void
}) {
  if (!create && !remove) return null
  if (remove) {
    const names = remove.current.split(", ")
    return (
      <Card>
        <CardHeader>
          <CardTitle>Backup schedule</CardTitle>
          <CardDescription>
            kakapo created the backup {names.length === 1 ? "job" : "jobs"} {names.join(" and ")} on this server.
            Remove previews deleting them; the backup files stay.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <Button variant="outline" size="sm" onClick={() => onFix(remove)}>
            Remove
          </Button>
        </CardContent>
      </Card>
    )
  }
  const what = create!.current === "no log backup job" ? "No job takes log backups of" : "No SQL Server Agent job backs up"
  return (
    <Card>
      <CardHeader>
        <CardTitle>Backup schedule</CardTitle>
        <CardDescription>
          {what} {database} from this server. Create previews the jobs, the folder and the exact statements before
          anything runs.
        </CardDescription>
      </CardHeader>
      <CardContent>
        <Button size="sm" onClick={() => onFix(create!)}>
          Create a backup schedule
        </Button>
      </CardContent>
    </Card>
  )
}
