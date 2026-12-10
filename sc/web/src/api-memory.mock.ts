// Dev only: the Memory screen and Database detail (docs/phase5v-contract.md) with made-up data: an instance
// with no cap, where one database holds most of the cache. The two slow reads take a few seconds and stop
// when the request is aborted, so Stop can be seen. Set localStorage "mock.memoryFails" to "1" for the 502
// a server that cannot be reached gives.
import { ApiError } from "./api"
import type { DatabaseMemory, DatabaseMemoryPage, MemoryDBs, MemoryPage, MemorySnapshotInfo, MemoryView } from "./api-memory"
import type { FeatureMock } from "./api.mock"

const iso = (minutesAgo = 0) => new Date(Date.now() - minutesAgo * 60_000).toISOString()

// A slow read: ends early, as a stopped request does, when its signal is aborted.
function slow(ms: number, signal?: AbortSignal | null): Promise<void> {
  return new Promise((resolve, reject) => {
    const stopped = () => reject(new DOMException("The read was stopped.", "AbortError"))
    if (signal?.aborted) return stopped()
    const t = setTimeout(resolve, ms)
    signal?.addEventListener("abort", () => {
      clearTimeout(t)
      stopped()
    })
  })
}

const snapshots: MemorySnapshotInfo[] = [{ id: 1, takenAt: iso(26 * 60), kind: "instance", databases: true }]
let nextSnapshot = 2
let byDatabase: MemoryDBs | null = null
const details = new Map<string, DatabaseMemory>()

function databases(): MemoryDBs {
  return {
    readAt: iso(),
    seconds: 4.2,
    rows: [
      { id: 5, name: "WarehouseLive", gb: 31.4, share: 71, user: true, flag: "Holds most of the cache." },
      { id: 6, name: "WarehouseArchive", gb: 8.9, share: 20, user: true },
      { id: 2, name: "tempdb", gb: 2.6, share: 6, user: false },
      { id: 7, name: "Reporting", gb: 1.1, share: 3, user: true, flag: "Read-only since the last restart.", flagNote: true },
    ],
    totalGB: 44,
    dataCacheGB: 44.6,
    reconcileText: "The databases add up to 44.0 GB; the data cache is 44.6 GB.",
  }
}

function view(): MemoryView {
  return {
    takenAt: iso(),
    tone: "amber",
    verdict: "SQL Server has no memory cap and holds 52.3 GB of the server's 64 GB; Windows has 3.1 GB free.",
    signals: [
      { level: "amber", text: "Max server memory is not set: SQL Server can take what Windows and other services need." },
      { level: "amber", text: "5.8 GB of the plan cache is single-use ad hoc plans." },
    ],
    glance: {
      totalGB: 64, sqlGB: 52.3, otherGB: 8.6, freeGB: 3.1, lockedGB: 0, committedGB: 52.3, targetGB: 57.6,
      cap: "no cap", capMB: 2_147_483_647, min: "0 MB", startedAt: iso(9 * 24 * 60), uptime: "9 days",
      memoryModel: "Conventional", lockPages: false, windowsState: "Available physical memory is high",
      nodePLE: [{ node: "000", seconds: 4310 }], grantsPending: 0, filling: false,
    },
    clerks: {
      groups: [
        { name: "Data cache", gb: 44.6, share: 85 },
        { name: "Plan cache", gb: 6.4, share: 12 },
        { name: "Everything else", gb: 1.3, share: 3 },
      ],
      top: [
        { type: "MEMORYCLERK_SQLBUFFERPOOL", group: "Data cache", gb: 44.6 },
        { type: "CACHESTORE_SQLCP", group: "Plan cache", gb: 5.9 },
        { type: "CACHESTORE_OBJCP", group: "Plan cache", gb: 0.5 },
        { type: "MEMORYCLERK_SQLQUERYEXEC", group: "Everything else", gb: 0.4 },
      ],
      totalGB: 52.3, singleUseAdhocGB: 5.8, adHocOn: false, grantedWorkspaceGB: 0.2,
      reconcileText: "The clerks add up to 52.3 GB, which is what SQL Server has committed.",
    },
    databases: byDatabase,
    handover: "Memory on WMS-SQL01\n\nMock data: kakapo writes the real Copy text.",
  }
}

function page(snapshotId: number): MemoryPage {
  return { view: view(), snapshotId, live: true, snapshots: structuredClone(snapshots), serverName: "WMS-SQL01" }
}

function detail(database: string): DatabaseMemory {
  return {
    database,
    takenAt: iso(),
    seconds: 3.6,
    answer: `${database} holds 31.4 GB of the cache; 9.2 GB of it has not been read in the last 24 hours.`,
    cachedGB: 31.4, hotGB: 18.1, warmGB: 4.1, coldGB: 9.2,
    coldNote: "Usage is counted since the restart, 9 days ago.",
    indexes: 214,
    rows: [
      {
        table: "dbo.Pick", index: "PK_Pick", type: "clustered", cachedMB: 11_420, totalMB: 14_800, cachedPct: 77,
        seeks: 4_820_113, scans: 12, lookups: 911_204, updates: 2_114_870, lastRead: iso(1), temperature: "hot",
        keys: "PickId", includes: "", flags: [],
      },
      {
        table: "dbo.StockMovement", index: "IX_StockMovement_Date", type: "nonclustered", cachedMB: 6_690, totalMB: 6_900, cachedPct: 97,
        seeks: 310_442, scans: 1_904, lookups: 0, updates: 1_480_066, lastRead: iso(3), temperature: "hot",
        keys: "MovedAt", includes: "ItemId, Quantity", flags: ["Scanned often: a scan reads the whole index into memory."],
      },
      {
        table: "dbo.AuditTrail", index: "PK_AuditTrail", type: "clustered", cachedMB: 9_210, totalMB: 41_300, cachedPct: 22,
        seeks: 0, scans: 0, lookups: 0, updates: 6_204_118, temperature: "cold",
        keys: "AuditId", includes: "", flags: ["Written, never read: its pages are in memory only because they were changed."],
      },
      {
        table: "dbo.Item", index: "IX_Item_Barcode", type: "nonclustered", cachedMB: 4_100, totalMB: 4_100, cachedPct: 100,
        seeks: 96_300, scans: 0, lookups: 0, updates: 8_410, lastRead: iso(240), temperature: "warm",
        keys: "Barcode", includes: "ItemId", flags: [],
      },
    ],
    rest: { indexes: 210, cachedMB: 734 },
    handover: `Memory of ${database} on WMS-SQL01\n\nMock data: kakapo writes the real Copy text.`,
  }
}

function databasePage(database: string, snapshotId: number): DatabaseMemoryPage {
  return {
    detail: details.get(database) ?? null,
    snapshotId,
    snapshots: structuredClone(snapshots.filter((s) => s.kind === "database" && s.database === database)),
    serverName: "WMS-SQL01",
  }
}

export const mockMemory: FeatureMock = async (method, path, init) => {
  const m = path.match(/^\/api\/servers\/\d+\/memory(\/[^?]*)?(\?.*)?$/)
  if (!m) return undefined
  if (localStorage.getItem("mock.memoryFails") === "1") throw new ApiError("could not reach WMS-SQL01: the network path was not found", 502)
  const rest = m[1] ?? ""
  const snapshotId = Number(new URLSearchParams(m[2] ?? "").get("snapshot")) || 0
  if (snapshotId && !snapshots.some((s) => s.id === snapshotId)) throw new ApiError("there is no such snapshot", 404)

  if (rest === "" && method === "GET") return page(snapshotId)
  if (rest === "/snapshot" && method === "POST") {
    await slow(6000, init?.signal)
    byDatabase = databases()
    snapshots.unshift({ id: nextSnapshot, takenAt: iso(), kind: "instance", databases: true })
    return page(nextSnapshot++)
  }
  const db = rest.match(/^\/databases\/([^/]+)(\/snapshot)?$/)
  if (!db) return undefined
  const database = decodeURIComponent(db[1])
  if (!db[2] && method === "GET") return databasePage(database, snapshotId)
  if (db[2] && method === "POST") {
    await slow(5000, init?.signal)
    details.set(database, detail(database))
    snapshots.unshift({ id: nextSnapshot, takenAt: iso(), kind: "database", database, databases: false })
    return databasePage(database, nextSnapshot++)
  }
  return undefined
}
