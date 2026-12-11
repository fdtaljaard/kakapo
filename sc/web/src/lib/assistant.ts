import { createContext, useContext, useEffect } from "react"
import { matchPath } from "react-router-dom"

import type { AskPage, AskResult, SkillPlace } from "@/api-ai"

// The assistant (ROADMAP, the AI, item 4): a panel beside any page, opened from the help icon in the top
// bar, where the person asks the SQL agent about what is on screen and goes on from its answer.
//
//   - A screen says what it shows with usePageText: its title in kakapo's own words and the text kakapo
//     wrote for it (a Copy text). Nothing is read from the screen itself, and a screen with no such text
//     registers nothing. The panel sends that text only with a question, and says so each time.
//   - The conversation is kakapo's (internal/service/conversation.go): this file holds its id and what to
//     show, and sends each next question with the id. What was said before is never sent from here.
//   - A conversation is about one server and database. On another one the next question starts a new one.
//   - A statement about how a database is built is only proposed by the agent. It runs when the person
//     presses Run, which sends its id; any other question drops it.

// One question and its answer, as the panel shows them.
export interface Turn {
  key: number
  question: string
  about: string // the title of the page sent with the question; "" for none
  text: string // the answer, as far as it has been written
  doing: string // what the agent is doing right now; "" once text arrives
  state: "asking" | "done" | "failed"
  error?: string
  result?: AskResult
}

export interface Assistant {
  open: boolean
  setOpen: (open: boolean) => void
  page: AskPage | null // what the screen in front registered
  turns: Turn[]
  busy: boolean
  // moved: there is a conversation, and the page in front is about another server or database.
  moved: boolean
  // waiting: the id of the statement the agent proposed that waits for the person's answer; null for none.
  // run allows it (kakapo runs it and the agent goes on from what it returned), decline says no.
  waiting: string | null
  run: (statement: string) => void
  decline: (statement: string) => void
  ask: (question: string, withPage: boolean) => void
  explain: () => void
  stop: () => void
  startOver: () => void
}

// The provider is components/assistant-provider.tsx.
export const AssistantContext = createContext<Assistant | null>(null)
export const PageTextContext = createContext<(page: AskPage | null) => void>(() => {})

export function useAssistant(): Assistant {
  const assistant = useContext(AssistantContext)
  if (!assistant) throw new Error("useAssistant outside AssistantProvider")
  return assistant
}

// usePageText tells the assistant what this screen shows: title is kakapo's own name for the page, never an
// object's name, and text is what kakapo wrote for it. Nothing while text is empty (still loading, or failed).
export function usePageText(title: string, text: string | null | undefined) {
  const setPage = useContext(PageTextContext)
  useEffect(() => {
    if (!text) return
    setPage({ title, text })
    return () => setPage(null)
  }, [setPage, title, text])
}

// The server and database a page is about, from its address; neither on a page of no instance.
export function placeOf(pathname: string): SkillPlace {
  const server = Number(matchPath("/instances/:id/*", pathname)?.params.id)
  if (!Number.isInteger(server) || server <= 0) return {}
  const raw =
    matchPath("/instances/:id/databases/:db/*", pathname)?.params.db ??
    matchPath("/instances/:id/memory/databases/:db/*", pathname)?.params.db
  if (!raw) return { server }
  try {
    return { server, database: decodeURIComponent(raw) }
  } catch {
    return { server, database: raw }
  }
}

// Whether a conversation about `about` can go on from a page about `here`: on a page of no instance (the AI
// screen, Home), and on the same server unless both name a database and they differ.
export function sameSubject(about: SkillPlace, here: SkillPlace): boolean {
  if (!here.server) return true
  if (about.server !== here.server) return false
  return !about.database || !here.database || about.database === here.database
}
