import { createElement } from "react"
import type { Options } from "react-markdown"
import remarkGfm from "remark-gfm"

// How kakapo draws the Markdown of an answer from the SQL agent (components/answer-text.tsx). An answer is
// built from text that comes from a SQL Server and from people, so nothing in it may reach out of kakapo on
// its own or by a careless click: an image is not drawn at all (drawing one fetches its address), a link is
// drawn as its words with the address beside them and is not a link, and HTML in the answer is never HTML
// here (no rehype-raw). Kept apart from the component, in plain TypeScript, so `npm test` can prove it.
export const answerMarkdown: Options = {
  remarkPlugins: [remarkGfm],
  disallowedElements: ["img"],
  components: {
    a: ({ href, children }) => createElement("span", null, children, href && children !== href ? ` (${href})` : null),
    // A table is wider than the panel more often than not: it scrolls in its own box.
    table: ({ children }) => createElement("div", { className: "overflow-x-auto" }, createElement("table", null, children)),
  },
}
