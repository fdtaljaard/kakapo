import type { ComponentType, ReactNode } from "react"
import type { LucideIcon } from "lucide-react"

import type { CardDetail, Finding, Fix, Overview } from "@/api"
import type { HandoverContext } from "@/lib/handover"

// What a card adds to the card page (screens/card.tsx). The page is a frame: the header, the findings,
// the checks, the fix dialog. Everything that belongs to one card lives in that card's kit, in its own
// file in this folder, and the frame picks the kit by the card's id (cards/index.ts). The frame names no
// card, no fix and no check: a new card is a new kit and one line in the index
// (docs/architecture-review-2026-12-09.md, section 6).
//
// A kit file exports one record, its kit, and keeps its components to itself. That is on purpose, and
// the lint rule that wants a file to export only components is off for this folder (.oxlintrc.json): in
// development an edit to a kit redraws the card page whole instead of the one component.
export interface CardKit {
  // The card's frame also follows the database page's read: it is busy while that loads, shows its
  // error, and Refresh and an applied fix read it again (Setup, whose Query Store row is the overview's).
  followsOverview?: boolean
  // Buttons in the header that open a page of this card's own.
  links?: (serverId: number, database: string) => CardLink[]
  // Above the findings: the card's answer first.
  Top?: ComponentType<CardPartProps>
  // Between the findings and the checks: the card's standing rows and panels. A grey card draws it too.
  Middle?: ComponentType<CardPartProps>
  // The findings themselves, when the card does not list them ranked (Performance groups by clock).
  Findings?: ComponentType<CardFindingsProps>
  // The check whose finding a panel of the card draws, so the list leaves it out.
  panelCheck?: string
  // The findings the card's panels draw: they count for the checks list and for Copy all.
  panelFindings?: (detail: CardDetail) => Finding[]
  // Where a panel's finding was read, when that is not the card's own as-of. undefined for the card's.
  contextFor?: (f: Finding, detail: CardDetail, card: HandoverContext) => HandoverContext | undefined
  // The dialog title of a finding's fix when it is not the finding's own title.
  fixTitle?: (f: Finding, fixId: string, fixes?: Fix[]) => string | undefined
  // More than one Apply for a finding, each named for what it does.
  choices?: (f: Finding, fixes?: Fix[]) => ApplyChoice[] | undefined
  // The page where a finding's next read lives.
  investigate?: (f: Finding, serverId: number, database: string) => Investigate | undefined
}

export interface CardLink {
  label: string
  to: string
  icon: LucideIcon
}

export interface Investigate {
  label?: string
  to: string
}

export interface ApplyChoice {
  label: string
  options?: Record<string, string>
  fixId?: string
}

// A fix to preview in the dialog.
export interface FixAsk {
  fixId: string
  title: string
  options?: Record<string, string>
}

// What the frame hands a card's own parts.
export interface CardPartProps {
  serverId: number
  database: string
  detail: CardDetail
  // The database page's read; null while it is being read, also again after a fix was applied.
  overview: Overview | null
  // Where the card's findings were read, for Copy.
  handover: HandoverContext
  // Opens the fix dialog on its preview.
  fix: (ask: FixAsk) => void
  // Shows a result the card's detail does not carry yet (a report just read), until a read does.
  patch: (change: (detail: CardDetail) => CardDetail) => void
}

export interface CardFindingsProps {
  findings: Finding[]
  // When SQL Server started, from the overview when there is one.
  startedAt?: string
  onApply?: (f: Finding, options?: Record<string, string>, fixId?: string) => void
  investigate?: (f: Finding) => Investigate | undefined
}

// A part of the card's page that a tree topic opens ("/cards/upkeep#maintenance-plan", lib/nav-topics.ts).
// It takes no room when the part draws nothing.
export function Part({ id, children }: { id: string; children: ReactNode }) {
  return (
    <div id={id} className="scroll-mt-6 empty:hidden">
      {children}
    </div>
  )
}
