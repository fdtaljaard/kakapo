package domain

import "time"

// The case file's history as the SQL agent reads it (ROADMAP, the AI, item 5): earlier reads of a card,
// what changed, and the decisions recorded. Each is said in words kakapo already has: a finding's block
// (FindingHandover), a card's answer as the database page says it, a change's line on the What changed?
// screen (AuditRow.Line) and a decision record's line (RecordLine). Nothing here is stored.

// StoredCardRead is one read of a card as the case file keeps it (card_read with its findings): the card
// as it stood, when it was first read so, when it was last read and found the same (zero when the row
// is from before that was kept), and its findings without their Copy text.
type StoredCardRead struct {
	Card       Card
	CapturedAt time.Time
	SeenAt     time.Time
	Findings   []Finding
}

// CardReadHead is a stored read's first lines: the card's answer as the database page's text says it,
// then when it was read and until when it was found the same.
func CardReadHead(r StoredCardRead, zone *time.Location) string {
	c := r.Card
	for _, def := range CardDefs {
		if def.ID == c.ID {
			if c.Title == "" {
				c.Title = def.Title
			}
			if c.Question == "" {
				c.Question = def.Question
			}
		}
	}
	when := "Read " + handoverTime(r.CapturedAt, zone)
	if r.SeenAt.After(r.CapturedAt) {
		when += ", and read the same until " + handoverTime(r.SeenAt, zone)
	}
	return cardAnswer(c) + "\n" + when
}

// CardReadFindings are a stored read's findings as their full blocks (full) or as their first lines
// only, as of the read, in the place p. A stored finding has no title: it is taken from its check.
func CardReadFindings(r StoredCardRead, p HandoverPlace, full bool) []string {
	out := make([]string, 0, len(r.Findings))
	for _, f := range r.Findings {
		if f.Title == "" {
			if c, ok := CheckByID(f.CheckID); ok {
				f.Title = c.Title
			}
		}
		if full {
			out = append(out, FindingHandover(f, p, r.CapturedAt))
		} else {
			out = append(out, "- "+findingHead(f, p))
		}
	}
	return out
}

// decisionChecks names the check behind each decision a record can be about.
var decisionChecks = map[string]string{DecisionRowVersioning: "DEC01"}

// DecisionHistoryLine is one decision record as a line: the decision's title, then the record as the
// decision row says it (RecordLine), and "(review due)" as the row's Copy text adds it.
func DecisionHistoryLine(r DecisionRecord) string {
	title := r.Decision
	if c, ok := CheckByID(decisionChecks[r.Decision]); ok {
		title = c.Title
	}
	line := r.Line
	if line == "" {
		line = RecordLine(r)
	}
	if r.ReviewDue {
		line += " (review due)"
	}
	return title + ": " + line
}
