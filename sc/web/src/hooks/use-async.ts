import { useCallback, useEffect, useState, type DependencyList } from "react"

import { ApiError } from "@/api"

// One read from the server as a screen holds it: being read, read, or failed with the server's message and,
// when the server answered, its status (404: there is no such thing).
export type Async<T> =
  | { kind: "loading" }
  | { kind: "ready"; value: T }
  | { kind: "error"; message: string; status?: number }

// useAsync reads when the component mounts and again whenever deps change, and holds the answer. An answer
// that arrives after a newer read began, or after the component is gone, is ignored. While a newer read runs
// because deps changed, the last answer stays; reload() reads again and shows "loading" meanwhile (Refresh,
// Try again). set() puts a value in place of the answer, for a screen that got a newer one another way.
//
// Not for a read that keeps its last answer on screen while it refreshes on a timer or after an apply: the
// card, the overview and the load strip have their own hooks for that.
export function useAsync<T>(read: () => Promise<T>, deps: DependencyList) {
  const [load, setLoad] = useState<Async<T>>({ kind: "loading" })
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    let cancelled = false
    read().then(
      (value) => !cancelled && setLoad({ kind: "ready", value }),
      (e: unknown) =>
        !cancelled &&
        setLoad({
          kind: "error",
          message: e instanceof Error ? e.message : String(e),
          status: e instanceof ApiError ? e.status : undefined,
        }),
    )
    return () => {
      cancelled = true
    }
    // read is a new function on every render; deps say when what it reads has changed.
  }, [...deps, attempt]) // eslint-disable-line react-hooks/exhaustive-deps

  const reload = useCallback(() => {
    setLoad({ kind: "loading" })
    setAttempt((n) => n + 1)
  }, [])
  const set = useCallback((value: T) => setLoad({ kind: "ready", value }), [])

  return { load, reload, set }
}
