import Markdown from "react-markdown"

import { answerMarkdown } from "@/lib/answer-markdown"
import { cn } from "@/lib/utils"

// Tailwind's reset takes the bullets, the heading sizes and the table lines away, so each element an answer
// can hold is given its look here.
const look =
  "min-w-0 space-y-2 break-words " +
  "[&_h1]:text-base [&_h1]:font-semibold [&_h2]:text-base [&_h2]:font-semibold [&_h3]:font-semibold [&_h4]:font-medium " +
  "[&_h1]:pt-1 [&_h2]:pt-1 [&_h3]:pt-1 " +
  "[&_ul]:list-disc [&_ul]:space-y-1 [&_ul]:pl-5 [&_ol]:list-decimal [&_ol]:space-y-1 [&_ol]:pl-5 [&_li>ul]:mt-1 [&_li>ol]:mt-1 [&_li>p]:mb-1 " +
  "[&_strong]:font-semibold " +
  "[&_code]:rounded [&_code]:bg-muted [&_code]:px-1 [&_code]:py-0.5 [&_code]:font-mono [&_code]:text-[0.85em] " +
  "[&_pre]:overflow-x-auto [&_pre]:rounded-md [&_pre]:bg-muted [&_pre]:p-2 [&_pre_code]:bg-transparent [&_pre_code]:p-0 " +
  "[&_blockquote]:border-l-2 [&_blockquote]:pl-3 [&_blockquote]:text-muted-foreground " +
  "[&_hr]:border-border " +
  "[&_table]:text-xs [&_th]:border [&_th]:px-2 [&_th]:py-1 [&_th]:text-left [&_th]:font-medium [&_td]:border [&_td]:px-2 [&_td]:py-1 [&_td]:align-top"

// An answer from the SQL agent, which writes Markdown: headings, lists, code and tables are drawn as such.
// What an answer may not do here is in lib/answer-markdown.ts.
export function AnswerText({ text, className }: { text: string; className?: string }) {
  return (
    <div className={cn(look, className)}>
      <Markdown {...answerMarkdown}>{text}</Markdown>
    </div>
  )
}
