import { useCallback, useMemo, useRef, useState } from "react"
import { useLocation } from "react-router-dom"

import { ApiError } from "@/api"
import { aiApi, askStream, type AskPage, type SkillPlace } from "@/api-ai"
import { AssistantContext, PageTextContext, placeOf, sameSubject, type Assistant, type Turn } from "@/lib/assistant"

// The assistant's state (lib/assistant.ts says what it is): what the screen in front registered, the
// conversation's id and place, and the questions and answers to show.
export function AssistantProvider({ children }: { children: React.ReactNode }) {
  const { pathname } = useLocation()
  const here = useMemo(() => placeOf(pathname), [pathname])
  const [open, setOpen] = useState(false)
  const [page, setPage] = useState<AskPage | null>(null)
  const [turns, setTurns] = useState<Turn[]>([])
  const [busy, setBusy] = useState(false)
  // The conversation kakapo keeps: its id once the first question was answered, and what it is about.
  const [kept, setKept] = useState<{ id: string; place: SkillPlace } | null>(null)
  // The statement the agent proposed that waits for the person: its id, as kakapo gave it.
  const [waiting, setWaiting] = useState<string | null>(null)
  const abort = useRef<AbortController | null>(null)
  const keys = useRef(0)

  const send = useCallback(
    async (question: string, explain: boolean, sent: AskPage | undefined, run?: string) => {
      if (busy) return
      // Allowing a statement goes on with the conversation that proposed it, wherever the person is now.
      const goOn = kept !== null && (run !== undefined || sameSubject(kept.place, here))
      if (run !== undefined && !goOn) return
      const place = goOn ? kept.place : here
      const key = ++keys.current
      const shown = run !== undefined ? "Run the statement" : explain ? "Explain this page" : question
      const turn: Turn = { key, question: shown, about: sent?.title ?? "", text: "", doing: run !== undefined ? "Running the statement…" : "", state: "asking" }
      // Any other question takes the place of a statement that waits: kakapo drops it too.
      if (run === undefined) setWaiting(null)
      setTurns((prev) => (goOn ? [...prev, turn] : [turn]))
      if (!goOn) setKept(null)
      const patch = (change: (t: Turn) => Partial<Turn>) =>
        setTurns((prev) => prev.map((t) => (t.key === key ? { ...t, ...change(t) } : t)))
      const failed = (error: string) => patch(() => ({ text: "", doing: "", state: "failed", error }))
      const controller = new AbortController()
      abort.current = controller
      setBusy(true)
      let ended = false
      try {
        await askStream(
          {
            question: explain ? "" : question,
            server: place.server ?? 0,
            database: place.server && place.database ? place.database : "",
            page: sent,
            explain,
            conversation: goOn ? kept.id : "new",
            run,
          },
          (event) => {
            switch (event.type) {
              case "text":
                patch((t) => ({ text: t.text + event.text, doing: "" }))
                break
              case "reset":
                patch(() => ({ text: "" }))
                break
              case "step":
                patch(() => ({ doing: event.text }))
                break
              case "done":
                ended = true
                if (event.answer.conversation) setKept({ id: event.answer.conversation, place })
                setWaiting(event.answer.statements.find((s) => s.outcome === "asked" && s.id)?.id ?? null)
                patch(() => ({ text: event.answer.answer, doing: "", state: "done", result: event.answer }))
                break
              case "error":
                ended = true
                failed(event.error)
                break
            }
          },
          controller.signal,
        )
        if (!ended) failed("The answer stopped before it was finished. Ask again.")
      } catch (e) {
        failed(controller.signal.aborted ? "Stopped." : (e as Error).message)
        // kakapo no longer has the conversation (it was restarted): the next question starts a new one.
        if (e instanceof ApiError && e.status === 404) setKept(null)
        // The statement no longer waits (it did not run, or a later question took its place).
        if (e instanceof ApiError && (e.status === 404 || e.status === 409)) setWaiting(null)
      } finally {
        setBusy(false)
      }
    },
    [busy, kept, here],
  )

  const value = useMemo<Assistant>(
    () => ({
      open,
      setOpen,
      page,
      turns,
      busy,
      moved: kept !== null && !sameSubject(kept.place, here),
      waiting,
      run: (statement) => {
        if (statement === waiting) void send("", false, undefined, statement)
      },
      decline: (statement) => {
        if (statement !== waiting || busy) return
        setWaiting(null)
        // kakapo drops it at the next question anyway: telling it now is so the case file says who said no.
        if (kept) void aiApi.decline(kept.id, statement).catch(() => {})
      },
      ask: (question, withPage) => void send(question.trim(), false, withPage && page ? page : undefined),
      explain: () => {
        if (page) void send("", true, page)
      },
      stop: () => abort.current?.abort(),
      startOver: () => {
        abort.current?.abort()
        setTurns([])
        setKept(null)
        setWaiting(null)
      },
    }),
    [open, page, turns, busy, kept, waiting, send, here],
  )

  return (
    <PageTextContext.Provider value={setPage}>
      <AssistantContext.Provider value={value}>{children}</AssistantContext.Provider>
    </PageTextContext.Provider>
  )
}
