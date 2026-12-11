// Phase 5y (docs/phase5y-contract.md): the AI settings, the SQL agent's skills and the agent itself. The
// API key goes out once, on saveKey, and never comes back: the settings carry only hasKey and keyHint.

import { ApiError, request } from "./api"
import { takeEvents } from "./lib/ask-stream"

export interface AIModel {
  id: string
  name: string
  when: string
}

// How far the AI may reach (internal/ai/access.go): each level allows what the ones before it allow.
// "read" is read-only with system statements only; "read-schema" also lets the agent propose a statement
// about how a database is built, which runs only when the person allows it.
export type AIAccess = "strict" | "read" | "read-schema" | "full"

export interface AIAccessLevel {
  id: AIAccess
  name: string
  sees: string // what the AI can see at this level
  leaves: string // what leaves the machine for Anthropic
  built: boolean // false: kakapo has nothing at this level yet, and it cannot be chosen
}

export interface AISettings {
  provider: string
  hasKey: boolean
  keyHint?: string
  model: string
  modelName: string
  models: AIModel[]
  access: AIAccess // for a question about no server: always the strict level
  serverAccess: ServerAccess[] // each registered server's own level
  accessLevels: AIAccessLevel[] // the narrowest first
}

// How far the AI may reach on one registered server. A server starts at the strict level.
export interface ServerAccess {
  id: number
  name: string
  access: AIAccess
}

// One statement the agent asked of the SQL Server, and what became of it. Every one is shown.
export interface AgentStatementRun {
  sql: string
  // "asked": the statement reads how the database is built and waits for the person to allow it.
  outcome: "ran" | "refused" | "failed" | "asked"
  id?: string // names a statement that was asked, for the person's Run or Don't run
  rows: number
  more: boolean // the statement had more rows than kakapo reads
  reason?: string // why it was refused or how it failed
}

export interface AIReply {
  text: string
  model: string
  inputTokens: number
  outputTokens: number
}

export type SkillScope = "global" | "server" | "database"

export interface Skill {
  id: number
  name: string
  description: string
  body: string
  extra?: string
  scope: SkillScope
  serverId?: number
  database?: string
  madeBy: "you" | "agent"
  note?: string
  version: number
  updatedAt: string
}

export interface SkillVersion {
  version: number
  madeBy: "you" | "agent"
  note?: string
  removed: boolean
  createdAt: string
}

export interface SkillDetail extends Skill {
  text: string // the skill as SKILL.md
  versions: SkillVersion[] // newest first
}

export interface AskResult {
  answer: string
  model: string
  rounds: number
  inputTokens: number
  outputTokens: number
  skillsRead: string[]
  skillsSaved: Skill[]
  checksRead: string[] // kakapo's checks whose records the agent read, each by its title and card
  historyRead: string[] // what the agent read of kakapo's stored history of the server, in words for the person
  statements: AgentStatementRun[] // what the agent asked of the SQL Server itself, in order
  page: string // the title of the page the question was asked about; "" for none
  conversation: string // the id of the kept conversation the answer belongs to; "" for a question on its own
}

// A page of kakapo as text, sent with a question: its title, in kakapo's own words, and the text kakapo
// wrote for it (a Copy text, or several joined). The page hands back what it was given and words nothing.
export interface AskPage {
  title: string
  text: string
}

// One question to the SQL agent (service.AgentAsk). conversation is left out for a question on its own,
// "new" to start a conversation kakapo keeps, or the id an earlier answer gave. explain asks kakapo's own
// question about the page ("Explain this page") instead of one the person typed.
export interface AskBody {
  question: string
  server: number
  database: string
  page?: AskPage
  explain?: boolean
  conversation?: string
  // The id of the statement the agent proposed in this conversation and the person allows, instead of a
  // question. Only the id is sent: kakapo runs the statement it kept.
  run?: string
}

// What the page is told while the agent answers (internal/api/ai.go): pieces of the answer, a note before a
// tool call withdrawn, what the agent is doing, and then one last event with the whole answer or the error.
export type AskEvent =
  | { type: "text"; text: string }
  | { type: "reset" }
  | { type: "step"; text: string }
  | { type: "done"; answer: AskResult }
  | { type: "error"; error: string; answer?: AskResult }

// Dev only, as in api.ts: the stream does not go through request, so it has its own switch. It is a constant
// of this module so that a production build drops the branch and the mock file with it.
const useMock = import.meta.env.DEV && import.meta.env.VITE_MOCK_API === "1"

// askStream asks and hands each event to onEvent as it arrives. It resolves when the stream ends, which is
// after "done" or "error" unless the connection dropped. An ask refused before anything was written rejects
// with an ApiError, as any other request does; aborting signal stops the ask and rejects with the abort.
export async function askStream(body: AskBody, onEvent: (event: AskEvent) => void, signal?: AbortSignal): Promise<void> {
  if (useMock) {
    const { mockAskStream } = await import("./api-ai.mock")
    return mockAskStream(body, onEvent, signal)
  }
  const res = await fetch("/api/agent/ask/stream", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
    signal,
  })
  if (!res.ok || !res.body) {
    let message = res.statusText
    try {
      const refused = (await res.json()) as { error?: string }
      if (refused.error) message = refused.error
    } catch {
      /* no JSON body */
    }
    throw new ApiError(message, res.status)
  }
  const reader = res.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ""
  for (;;) {
    const { done, value } = await reader.read()
    if (done) break
    const taken = takeEvents<AskEvent>(buffer + decoder.decode(value, { stream: true }))
    buffer = taken.rest
    taken.events.forEach(onEvent)
  }
}

// Where a list, an upload or a question applies: global, one server, or one database on it.
export interface SkillPlace {
  server?: number
  database?: string
}

function placeQuery(p: SkillPlace): string {
  const q = new URLSearchParams()
  if (p.server) q.set("server", String(p.server))
  if (p.server && p.database) q.set("database", p.database)
  const s = q.toString()
  return s ? `?${s}` : ""
}

export function placeScope(p: SkillPlace): SkillScope {
  if (p.server && p.database) return "database"
  if (p.server) return "server"
  return "global"
}

export const aiApi = {
  settings: () => request<AISettings>("/api/ai"),
  saveKey: (key: string) => request<AISettings>("/api/ai/key", { method: "PUT", body: JSON.stringify({ key }) }),
  removeKey: () => request<AISettings>("/api/ai/key", { method: "DELETE" }),
  setModel: (model: string) => request<AISettings>("/api/ai/model", { method: "PUT", body: JSON.stringify({ model }) }),
  // The person's no to a statement the agent proposed.
  decline: (conversation: string, statement: string) =>
    request<void>("/api/agent/decline", { method: "POST", body: JSON.stringify({ conversation, statement }) }),
  setAccess: (server: number, access: AIAccess) =>
    request<AISettings>("/api/ai/access", { method: "PUT", body: JSON.stringify({ server, access }) }),
  testMessage: () => request<AIReply>("/api/ai/test-message", { method: "POST" }),

  skills: (p: SkillPlace) => request<Skill[]>(`/api/skills${placeQuery(p)}`),
  skill: (id: number) => request<SkillDetail>(`/api/skills/${id}`),
  uploadSkill: (text: string, p: SkillPlace) =>
    request<Skill>("/api/skills", {
      method: "POST",
      body: JSON.stringify({
        text,
        scope: placeScope(p),
        server: p.server ?? 0,
        database: p.server && p.database ? p.database : "",
      }),
    }),
  // 204 with no body.
  removeSkill: (id: number) => request<void>(`/api/skills/${id}`, { method: "DELETE" }),
  ask: (question: string, p: SkillPlace, page?: AskPage) =>
    request<AskResult>("/api/agent/ask", {
      method: "POST",
      body: JSON.stringify({ question, server: p.server ?? 0, database: p.server && p.database ? p.database : "", page }),
    }),
}
