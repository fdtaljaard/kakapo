// Phase 5y (docs/phase5y-contract.md): the AI settings, the SQL agent's skills and the agent itself. The
// API key goes out once, on saveKey, and never comes back: the settings carry only hasKey and keyHint.

import { request } from "./api"

export interface AIModel {
  id: string
  name: string
  when: string
}

export interface AISettings {
  provider: string
  hasKey: boolean
  keyHint?: string
  model: string
  modelName: string
  models: AIModel[]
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
  // 204 with no body: request() would try to read JSON, so this one fetches itself.
  removeSkill: async (id: number) => {
    const res = await fetch(`/api/skills/${id}`, { method: "DELETE" })
    if (!res.ok) {
      let message = res.statusText
      try {
        const body = (await res.json()) as { error?: string }
        if (body.error) message = body.error
      } catch {
        /* no JSON body */
      }
      throw new Error(message)
    }
  },
  ask: (question: string, p: SkillPlace) =>
    request<AskResult>("/api/agent/ask", {
      method: "POST",
      body: JSON.stringify({ question, server: p.server ?? 0, database: p.server && p.database ? p.database : "" }),
    }),
}
