// Dev only: the AI settings, the skills and the SQL agent (docs/phase5y-contract.md) with made-up data, so
// the AI and Skills screens can be built and seen without a server or a key. Nothing here reaches Anthropic.
// Set localStorage "mock.aiNoKey" to "1" to start without a saved key (the agent then refuses, as kakapo does).
// Set the mock server's level to Read-only on the AI screen, then ask the panel "what is running now?" to
// see the agent's own statements, one of them refused. At "system and schema", ask about a view's code to
// see a statement that waits for Run or Don't run.
// Set "mock.askFails" to "1" to see a streamed answer fail part-way (the assistant's panel).
import { ApiError } from "./api"
import type { AIAccess, AIAccessLevel, AIReply, AISettings, AskBody, AskEvent, AskResult, Skill, SkillDetail, SkillScope, SkillVersion } from "./api-ai"
import type { FeatureMock } from "./api.mock"

const iso = (daysAgo: number) => new Date(Date.now() - daysAgo * 86_400_000).toISOString()
const wait = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))

const models = [
  { id: "claude-opus-5-5", name: "Claude Opus 5.5", when: "The default." },
  { id: "claude-sonnet-5-5", name: "Claude Sonnet 5.5", when: "Faster, about half the price." },
  { id: "claude-haiku-5-5", name: "Claude Haiku 5.5", when: "Cheapest, for simple work." },
]

// The levels as internal/ai/access.go has them.
const accessLevels: AIAccessLevel[] = [
  {
    id: "strict",
    name: "Strict read-only",
    built: true,
    sees: "Your question, the page of kakapo you ask it about, its skills, kakapo's own record of each of its checks, and, in the assistant's panel or with a page, what kakapo has kept about the server and database you ask about: its earlier reads of a card, what changed and what kakapo applied, and the decisions recorded.",
    leaves: "Your question, the name and description of every skill that applies, and the full text of each skill it reads go to Anthropic, with kakapo's own text about its checks. When you ask about a page, so does that page's text, as kakapo wrote it for the page's Copy buttons: it names the server, the database and its objects, and can hold query text and the names of logins, programs and machines. When it reads what kakapo has kept about the server, that goes too: earlier findings, what changed and who changed it, and the decisions recorded with the reasons people gave, naming the server, the database, its objects, and the logins and machines involved. In the assistant's panel each next question is sent with the questions and answers before it.",
  },
  {
    id: "read",
    name: "Read-only, system only",
    built: true,
    sees:
      "Also asks this SQL Server questions of its own, through kakapo, in the assistant's panel or with a page: one SELECT at a time, which kakapo checks twice before it runs, limits and keeps in the case file, and shows you. " +
      "It reads SQL Server's own views: the state and settings of the instance and of every database on it, what is running and what ran with its query text and plans, Query Store, backup and job history, and objects by name and size. " +
      "It never reads a table of a database, a statistics histogram, a password or a credential. Query text and plans show some of how a database is built: a plan names the tables, columns and indexes it uses, and the text of a statement that ran inside a procedure is that procedure's whole code.",
    leaves:
      "Also what those statements return, which is about the whole instance and not only the database you ask about: the name, size and backup history of every database on the server, " +
      "the logins, programs and machines connected to it, query text and plans from any database on it, with the code of a procedure that ran and the table, column and index names a plan holds, and the names and sizes of objects, in other databases too. A value written in a query's text goes with it. Never a row of a table, and never a statistics histogram.",
  },
  {
    id: "read-schema",
    name: "Read-only, system and schema",
    built: true,
    sees:
      "Also reads how a database is built (the one you ask about, or master, msdb or tempdb): its columns, keys and constraints, and the stored code of its views, procedures, functions and triggers. " +
      "It proposes one such statement at a time in the assistant's panel; you see it first, and it runs only when you press Run, each time. It never reads a row of a table.",
    leaves: "Also what the statements you allow return: the names and types of columns, keys and constraints, and stored code as it is written, with any name, value or password written in that code.",
  },
  {
    id: "full",
    name: "Full access",
    built: false,
    sees: "Also drafts a change. kakapo previews it, and only your Apply runs it: the AI never changes a server itself.",
    leaves: "The same as the level before it.",
  },
]
// Each mock server's own level; the mock has one server.
const serverAccess: { id: number; name: string; access: AIAccess }[] = [{ id: 1, name: "Client A production", access: "strict" }]

let hasKey = localStorage.getItem("mock.aiNoKey") !== "1"
let keyHint = "sk-ant-…m0ck"
let model = models[0].id

function settings(): AISettings {
  const m = models.find((x) => x.id === model) ?? models[0]
  return {
    provider: "anthropic",
    hasKey,
    keyHint: hasKey ? keyHint : undefined,
    model: m.id,
    modelName: m.name,
    models,
    access: "strict",
    serverAccess: serverAccess.map((a) => ({ ...a })),
    accessLevels,
  }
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
  if (path === "/api/ai/access" && method === "PUT") {
    const want = body<{ server?: number; access?: string }>()
    const id = want.access ?? ""
    const level = accessLevels.find((l) => l.id === id)
    if (!level) throw new ApiError(`unknown access level "${id}"`, 400)
    if (!level.built) {
      throw new ApiError(`${level.name} is not built yet: the AI has nothing to do at that level. It stays at Strict read-only.`, 409)
    }
    const own = serverAccess.find((a) => a.id === want.server)
    if (!own) throw new ApiError(`server ${want.server} is not registered`, 404)
    own.access = level.id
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

  if (path === "/api/agent/decline" && method === "POST") {
    mockWaiting.delete(body<{ conversation: string }>().conversation)
    return null // 204, no body
  }
  if (path === "/api/agent/ask" && method === "POST") {
    const ask = body<AskBody>()
    const result = mockAnswer(ask)
    await wait(2500)
    mockKeep(result)
    return result
  }
  return undefined
}

// The agent's mock answer to one ask, refused as kakapo refuses (internal/service/ai.go). A conversation gets
// an id and counts its questions, so the panel's going-on can be seen.
const mockConversations = new Map<string, number>()
// The statement each mock conversation put to the person, by the conversation's id.
const mockWaiting = new Map<string, { id: string; sql: string }>()
let mockStatements = 0

function mockAnswer(ask: AskBody): AskResult {
  if (!hasKey) throw new ApiError("No Anthropic API key is saved. Add one on the AI screen.", 409)
  const page = ask.page?.text.trim() ? ask.page : undefined
  if (ask.explain && !page) throw new ApiError("There is no page to explain.", 400)
  if (!ask.explain && !ask.run && !ask.question.trim()) throw new ApiError("Type a question for the agent.", 400)
  if (page && !page.title.trim()) throw new ApiError("A page sent with a question needs its title.", 400)
  if (page && page.text.length > 60000) {
    throw new ApiError(`This page's text is too long to send with a question: ${page.text.length} characters, and the most is 60000. Ask about one part of it.`, 400)
  }
  let conversation = ask.conversation ?? ""
  if (conversation === "new") conversation = `mock-${mockConversations.size + 1}`
  else if (conversation && !mockConversations.has(conversation) && !/^mock-\d+$/.test(conversation)) {
    throw new ApiError("kakapo no longer has this conversation: it keeps one only while it runs. Start a new one.", 404)
  }
  // A question counts once it is answered (mockKeep): kakapo keeps nothing of one that failed or was stopped.
  const asked = (mockConversations.get(conversation) ?? 0) + 1
  const level = serverAccess.find((a) => a.id === ask.server)?.access ?? "strict"
  // The person allowed the statement that waits: kakapo runs it and the agent goes on from what it returned.
  if (ask.run) {
    const waits = mockWaiting.get(conversation)
    if (!waits || waits.id !== ask.run) {
      throw new ApiError("That statement is no longer waiting: a later question took its place. Ask again if you still want it read.", 409)
    }
    mockWaiting.delete(conversation)
    return {
      answer:
        "Mock data: no question was sent to Anthropic, and nothing ran.\n\n" +
        "With a real key kakapo runs the statement you allowed and the agent goes on from what it returned: here, the view's code.\n\n" +
        "The view filters on `YEAR(OrderDate)`, so SQL Server cannot use the index on `OrderDate`.",
      model, rounds: 1, inputTokens: 2310, outputTokens: 96,
      skillsRead: [], skillsSaved: [], checksRead: [], historyRead: [],
      statements: [{ sql: waits.sql, outcome: "ran", rows: 1, more: false }],
      page: "",
      conversation,
    }
  }
  // Any other question takes the place of a statement that waits.
  mockWaiting.delete(conversation)
  // As kakapo puts a schema statement to the person: at "system and schema", in a kept conversation.
  const schema = level === "read-schema" && conversation !== "" && /code|column|key|built|definition/i.test(ask.question)
  const proposed = schema
    ? { id: `mock-statement-${++mockStatements}`, sql: "SELECT OBJECT_NAME(object_id) AS module, definition\nFROM sys.sql_modules\nWHERE object_id = OBJECT_ID('dbo.vLateOrders')" }
    : undefined
  if (proposed) mockWaiting.set(conversation, proposed)
  const read = at(ask.server, ask.database).slice(0, 2)
  const memory = /memory/i.test(ask.question) || /memory/i.test(page?.title ?? "")
  // As kakapo offers read_history: only where the agent cannot save a skill (a page, or a conversation).
  const history = ask.server > 0 && (page !== undefined || conversation !== "") && /chang|since|before|decid/i.test(ask.question)
  // As kakapo offers query_sql: on a server set to Read-only, and only where the agent cannot save a skill.
  const queries =
(level === "read" || level === "read-schema") && (page !== undefined || conversation !== "") && /running|now|size|sql server/i.test(ask.question)
  return {
    answer:
      "Mock data: no question was sent to Anthropic.\n\n" +
      (conversation ? `This is question ${asked} of this conversation. ` : "") +
      (read.length > 0 ? `I read ${read.map((k) => k.name).join(" and ")} first. ` : "") +
      (page ? `The page you sent is "${page.title.trim()}", ${page.text.length} characters, and begins: ${page.text.trim().split("\n")[0]}\n\n` : "No page came with the question. ") +
      "With a real key the SQL agent answers here, in plain words, from the page, the skills that apply and kakapo's own record of its checks.\n\n" +
      // The agent writes Markdown: one of everything the panel draws, and an image and a link, which it does not.
      "## What an answer can look like\n\n" +
      "The log is **not** backed up, and `sp_who2` shows who is connected.\n\n" +
      "- A point\n- Another, with a part of its own\n  - the part\n\n" +
      "1. Do this first\n2. Then this\n\n" +
      "```sql\nSELECT name, recovery_model_desc FROM sys.databases WHERE recovery_model_desc = 'FULL' ORDER BY name;\n```\n\n" +
      "| Database | Recovery | Last log backup |\n| --- | --- | --- |\n| Sales | FULL | 3 days ago |\n| Stock | SIMPLE | not needed |\n\n" +
      "> A quoted line.\n\n" +
      "An image is not drawn: ![a picture](https://example.invalid/picture.png) and a link is shown with its address: [Microsoft's page](https://learn.microsoft.com/sql).",
    model, rounds: read.length + 1, inputTokens: 1840, outputTokens: 212,
    skillsRead: read.map((k) => k.name),
    skillsSaved: [],
    checksRead: memory ? ["Max server memory is configured (Setup and configuration)"] : [],
    historyRead: history ? ["kakapo's record of what changed on this server"] : [],
    statements: [
      ...(queries
        ? ([
            { sql: "SELECT TOP (10) r.session_id, r.status, r.wait_type, r.total_elapsed_time, t.text\nFROM sys.dm_exec_requests r CROSS APPLY sys.dm_exec_sql_text(r.sql_handle) t\nWHERE r.session_id <> @@SPID ORDER BY r.total_elapsed_time DESC", outcome: "ran", rows: 4, more: false },
            { sql: "SELECT TOP (5) * FROM dbo.Lines", outcome: "refused", rows: 0, more: false, reason: "kakapo does not let the statement read from dbo.Lines: it is not on kakapo's list of system views. A table of the database is never read, and neither is a password, a credential or a statistics histogram." },
          ] as AskResult["statements"])
        : []),
      ...(proposed ? ([{ sql: proposed.sql, outcome: "asked", id: proposed.id, rows: 0, more: false }] as AskResult["statements"]) : []),
    ],
    page: page?.title.trim() ?? "",
    conversation,
  }
}

function mockKeep(answer: AskResult) {
  if (answer.conversation) mockConversations.set(answer.conversation, (mockConversations.get(answer.conversation) ?? 0) + 1)
}

// The ask as a stream (askStream in api-ai.ts): a note that is withdrawn, what the agent is doing, the
// answer a few words at a time, then the whole answer. Set localStorage "mock.askFails" to "1" to see it
// fail part-way.
export async function mockAskStream(ask: AskBody, onEvent: (event: AskEvent) => void, signal?: AbortSignal): Promise<void> {
  const result = mockAnswer(ask)
  const pause = async (ms: number) => {
    await wait(ms)
    signal?.throwIfAborted()
  }
  await pause(700)
  onEvent({ type: "text", text: "Let me look that up." })
  await pause(500)
  onEvent({ type: "reset" })
  for (const name of [...result.checksRead.map((c) => `kakapo's record of the check ${c}`), ...result.skillsRead.map((k) => `the skill ${k}`), ...result.historyRead]) {
    onEvent({ type: "step", text: `Reading ${name}` })
    await pause(700)
  }
  for (const statement of ask.run ? [] : result.statements) {
    onEvent({ type: "step", text: `Asking SQL Server: ${statement.sql.replace(/\s+/g, " ").slice(0, 160)}` })
    await pause(900)
  }
  const words = result.answer.split(/(?<= )/)
  for (let i = 0; i < words.length; i += 3) {
    onEvent({ type: "text", text: words.slice(i, i + 3).join("") })
    await pause(60)
    if (i > 12 && localStorage.getItem("mock.askFails") === "1") {
      onEvent({ type: "error", error: "Anthropic is busy or down right now (529). Try again shortly.", answer: { ...result, answer: "" } })
      return
    }
  }
  mockKeep(result)
  onEvent({ type: "done", answer: result })
}
