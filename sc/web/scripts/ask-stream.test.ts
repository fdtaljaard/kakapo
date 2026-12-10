// `npm test` (node's own test runner, no dependency). The reader of the ask's stream, the part that is pure:
// a piece of the stream can end anywhere, and no event is lost or read twice.
import assert from "node:assert/strict"
import { test } from "node:test"

import { takeEvents } from "../src/lib/ask-stream.ts"

const stream =
  'data: {"type":"text","text":"Session 64 "}\n\n' +
  ": ping\n\n" +
  'data: {"type":"reset"}\n\n' +
  'data: {"type":"step","text":"Reading the check"}\r\n\r\n' +
  'data: {"type":"text","text":"holds\\n\\nthe others up. é"}\n\n' +
  'data: {"type":"done","answer":{"answer":"Session 64 holds"}}\n\n'

const whole = [
  { type: "text", text: "Session 64 " },
  { type: "reset" },
  { type: "step", text: "Reading the check" },
  { type: "text", text: "holds\n\nthe others up. é" },
  { type: "done", answer: { answer: "Session 64 holds" } },
]

test("the ask's stream read whole", () => {
  assert.deepEqual(takeEvents(stream), { events: whole, rest: "" })
})

test("the ask's stream cut at every place: the same events, each once", () => {
  for (let cut = 0; cut <= stream.length; cut++) {
    const first = takeEvents(stream.slice(0, cut))
    const second = takeEvents(first.rest + stream.slice(cut))
    assert.deepEqual([...first.events, ...second.events], whole, `cut at ${cut}`)
    assert.equal(second.rest, "", `cut at ${cut}`)
  }
})

test("an unfinished event waits, and a line that is not kakapo's is left out", () => {
  assert.deepEqual(takeEvents('data: {"type":"te'), { events: [], rest: 'data: {"type":"te' })
  assert.deepEqual(takeEvents('data: not json\n\ndata: {"type":"reset"}\n\ndata: {"ty'), { events: [{ type: "reset" }], rest: 'data: {"ty' })
})
