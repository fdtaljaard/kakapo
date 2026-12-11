import { useEffect, useRef, useState } from "react"
import { Link, useLocation } from "react-router-dom"
import { CircleQuestionMark, FileText, Loader2, RotateCcw, Square, X, XCircle } from "lucide-react"

import { aiApi, type AISettings } from "@/api-ai"
import { AnswerText } from "@/components/answer-text"
import { Button } from "@/components/ui/button"
import { placeOf, useAssistant, type Turn } from "@/lib/assistant"
import { aiPath, skillsPath } from "@/lib/paths"

// The assistant's panel (lib/assistant.ts): beside the page from the large breakpoint up, so the page
// being asked about stays in view, and over it on a narrower window. Opening it sends nothing. A question
// goes to Anthropic with the page's text only when the line above the box says so.
export function AssistantPanel() {
  const a = useAssistant()
  if (!a.open) return null
  return (
    <aside
      aria-label="Assistant"
      className="fixed inset-0 z-40 flex flex-col bg-background lg:sticky lg:inset-auto lg:top-0 lg:z-auto lg:h-svh lg:w-[26rem] lg:shrink-0 lg:self-start lg:border-l"
    >
      <div className="flex items-center justify-between gap-2 border-b bg-muted/40 px-3 py-2 text-sm">
        <span className="flex items-center gap-1.5 font-semibold">
          <CircleQuestionMark className="size-4" />
          Assistant
        </span>
        <span className="flex items-center gap-1">
          {a.turns.length > 0 && (
            <Button variant="ghost" size="sm" onClick={a.startOver}>
              <RotateCcw />
              New conversation
            </Button>
          )}
          <Button variant="ghost" size="icon-sm" aria-label="Close the assistant" onClick={() => a.setOpen(false)}>
            <X />
          </Button>
        </span>
      </div>
      <Body />
    </aside>
  )
}

function Body() {
  const a = useAssistant()
  // Whether a key is saved: read each time the panel opens, since the AI screen can change it.
  const [ai, setAI] = useState<AISettings | null>(null)
  const [aiError, setAIError] = useState<string | null>(null)
  useEffect(() => {
    let live = true
    aiApi.settings().then(
      (s) => live && setAI(s),
      (e: Error) => live && setAIError(e.message),
    )
    return () => {
      live = false
    }
  }, [])

  const end = useRef<HTMLDivElement>(null)
  const last = a.turns[a.turns.length - 1]
  useEffect(() => {
    end.current?.scrollIntoView({ block: "end" })
  }, [a.turns.length, last?.text, last?.doing, last?.state])

  if (aiError) return <p className="p-4 text-sm text-destructive">{aiError}</p>
  if (!ai) return <p className="p-4 text-sm text-muted-foreground">Loading…</p>
  if (!ai.hasKey) {
    return (
      <p className="p-4 text-sm">
        AI is off.{" "}
        <Link to={aiPath} className="underline">
          Add an Anthropic API key
        </Link>{" "}
        to ask about what is on screen.
      </p>
    )
  }

  return (
    <>
      <div className="min-h-0 flex-1 overflow-y-auto px-3 py-3 [scrollbar-width:thin]">
        {a.turns.length === 0 ? <Intro ai={ai} /> : a.turns.map((t) => <TurnView key={t.key} turn={t} />)}
        <div ref={end} />
      </div>
      <Composer />
    </>
  )
}

function Intro({ ai }: { ai: AISettings }) {
  const a = useAssistant()
  // What the AI sees at the level it runs at, in the words kakapo keeps true of what is built (ai/access.go).
  // The level is the server's own; a page of no server is at the first one.
  const { pathname } = useLocation()
  const server = placeOf(pathname).server
  const access = ai.serverAccess.find((s) => s.id === server)?.access ?? ai.access
  // Each level's words say what it adds to the ones before it, so all of them up to this one are shown.
  const upTo = ai.accessLevels.findIndex((l) => l.id === access)
  const sees = ai.accessLevels
    .slice(0, upTo + 1)
    .map((l) => l.sees)
    .join(" ")
  return (
    <div className="grid gap-3 text-sm">
      <p>
        {a.page
          ? "Ask about what is on this page, or have it explained in plain words."
          : "This page has no text of its own to send. Ask a question, or open a card, a query or the blocking page to have it explained."}
      </p>
      {a.page && (
        <div>
          <Button onClick={a.explain}>Explain this page</Button>
        </div>
      )}
      <p className="text-muted-foreground">
        Opening this panel sent nothing. A question goes to Anthropic, with the page's text when the line above the box
        names the page: that text names the server, the database and its objects, and can hold query text and the names
        of logins, programs and machines.{" "}
        <Link to={aiPath} className="underline">
          What the AI sees
        </Link>
      </p>
      <p className="text-muted-foreground">
        {sees ? `It sees: ${sees} ` : ""}It never changes anything itself, and it cannot save a skill from here:
        skills are kept on the{" "}
        <Link to={skillsPath} className="underline">
          Skills
        </Link>{" "}
        screen.
      </p>
    </div>
  )
}

function TurnView({ turn }: { turn: Turn }) {
  const a = useAssistant()
  const r = turn.result
  const read = r ? [...r.checksRead.map((c) => `the check ${c}`), ...r.skillsRead.map((k) => `the skill ${k}`), ...r.historyRead] : []
  return (
    <div className="mb-4 grid gap-1.5 text-sm">
      <div className="justify-self-end rounded-lg bg-muted px-3 py-1.5">
        <p className="break-words whitespace-pre-wrap">{turn.question}</p>
        {turn.about && (
          <p className="mt-0.5 flex items-center gap-1 text-xs text-muted-foreground">
            <FileText className="size-3" />
            With the page: {turn.about}
          </p>
        )}
      </div>
      {turn.text && <AnswerText text={turn.text} />}
      {turn.state === "asking" && (
        <p className="flex items-center gap-1.5 text-muted-foreground" role="status">
          <Loader2 className="size-3.5 animate-spin" />
          {turn.doing || (turn.text ? "Writing…" : "Thinking…")}
        </p>
      )}
      {r && r.statements.length > 0 && (
        <div className="grid gap-1.5">
          <p className="text-xs text-muted-foreground">Its statements for this SQL Server:</p>
          {r.statements.map((s, i) => (
            <div key={i} className="min-w-0 rounded-md bg-muted p-2 text-xs">
              <pre className="overflow-x-auto font-mono whitespace-pre-wrap break-words">{s.sql}</pre>
              <p className={`mt-1 ${s.outcome === "ran" || s.outcome === "asked" ? "text-muted-foreground" : "text-destructive"}`}>
                {s.outcome === "ran" && `${s.rows} ${s.rows === 1 ? "row" : "rows"}${s.more ? ", and there were more" : ""}`}
                {s.outcome === "refused" && `Not run: ${s.reason}`}
                {s.outcome === "failed" && `Failed: ${s.reason}`}
                {s.outcome === "asked" &&
                  (s.id && s.id === a.waiting
                    ? "Not run. This reads how the database is built, and what it returns goes to Anthropic. It runs only if you press Run."
                    : "It asked you first. This no longer waits for your answer.")}
              </p>
              {s.outcome === "asked" && s.id && s.id === a.waiting && (
                <div className="mt-2 flex gap-2">
                  <Button size="xs" disabled={a.busy} onClick={() => a.run(s.id!)}>
                    Run
                  </Button>
                  <Button size="xs" variant="outline" disabled={a.busy} onClick={() => a.decline(s.id!)}>
                    Don't run
                  </Button>
                </div>
              )}
            </div>
          ))}
        </div>
      )}
      {turn.state === "failed" && (
        <p className="flex items-start gap-1.5 text-destructive" role="alert">
          <XCircle className="mt-0.5 size-3.5 flex-none" />
          <span className="break-words">{turn.error}</span>
        </p>
      )}
      {r && (
        <p className="text-xs text-muted-foreground">
          {read.length > 0 ? `Read ${read.join(", ")}. ` : ""}
          {r.model}
        </p>
      )}
    </div>
  )
}

function Composer() {
  const a = useAssistant()
  const [question, setQuestion] = useState("")
  // The person took the page off the next question: it stays off at this address, and the page at another
  // address is attached again.
  const { pathname } = useLocation()
  const [without, setWithout] = useState<string | null>(null)
  const attached = a.page !== null && without !== pathname
  // A page sent with an earlier question is part of the conversation, and goes with every later one.
  const earlier = a.turns.some((t) => t.about !== "" && t.state === "done") && !a.moved
  const none = earlier
    ? "This page is not sent with this question. What was sent earlier in this conversation still is."
    : "No page is sent with this question."

  function ask() {
    if (!question.trim() || a.busy) return
    a.ask(question, attached)
    setQuestion("")
  }

  return (
    <div className="grid gap-2 border-t px-3 py-3 text-sm">
      {a.moved && (
        <p className="text-xs text-muted-foreground">
          This page is about another server or database: the next question starts a new conversation.
        </p>
      )}
      {a.page ? (
        <p className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs">
          <FileText className="size-3.5 text-muted-foreground" />
          {attached ? (
            <>
              <span>
                With this question: <span className="font-medium">{a.page.title}</span>
              </span>
              <button type="button" className="underline" onClick={() => setWithout(pathname)}>
                Do not send it
              </button>
            </>
          ) : (
            <>
              <span className="text-muted-foreground">{none}</span>
              <button type="button" className="underline" onClick={() => setWithout(null)}>
                Send {a.page.title}
              </button>
            </>
          )}
        </p>
      ) : (
        <p className="text-xs text-muted-foreground">{none}</p>
      )}
      <textarea
        aria-label="Question for the assistant"
        className="min-h-16 w-full rounded-md border bg-transparent px-3 py-2 text-sm outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50"
        placeholder="Ask a question…"
        value={question}
        onChange={(e) => setQuestion(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter" && !e.shiftKey) {
            e.preventDefault()
            ask()
          }
        }}
      />
      <div className="flex flex-wrap items-center gap-2">
        {a.busy ? (
          <Button variant="outline" onClick={a.stop}>
            <Square />
            Stop
          </Button>
        ) : (
          <Button onClick={ask} disabled={!question.trim()}>
            Ask
          </Button>
        )}
        {a.page && a.turns.length > 0 && (
          <Button variant="outline" onClick={a.explain} disabled={a.busy}>
            Explain this page
          </Button>
        )}
      </div>
    </div>
  )
}
