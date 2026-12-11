// `npm test`. How an answer's Markdown is drawn (src/lib/answer-markdown.ts): the usual elements are drawn,
// and nothing in an answer reaches out of kakapo: no image, no link to click, no HTML.
import assert from "node:assert/strict"
import { test } from "node:test"

import { createElement } from "react"
import { renderToStaticMarkup } from "react-dom/server"
import Markdown from "react-markdown"

import { answerMarkdown } from "../src/lib/answer-markdown.ts"

const draw = (text: string) => renderToStaticMarkup(createElement(Markdown, answerMarkdown, text))

test("an answer's Markdown is drawn as elements", () => {
  const html = draw(
    "## Backups\n\nThe log is **not** backed up.\n\n- one\n- two\n\n1. first\n2. second\n\n" +
      "Run `sp_who2`.\n\n```sql\nSELECT 1;\n```\n\n| Database | Recovery |\n| --- | --- |\n| Sales | FULL |\n",
  )
  for (const want of ["<h2>Backups</h2>", "<strong>not</strong>", "<ul>", "<ol>", "<code>sp_who2</code>", "<pre><code", "<th>Database</th>", "<td>FULL</td>"]) {
    assert.ok(html.includes(want), `${want} is missing from ${html}`)
  }
  assert.ok(html.includes('<div class="overflow-x-auto"><table>'), "the table does not scroll in its own box")
})

test("an image in an answer draws nothing and fetches nothing", () => {
  const html = draw("Before ![the plan](https://example.invalid/p.png?d=Sales) after\n\n![ref][1]\n\n[1]: https://example.invalid/r.png")
  assert.ok(!html.includes("<img") && !html.includes("example.invalid"), html)
  assert.ok(html.includes("Before") && html.includes("after"), html)
})

test("a link in an answer is its words and its address, never a link", () => {
  const html = draw("See [Microsoft's page](https://learn.microsoft.com/sql) and https://example.invalid/x plainly.")
  assert.ok(!html.includes("<a") && !html.includes("href"), html)
  assert.ok(html.includes("Microsoft&#x27;s page (https://learn.microsoft.com/sql)"), html)
  assert.equal(html.split("https://example.invalid/x").length, 2, html)
})

test("HTML in an answer is never HTML here", () => {
  const html = draw('<img src="https://example.invalid/a.png">\n\ntext <script>alert(1)</script> <a href="https://example.invalid">x</a>')
  assert.ok(!html.includes("<img") && !html.includes("<script") && !html.includes("<a "), html)
})
