// Dev only: the AI settings, the skills and the SQL agent (docs/phase5y-contract.md) with made-up data, so
// the AI and Skills screens can be built and seen without a server or a key. Nothing here reaches Anthropic.
// Set localStorage "mock.aiNoKey" to "1" to start without a saved key (the agent then refuses, as kakapo does).
import { ApiError } from "./api"
import type { AIReply, AISettings, AskResult, Skill, SkillDetail, SkillScope, SkillVersion } from "./api-ai"
import type { FeatureMock } from "./api.mock"

const iso = (daysAgo: number) => new Date(Date.now() - daysAgo * 86_400_000).toISOString()
const wait = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))

const models = [
  { id: "claude-opus-5-5", name: "Claude Opus 5.5", when: "The default." },
  { id: "claude-sonnet-5-5", name: "Claude Sonnet 5.5", when: "Faster, about half the price." },
  { id: "claude-haiku-5-5", name: "Claude Haiku 5.5", when: "Cheapest, for simple work." },
]

let hasKey = localStorage.getItem("mock.aiNoKey") !== "1"
let keyHint = "sk-ant-…m0ck"
let model = models[0].id

function settings(): AISettings {
  const m = models.find((x) => x.id === model) ?? models[0]
  return { provider: "anthropic", hasKey, keyHint: hasKey ? keyHint : undefined, model: m.id, modelName: m.name, models }
}

interface Stored extends Skill {
  versions: SkillVersion[]
}

let nextId = 4
const skills: Stored[] = [
  {
    id: 1, name: "stock-count-freeze", scope: "global", madeBy: "you", version: 2, updatedAt: iso(3),
    description: "Use when a stock count is running or planned: what must not be changed on the server meanwhile.",
    body: "During a stock count no index work and no statistics update on the count tables.\nAsk who runs the count before proposing a change.",
    versions: [
      { version: 2, madeBy: "you", removed: false, createdAt: iso(3) },
      { version: 1, madeBy: "you", removed: false, createdAt: iso(20) },
    ],
  },
  {
    id: 2, name: "month-end-load", scope: "server", serverId: 1, madeBy: "agent", version: 1, updatedAt: iso(1),
    note: "Saved after the question about the slow invoice run.",
    description: "Use for questions about slowness in the last three working days of a month on this server.",
    body: "The invoice run starts at 18:00 on the last working day and holds locks on the order tables for about an hour.\nSlowness then is expected; look at blocking before anything else.",
    versions: [{ version: 1, madeBy: "agent", note: "Saved after the question about the slow invoice run.", removed: false, createdAt: iso(1) }],
  },
  {
    id: 3, name: "pick-table-archive", scope: "database", serverId: 1, database: "WarehouseLive", madeBy: "you", version: 1, updatedAt: iso(9),
    description: "Use when a question touches dbo.Pick or its archive job in this database.",
    body: "dbo.Pick is archived nightly; rows older than 90 days move to dbo.Pick_Archive.\nA report that needs older picks reads the archive table.",
    versions: [{ version: 1, madeBy: "you", removed: false, createdAt: iso(9) }],
  },
]

// The skills that apply at a place: the global ones, the server's, and the database's.
function at(server: number, database: string): Stored[] {
  return skills.filter(
    (k) => k.scope === "global" || (k.scope === "server" && k.serverId === server) || (k.scope === "database" && k.serverId === server && k.database === database),
  )
}

const plain = ({ versions: _versions, ...k }: Stored): Skill => k

function asText(k: Skill): string {
  return `---\nname: ${k.name}\ndescription: ${k.description}\n---\n\n${k.body}\n`
}

// A SKILL.md as kakapo reads it, far enough for the screen: a name and a description between the dashes.
function parse(text: string): { name: string; description: string; body: string } {
  const m = /^---\r?\n([\s\S]*?)\r?\n---\r?\n?([\s\S]*)$/.exec(text.trim())
  const field = (key: string) => new RegExp(`^${key}:\\s*(.+)$`, "m").exec(m?.[1] ?? "")?.[1]?.trim() ?? ""
  const name = field("name")
  const description = field("description")
  if (!m || !name) throw new ApiError("the skill has no name: it starts with ---, name: and description:, then ---", 400)
  if (!description) throw new ApiError("the skill has no description: say in one sentence when it applies", 400)
  return { name, description, body: (m[2] ?? "").trim() }
}

export const mockAI: FeatureMock = async (method, path, init) => {
  const body = <T,>() => JSON.parse(String(init?.body ?? "{}")) as T

  if (path === "/api/ai" && method === "GET") return settings()
  if (path === "/api/ai/key" && method === "PUT") {
    const key = body<{ key?: string }>().key?.trim() ?? ""
    await wait(600)
    if (!key.startsWith("sk-ant-")) throw new ApiError("Anthropic did not accept this key: an Anthropic key starts with sk-ant-.", 400)
    hasKey = true
    keyHint = `${key.slice(0, 7)}…${key.slice(-4)}`
    return settings()
  }
  if (path === "/api/ai/key" && method === "DELETE") {
    hasKey = false
    return settings()
  }
  if (path === "/api/ai/model" && method === "PUT") {
    const id = body<{ model?: string }>().model ?? ""
    if (!models.some((m) => m.id === id)) throw new ApiError(`there is no model named "${id}"`, 400)
    model = id
    return settings()
  }
  if (path === "/api/ai/test-message" && method === "POST") {
    if (!hasKey) throw new ApiError("No Anthropic key is saved: add one on the AI page.", 409)
    await wait(900)
    const reply: AIReply = { text: "kakapo can reach me. (Mock data: nothing was sent.)", model, inputTokens: 21, outputTokens: 14 }
    return reply
  }

  const list = path.match(/^\/api\/skills(?:\?(.*))?$/)
  if (list && method === "GET") {
    const q = new URLSearchParams(list[1] ?? "")
    return at(Number(q.get("server")) || 0, q.get("database") ?? "").map(plain)
  }
  if (list && method === "POST") {
    const up = body<{ text: string; scope: SkillScope; server: number; database: string }>()
    const parsed = parse(up.text)
    const place = { scope: up.scope, serverId: up.server || undefined, database: up.database || undefined }
    const old = skills.find((k) => k.name === parsed.name && k.scope === place.scope && k.serverId === place.serverId && k.database === place.database)
    const version = (old?.version ?? 0) + 1
    const entry: SkillVersion = { version, madeBy: "you", removed: false, createdAt: iso(0) }
    const saved: Stored = { ...(old ?? { id: nextId++, versions: [] }), ...place, ...parsed, madeBy: "you", note: undefined, version, updatedAt: iso(0) }
    saved.versions = [entry, ...(old?.versions ?? [])]
    if (old) skills[skills.indexOf(old)] = saved
    else skills.push(saved)
    return plain(saved)
  }

  const one = path.match(/^\/api\/skills\/(\d+)$/)
  if (one) {
    const k = skills.find((x) => x.id === Number(one[1]))
    if (!k) throw new ApiError("there is no such skill", 404)
    if (method === "GET") {
      const detail: SkillDetail = { ...plain(k), text: asText(k), versions: k.versions }
      return detail
    }
    if (method === "DELETE") {
      skills.splice(skills.indexOf(k), 1)
      return null // 204, no body
    }
  }

  if (path === "/api/agent/ask" && method === "POST") {
    const ask = body<{ question: string; server: number; database: string }>()
    if (!hasKey) throw new ApiError("No Anthropic key is saved: add one on the AI page.", 409)
    if (!ask.question.trim()) throw new ApiError("a question is needed", 400)
    await wait(2500)
    const read = at(ask.server, ask.database).slice(0, 2)
    const result: AskResult = {
      answer:
        "Mock data: no question was sent to Anthropic.\n\n" +
        (read.length > 0 ? `I read ${read.map((k) => k.name).join(" and ")} first. ` : "") +
        "With a real key the SQL agent answers here, in plain words, from the skills that apply and what kakapo has read.",
      model, rounds: read.length + 1, inputTokens: 1840, outputTokens: 212,
      skillsRead: read.map((k) => k.name),
      skillsSaved: [],
    }
    return result
  }
  return undefined
}
