import type { CardID } from "@/api"

import { backupsKit } from "./backups"
import { designKit } from "./design"
import type { CardKit } from "./kit"
import { performanceKit } from "./performance"
import { setupKit } from "./setup"
import { storageKit } from "./storage"
import { upkeepKit } from "./upkeep"

// The kit of each card, by the card's id: what the card page (screens/card.tsx) draws for that card
// beside its findings and checks. A new card adds its kit here; the page itself does not change.
const cardKits: Record<CardID, CardKit> = {
  backups: backupsKit,
  setup: setupKit,
  storage: storageKit,
  upkeep: upkeepKit,
  performance: performanceKit,
  design: designKit,
}

// kitFor is the kit of a card, or an empty one for an id the page does not know (the detail read
// then answers "there is no such card").
export function kitFor(cardId: string): CardKit {
  return (cardKits as Record<string, CardKit | undefined>)[cardId] ?? {}
}
