import { createContext } from "react"

import type { HandoverContext } from "@/lib/handover"

// Where the page is, for a FindingCard that is not given it: the card page provides it, so the findings
// drawn inside the panels (STO10, DLK01) know the server, database and machine too.
export const FindingContext = createContext<HandoverContext | null>(null)
