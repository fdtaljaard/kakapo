import { useEffect, useState } from "react"
import { Link } from "react-router-dom"
import { KeyRound, Loader2, ShieldCheck, Sparkles, XCircle } from "lucide-react"

import { aiApi, type AIAccess, type AIReply, type AISettings } from "@/api-ai"
import { PageShell } from "@/components/page-shell"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { skillsPath } from "@/lib/paths"

// "/ai" (docs/phase5y-contract.md): the Anthropic key, the model and a test message. The key is typed
// here once and never shown again: the backend keeps it in Windows Credential Manager and answers with its
// hint only.
export function AIScreen() {
  const [settings, setSettings] = useState<AISettings | null>(null)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [key, setKey] = useState("")
  const [busy, setBusy] = useState<"key" | "remove" | "model" | "access" | "test" | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [reply, setReply] = useState<AIReply | null>(null)
  const [confirmRemove, setConfirmRemove] = useState(false)

  useEffect(() => {
    aiApi.settings().then(setSettings, (e: Error) => setLoadError(e.message))
  }, [])

  async function run<T>(what: typeof busy, f: () => Promise<T>): Promise<T | undefined> {
    setBusy(what)
    setError(null)
    try {
      return await f()
    } catch (e) {
      setError((e as Error).message)
      return undefined
    } finally {
      setBusy(null)
    }
  }

  async function saveKey(e: React.FormEvent) {
    e.preventDefault()
    const s = await run("key", () => aiApi.saveKey(key))
    if (s) {
      setSettings(s)
      setKey("")
      setReply(null)
    }
  }

  async function removeKey() {
    const s = await run("remove", () => aiApi.removeKey())
    if (s) {
      setSettings(s)
      setReply(null)
    }
    setConfirmRemove(false)
  }

  async function setModel(model: string) {
    const s = await run("model", () => aiApi.setModel(model))
    if (s) setSettings(s)
  }

  async function setAccess(server: number, access: AIAccess) {
    const s = await run("access", () => aiApi.setAccess(server, access))
    if (s) setSettings(s)
  }

  async function test() {
    setReply(null)
    const r = await run("test", () => aiApi.testMessage())
    if (r) setReply(r)
  }

  if (loadError) {
    return (
      <PageShell>
        <Alert variant="destructive">
          <XCircle />
          <AlertDescription>{loadError}</AlertDescription>
        </Alert>
      </PageShell>
    )
  }
  if (!settings) {
    return (
      <PageShell>
        <Loader2 className="size-5 animate-spin text-muted-foreground" />
      </PageShell>
    )
  }

  return (
    <PageShell>
      <header className="grid gap-1">
        <div className="flex items-center gap-2">
          <Sparkles className="size-5" />
          <h1 className="text-lg font-semibold">AI</h1>
        </div>
        <p className="text-base">
          {settings.hasKey ? (
            <>
              AI is on: {settings.modelName}, key <span className="font-mono">{settings.keyHint}</span>.
            </>
          ) : (
            "AI is off: no Anthropic API key is saved."
          )}
        </p>
        <p className="text-sm text-muted-foreground">
          kakapo calls Anthropic with your own key. The key is kept in Windows Credential Manager for your user, never in
          kakapo's data file, and is never shown again once saved. The SQL agent and its skills are on the{" "}
          <Link to={skillsPath} className="underline">
            Skills
          </Link>{" "}
          screen.
        </p>
      </header>

      {error && (
        <Alert variant="destructive">
          <XCircle />
          <AlertDescription className="break-words">{error}</AlertDescription>
        </Alert>
      )}

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2">
            <KeyRound className="size-4" />
            Anthropic API key
          </CardTitle>
          <CardDescription>
            {settings.hasKey
              ? "A key is saved. Paste another to replace it."
              : "Paste a key from the Claude Console (console.anthropic.com, API keys)."}
          </CardDescription>
        </CardHeader>
        <CardContent className="grid gap-3">
          <form onSubmit={saveKey} className="flex flex-wrap items-end gap-2">
            <div className="grid flex-1 gap-1.5 min-w-64">
              <Label htmlFor="ai-key">API key</Label>
              <Input
                id="ai-key"
                type="password"
                autoComplete="new-password"
                spellCheck={false}
                placeholder="sk-ant-…"
                value={key}
                onChange={(e) => setKey(e.target.value)}
              />
            </div>
            <Button type="submit" disabled={!key.trim() || busy !== null}>
              {busy === "key" && <Loader2 className="animate-spin" />}
              Check and save
            </Button>
          </form>
          <p className="text-xs text-muted-foreground">
            Check and save asks Anthropic whether the key is accepted for the chosen model. It sends no message and costs
            nothing. A key that is not accepted is not saved.
          </p>
          {settings.hasKey &&
            (confirmRemove ? (
              <div className="flex flex-wrap items-center gap-2 text-sm">
                <span>Remove the saved key? AI turns off until a key is saved again.</span>
                <Button variant="destructive" size="sm" onClick={removeKey} disabled={busy !== null}>
                  {busy === "remove" && <Loader2 className="animate-spin" />}
                  Remove key
                </Button>
                <Button variant="ghost" size="sm" onClick={() => setConfirmRemove(false)}>
                  Keep it
                </Button>
              </div>
            ) : (
              <div>
                <Button variant="outline" size="sm" onClick={() => setConfirmRemove(true)} disabled={busy !== null}>
                  Remove key
                </Button>
              </div>
            ))}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Model</CardTitle>
          <CardDescription>The model the SQL agent and the test message use.</CardDescription>
        </CardHeader>
        <CardContent className="grid gap-2">
          <div className="flex items-center gap-2">
            <Select value={settings.model} onValueChange={setModel} disabled={busy !== null}>
              <SelectTrigger className="w-72">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {settings.models.map((m) => (
                  <SelectItem key={m.id} value={m.id}>
                    {m.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            {busy === "model" && <Loader2 className="size-4 animate-spin text-muted-foreground" />}
          </div>
          <p className="text-xs text-muted-foreground">
            {settings.models.find((m) => m.id === settings.model)?.when}{" "}
            {settings.hasKey && "A new choice is checked with your key first (free)."}
          </p>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2">
            <ShieldCheck className="size-4" />
            Access
          </CardTitle>
          <CardDescription>
            How far the AI may reach, set for each server on its own: every server starts at the first level,
            and raising one raises no other. At every level it works through kakapo: it never connects to SQL
            Server itself, and it never changes a server.
          </CardDescription>
        </CardHeader>
        <CardContent className="grid gap-3">
          {settings.accessLevels.map((level) => (
            <div key={level.id} className="grid gap-1 rounded-md border p-3">
              <div className="flex flex-wrap items-center gap-2">
                <span className={`text-sm font-medium ${level.built ? "" : "text-muted-foreground"}`}>{level.name}</span>
                {!level.built && <Badge variant="outline">Not built yet</Badge>}
              </div>
              <p className="text-sm text-muted-foreground">{level.sees}</p>
              <p className="text-xs text-muted-foreground">
                <span className="font-medium">Leaves this machine:</span> {level.leaves}
              </p>
            </div>
          ))}
          <div className="grid gap-2">
            <p className="text-sm font-medium">Each server's level</p>
            {settings.serverAccess.length === 0 && (
              <p className="text-sm text-muted-foreground">No server is registered yet.</p>
            )}
            {settings.serverAccess.map((server) => (
              <div key={server.id} className="flex flex-wrap items-center gap-3">
                <span className="min-w-40 text-sm">{server.name}</span>
                <Select
                  value={server.access}
                  disabled={busy !== null}
                  onValueChange={(v) => setAccess(server.id, v as AIAccess)}
                >
                  <SelectTrigger className="w-72" aria-label={`The AI's access level on ${server.name}`}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {settings.accessLevels
                      .filter((level) => level.built)
                      .map((level) => (
                        <SelectItem key={level.id} value={level.id}>
                          {level.name}
                        </SelectItem>
                      ))}
                  </SelectContent>
                </Select>
                {busy === "access" && <Loader2 className="size-4 animate-spin" />}
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Test message</CardTitle>
          <CardDescription>
            Sends one short message with the saved key, to prove a real request works. It costs a little on your key.
          </CardDescription>
        </CardHeader>
        <CardContent className="grid gap-3">
          <div>
            <Button variant="outline" onClick={test} disabled={!settings.hasKey || busy !== null}>
              {busy === "test" && <Loader2 className="animate-spin" />}
              Send a test message
            </Button>
          </div>
          {reply && (
            <div className="grid gap-1">
              <p>{reply.text}</p>
              <p className="text-xs text-muted-foreground">
                {reply.model} · {reply.inputTokens} tokens in, {reply.outputTokens} out
              </p>
            </div>
          )}
        </CardContent>
      </Card>
    </PageShell>
  )
}
