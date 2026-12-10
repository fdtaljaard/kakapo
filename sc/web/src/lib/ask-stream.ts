// The ask as kakapo streams it (POST /api/agent/ask/stream, internal/api/ai.go): server-sent events, each
// one "data:" line of JSON. takeEvents is the reader's pure part: what a buffer of received text holds as
// whole events, and the unfinished rest to keep for the next piece. A piece can end anywhere, in the middle
// of an event or of a line, so nothing is parsed until its blank line has arrived.

export function takeEvents<T>(buffer: string): { events: T[]; rest: string } {
  const events: T[] = []
  const text = buffer.replaceAll("\r\n", "\n")
  let from = 0
  for (;;) {
    const end = text.indexOf("\n\n", from)
    if (end < 0) break
    const data = text
      .slice(from, end)
      .split("\n")
      .filter((line) => line.startsWith("data:"))
      .map((line) => line.slice(5).trimStart())
      .join("\n")
    from = end + 2
    if (!data) continue // a comment or a keep-alive
    try {
      events.push(JSON.parse(data) as T)
    } catch {
      // Not an event of kakapo's: left out.
    }
  }
  return { events, rest: text.slice(from) }
}
