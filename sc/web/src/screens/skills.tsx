import { useCallback, useEffect, useState } from "react"
import { Link } from "react-router-dom"
import { BookOpen, Copy, Loader2, Upload, XCircle } from "lucide-react"

import {
  aiApi,
  placeScope,
  type AISettings,
  type AskResult,
  type Skill,
  type SkillDetail,
  type SkillPlace,
  type SkillScope,
} from "@/api-ai"
import { type Server } from "@/api"
import { AnswerText } from "@/components/answer-text"
import { PageShell } from "@/components/page-shell"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { useServers } from "@/hooks/use-servers"
import { formatWhen } from "@/lib/format"
import { aiPath } from "@/lib/paths"
import { useCopy } from "@/lib/use-copy"

// "/skills" (docs/phase5y-contract.md): what the SQL agent knows, in one scope at a time: global, one
// instance, or one database on it. Upload a SKILL.md, view, delete, and ask the agent a question with the
// skills of that scope. The agent saves what it learns as skills of its own, which then appear here.

const textareaClass =
  "w-full rounded-md border bg-transparent px-3 py-2 text-sm outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50"

const global = "global"

function scopeLabel(k: Skill, servers: Server[]): string {
  if (k.scope === "global") return "Global"
  const name = servers.find((s) => s.id === k.serverId)?.name ?? `Instance ${k.serverId}`
  return k.scope === "server" ? name : `${name} › ${k.database}`
}

function placeWords(scope: SkillScope, server?: Server, database?: string): string {
  if (scope === "database") return `the database ${database} on ${server?.name}`
  if (scope === "server") return `the instance ${server?.name}`
  return "every server (global)"
}

const madeByWords = (k: { madeBy: string }) => (k.madeBy === "agent" ? "learned by the agent" : "yours")

// What the agent read for an answer: the page it was sent, its skills by name, kakapo's checks by title and
// card.
function readLine(r: AskResult): string {
  const page = r.page ? [`the page ${r.page}`] : []
  const read = [...page, ...r.skillsRead, ...r.checksRead.map((c) => `the check ${c}`)]
  return read.length > 0 ? `Read ${read.join(", ")}` : "Read no skill and no check"
}

export function SkillsScreen() {
  const { load } = useServers()
  const servers = load.kind === "ready" ? load.value : []

  const [serverChoice, setServerChoice] = useState<string>(global)
  const [database, setDatabase] = useState("")
  const server = servers.find((s) => String(s.id) === serverChoice)
  const place: SkillPlace = server ? { server: server.id, database: database.trim() || undefined } : {}
  const scope = placeScope(place)

  const [skills, setSkills] = useState<Skill[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [ai, setAI] = useState<AISettings | null>(null)
  const [viewing, setViewing] = useState<SkillDetail | null>(null)
  const [confirmDelete, setConfirmDelete] = useState<number | null>(null)

  const placeKey = `${place.server ?? 0}/${place.database ?? ""}`
  const refresh = useCallback(() => {
    const [id, db] = placeKey.split("/")
    aiApi
      .skills({ server: Number(id) || undefined, database: db || undefined })
      .then((list) => {
        setSkills(list)
        setError(null)
      })
      .catch((e: Error) => setError(e.message))
  }, [placeKey])

  useEffect(() => {
    const t = setTimeout(refresh, 250) // the database box is typed into: wait for a pause
    return () => clearTimeout(t)
  }, [refresh])

  useEffect(() => {
    aiApi.settings().then(setAI, () => setAI(null))
  }, [])

  function pickServer(v: string) {
    setServerChoice(v)
    setDatabase(servers.find((s) => String(s.id) === v)?.database ?? "")
  }

  async function view(id: number) {
    try {
      setViewing(await aiApi.skill(id))
    } catch (e) {
      setError((e as Error).message)
    }
  }

  async function remove(id: number) {
    try {
      await aiApi.removeSkill(id)
      setConfirmDelete(null)
      refresh()
    } catch (e) {
      setError((e as Error).message)
    }
  }

  return (
    <PageShell>
      <header className="grid gap-1">
        <div className="flex items-center gap-2">
          <BookOpen className="size-5" />
          <h1 className="text-lg font-semibold">Skills</h1>
        </div>
        <p className="text-base">
          {skills === null
            ? "Reading the skills…"
            : skills.length === 0
              ? `The SQL agent has no skills for ${placeWords(scope, server, place.database)} yet.`
              : `The SQL agent sees ${skills.length} ${skills.length === 1 ? "skill" : "skills"} for ${placeWords(scope, server, place.database)}.`}
        </p>
        <p className="text-sm text-muted-foreground">
          A skill is a short document of what the agent should know: how a site works, what a database is for, how you
          like things done. Upload your own, or let the agent write them as it learns. They are kept in kakapo's data
          file.
        </p>
      </header>

      <div className="flex flex-wrap items-end gap-3">
        <div className="grid gap-1.5">
          <Label>Where</Label>
          <Select value={serverChoice} onValueChange={pickServer}>
            <SelectTrigger className="w-64">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={global}>Global (every server)</SelectItem>
              {servers.map((s) => (
                <SelectItem key={s.id} value={String(s.id)}>
                  {s.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        {server && (
          <div className="grid gap-1.5">
            <Label htmlFor="skill-db">Database (empty for the instance itself)</Label>
            <Input id="skill-db" className="w-64" value={database} onChange={(e) => setDatabase(e.target.value)} />
          </div>
        )}
      </div>

      {error && (
        <Alert variant="destructive">
          <XCircle />
          <AlertDescription className="break-words">{error}</AlertDescription>
        </Alert>
      )}

      <section className="grid gap-2">
        {skills?.map((k) => (
          <Card key={k.id} className="py-3">
            <CardContent className="flex flex-wrap items-start justify-between gap-3">
              <div className="grid gap-0.5 min-w-0 flex-1">
                <span className="font-mono text-sm font-medium">{k.name}</span>
                <span className="text-sm">{k.description}</span>
                <span className="text-xs text-muted-foreground">
                  {scopeLabel(k, servers)} · {madeByWords(k)} · version {k.version} · {formatWhen(k.updatedAt)}
                </span>
              </div>
              <div className="flex items-center gap-2">
                {confirmDelete === k.id ? (
                  <>
                    <span className="text-sm">Delete {k.name}? Its history is kept.</span>
                    <Button variant="destructive" size="sm" onClick={() => remove(k.id)}>
                      Delete
                    </Button>
                    <Button variant="ghost" size="sm" onClick={() => setConfirmDelete(null)}>
                      Keep it
                    </Button>
                  </>
                ) : (
                  <>
                    <Button variant="outline" size="sm" onClick={() => view(k.id)}>
                      View
                    </Button>
                    <Button variant="ghost" size="sm" onClick={() => setConfirmDelete(k.id)}>
                      Delete
                    </Button>
                  </>
                )}
              </div>
            </CardContent>
          </Card>
        ))}
      </section>

      <UploadCard place={place} where={placeWords(scope, server, place.database)} onSaved={refresh} />
      <AskCard place={place} ai={ai} servers={servers} onLearned={refresh} />

      <SkillDialog skill={viewing} onClose={() => setViewing(null)} />
    </PageShell>
  )
}

function UploadCard({ place, where, onSaved }: { place: SkillPlace; where: string; onSaved: () => void }) {
  const [text, setText] = useState("")
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState<{ ok: boolean; text: string } | null>(null)

  async function readFile(e: React.ChangeEvent<HTMLInputElement>) {
    const f = e.target.files?.[0]
    if (!f) return
    setText(await f.text())
    setMessage(null)
    e.target.value = ""
  }

  async function save() {
    setBusy(true)
    setMessage(null)
    try {
      const k = await aiApi.uploadSkill(text, place)
      setMessage({ ok: true, text: `Saved ${k.name}${k.version > 1 ? `, version ${k.version}` : ""}.` })
      setText("")
      onSaved()
    } catch (e) {
      setMessage({ ok: false, text: (e as Error).message })
    } finally {
      setBusy(false)
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <Upload className="size-4" />
          Upload a skill
        </CardTitle>
        <CardDescription>
          A SKILL.md file: a header between two "---" lines with a name (lowercase words joined by hyphens) and a
          description of when it applies, then the text. It is saved for {where}. A skill with the same name there gets
          a new version.
        </CardDescription>
      </CardHeader>
      <CardContent className="grid gap-3">
        <Input type="file" accept=".md,.markdown,.txt,text/markdown,text/plain" onChange={readFile} className="max-w-sm" />
        <textarea
          aria-label="Skill text"
          className={`${textareaClass} min-h-40 font-mono`}
          placeholder={"---\nname: month-end-load\ndescription: When the sales database is slow at month end.\n---\nThe invoicing batch runs…"}
          value={text}
          onChange={(e) => setText(e.target.value)}
        />
        <div className="flex flex-wrap items-center gap-3">
          <Button onClick={save} disabled={!text.trim() || busy}>
            {busy && <Loader2 className="animate-spin" />}
            Save skill
          </Button>
          {message && (
            <span className={message.ok ? "text-sm" : "text-sm text-destructive"}>{message.text}</span>
          )}
        </div>
      </CardContent>
    </Card>
  )
}

function AskCard({
  place,
  ai,
  servers,
  onLearned,
}: {
  place: SkillPlace
  ai: AISettings | null
  servers: Server[]
  onLearned: () => void
}) {
  const [question, setQuestion] = useState("")
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<AskResult | null>(null)
  const [error, setError] = useState<string | null>(null)

  async function ask() {
    setBusy(true)
    setError(null)
    setResult(null)
    try {
      const r = await aiApi.ask(question, place)
      setResult(r)
      if (r.skillsSaved.length > 0) onLearned()
    } catch (e) {
      setError((e as Error).message)
      onLearned() // a skill saved before the failure still shows
    } finally {
      setBusy(false)
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>Ask the agent</CardTitle>
        <CardDescription>
          The SQL agent answers with the skills above and with kakapo's own record of its checks, and saves what it
          learns as a skill of its own. It cannot see the server from here: tell it what you know. Your question, the
          name and description of every skill listed above, and the full text of each skill it reads are sent to
          Anthropic, with kakapo's own text about its checks. A question asked here carries no page of kakapo, so
          the server's name is not sent unless you or a skill names it.
        </CardDescription>
      </CardHeader>
      <CardContent className="grid gap-3">
        {ai && !ai.hasKey ? (
          <p className="text-sm">
            AI is off.{" "}
            <Link to={aiPath} className="underline">
              Add an Anthropic API key
            </Link>{" "}
            to ask the agent.
          </p>
        ) : (
          <>
            <textarea
              aria-label="Question for the agent"
              className={`${textareaClass} min-h-24`}
              placeholder="Blocking every evening at six on this database: is that normal here?"
              value={question}
              onChange={(e) => setQuestion(e.target.value)}
            />
            <div>
              <Button onClick={ask} disabled={!question.trim() || busy}>
                {busy && <Loader2 className="animate-spin" />}
                {busy ? "The agent is thinking…" : "Ask"}
              </Button>
            </div>
          </>
        )}
        {error && (
          <Alert variant="destructive">
            <XCircle />
            <AlertDescription className="break-words">{error}</AlertDescription>
          </Alert>
        )}
        {result && (
          <div className="grid gap-2">
            <AnswerText text={result.answer} />
            {result.skillsSaved.length > 0 && (
              <p className="text-sm">
                Learned:{" "}
                {result.skillsSaved.map((k, i) => (
                  <span key={k.id}>
                    {i > 0 && ", "}
                    <span className="font-mono">{k.name}</span> ({scopeLabel(k, servers)})
                  </span>
                ))}
              </p>
            )}
            <p className="text-xs text-muted-foreground">
              {readLine(result)} ·{" "}
              {result.model} · {result.inputTokens} tokens in, {result.outputTokens} out
            </p>
          </div>
        )}
      </CardContent>
    </Card>
  )
}

function SkillDialog({ skill, onClose }: { skill: SkillDetail | null; onClose: () => void }) {
  const { status, copy } = useCopy()
  return (
    <Dialog open={skill !== null} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-2xl max-h-[90svh] overflow-y-auto">
        {skill && (
          <>
            <DialogHeader>
              <DialogTitle className="font-mono">{skill.name}</DialogTitle>
              <DialogDescription>{skill.description}</DialogDescription>
            </DialogHeader>
            <div className="grid gap-1">
              <div className="flex justify-end">
                <Button variant="ghost" size="sm" onClick={() => copy(skill.text)}>
                  <Copy />
                  {status === "copied" ? "Copied" : "Copy"}
                </Button>
              </div>
              <pre className="whitespace-pre-wrap break-words rounded-md border bg-muted/40 p-3 font-mono text-xs">
                {skill.text}
              </pre>
            </div>
            <div className="grid gap-1">
              <h3 className="text-sm font-medium">History</h3>
              <ul className="grid gap-0.5 text-xs text-muted-foreground">
                {skill.versions.map((v) => (
                  <li key={v.version}>
                    Version {v.version} · {madeByWords(v)} · {formatWhen(v.createdAt)}
                    {v.note && ` · ${v.note}`}
                  </li>
                ))}
              </ul>
            </div>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}
