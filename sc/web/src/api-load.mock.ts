// Dev only: the load strip at the top of the database page (docs/phase5i-contract.md) with made-up data: a
// working day that is busier than usual late in the morning. Set localStorage "mock.loadNoBand" to "1" for a
// database kakapo has not watched long enough to know what is usual.
import type { Load, LoadDays, LoadHour, LoadMeasure } from "./api-load"
import type { FeatureMock } from "./api.mock"

// The server's clock without a zone: "2026-11-05T10:41:00".
function serverClock(d: Date): string {
  const p = (n: number) => String(n).padStart(2, "0")
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}:00`
}

// How busy an ordinary working day is at each hour, as a share of its peak.
const shape = [0.05, 0.04, 0.04, 0.04, 0.05, 0.1, 0.25, 0.55, 0.8, 0.95, 1, 0.9, 0.7, 0.85, 0.95, 0.9, 0.75, 0.5, 0.3, 0.2, 0.35, 0.3, 0.15, 0.08]

const round1 = (n: number) => Math.round(n * 10) / 10
const unknown: LoadMeasure = { value: null, low: null, high: null, median: null }

function measure(value: number | null, usual: number, band: boolean, whole = false): LoadMeasure {
  const r = whole ? Math.round : round1
  if (!band) return { value: value === null ? null : r(value), low: null, high: null, median: null }
  return { value: value === null ? null : r(value), low: r(usual * 0.7), high: r(usual * 1.3), median: r(usual) }
}

function load(database: string, days: LoadDays): Load {
  const band = localStorage.getItem("mock.loadNoBand") !== "1"
  const now = new Date()
  const hours: LoadHour[] = shape.map((share, hour) => {
    const future = hour > now.getHours()
    // Late morning runs hot today: above the usual range at 10 and 11.
    const today = share * (hour === 10 || hour === 11 ? 1.45 : 1.05)
    const cores = measure(future ? null : today * 5, share * 5, band)
    return {
      hour,
      cores,
      queries: measure(future ? null : today * 42_000, share * 42_000, band, true),
      threads: measure(future ? null : today * 3, share * 3, band),
      above: !future && cores.value !== null && cores.high !== null && cores.value > cores.high,
      inProgress: hour === now.getHours(),
      future,
    }
  })
  const current = hours[now.getHours()]
  const since = new Date(now.getTime() - 30 * 60_000)
  const weekend = now.getDay() === 0 || now.getDay() === 6
  return {
    database,
    days,
    serverNow: serverClock(now),
    kind: weekend ? "weekend" : "working",
    daysCompared: band ? Math.round((days * 5) / 7) : 0,
    daysLeftOut: band ? 1 : 0,
    now: { cores: current.cores, queries: current.queries, threads: current.threads ?? unknown, since: serverClock(since), showSince: false, cpuCount: 8 },
    hours,
    queryStore: {
      state: "READ_WRITE", intervalMinutes: 15, recording: true,
      oldest: serverClock(new Date(now.getTime() - 30 * 86_400_000)), newest: serverClock(now),
    },
    chart: true,
    key: band
      ? `The band is the usual range at each hour over the ${weekend ? "weekend" : "working"} days of the last ${days} days.`
      : "No usual range yet: Query Store holds less than three days of this kind of day.",
    notes: band ? ["One day was left out: Query Store recorded nothing for most of it."] : [],
    liveFlags: [],
  }
}

export const mockLoad: FeatureMock = async (method, path) => {
  const m = path.match(/^\/api\/servers\/\d+\/databases\/([^/]+)\/load\?days=(\d+)/)
  if (!m || method !== "GET") return undefined
  return load(decodeURIComponent(m[1]), Number(m[2]) as LoadDays)
}
