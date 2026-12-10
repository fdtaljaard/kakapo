package domain

import (
	"fmt"
	"strings"
)

// What kakapo knows about its own checks, as an AI reads it (SCOPE.md, rules 2 and 3: the knowledge the
// app's texts use is the AI's reference too). The records themselves are in knowledge_<card>.go; this
// file only lists them and hands one out as text.

// checkCardTitle is the title of the card a check belongs to. The decisions are not one of the six
// cards: they have their own part of the database page.
func checkCardTitle(card CardID) string {
	if def, ok := FindCardDef(card); ok {
		return def.Title
	}
	if card == CardDecisions {
		return "Decisions"
	}
	return string(card)
}

// CheckList lists every check kakapo has by id and title, under its card, in catalogue order: enough to
// pick the record to read, and no more.
func CheckList() string {
	var b strings.Builder
	var card CardID
	for i, c := range Checks {
		if i == 0 || c.Card != card {
			card = c.Card
			if i > 0 {
				b.WriteString("\n")
			}
			b.WriteString(checkCardTitle(card) + ":\n")
		}
		fmt.Fprintf(&b, "- %s: %s\n", c.ID, c.Title)
	}
	return b.String()
}

// CheckKnowledge is what kakapo knows about the check id (any case): the check, and its record as text
// with the fixes kakapo offers for it. ok is false when there is no such check.
func CheckKnowledge(id string) (c Check, record string, ok bool) {
	c, ok = CheckByID(strings.ToUpper(strings.TrimSpace(id)))
	if !ok {
		return Check{}, "", false
	}
	var b strings.Builder
	b.WriteString(c.Text())
	first := true
	for _, d := range FixDefs {
		if d.CheckID != c.ID {
			continue
		}
		if first {
			b.WriteString("Fixes kakapo offers from a finding of this check (a person previews and applies them):\n")
			first = false
		}
		fmt.Fprintf(&b, "- %s (%s, %s)\n", d.Title, d.Setting, d.Scope)
	}
	return c, b.String(), true
}

// CheckName names a check for a person: its title and card, since an id means nothing to them.
func CheckName(c Check) string {
	return c.Title + " (" + checkCardTitle(c.Card) + ")"
}
