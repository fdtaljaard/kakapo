package domain

import "testing"

// The fingerprint is the same for the same stored content and differs when any stored field does;
// what the case file does not keep of a read (a card's facts, its as-of time, a finding's title or
// fix) does not count.
func TestCardReadFingerprint(t *testing.T) {
	card := Card{ID: CardBackups, Status: StatusAmber, StatusText: "1 thing to do", Verdict: "v", ToDo: 1}
	findings := []Finding{{CheckID: "BAK02", Severity: SeverityHigh, Owner: OwnerClientIT, When: WhenOnline, Effort: EffortQuickWin,
		Object: "Shop", Finding: "f", Why: "w", DoThis: "d", ThenCheck: "t", Evidence: "e", Clock: ClockNow}}
	checks := []CheckStatus{{CheckID: "BAK02", Status: CheckFinding}, {CheckID: "BAK03", Status: CheckSkipped, Note: "n"}}
	base := CardReadFingerprint(card, findings, checks)
	if len(base) != 32 || base != CardReadFingerprint(card, findings, checks) {
		t.Fatalf("fingerprint %q is not stable", base)
	}

	// Not stored, so not a change.
	same := card
	same.Title, same.Question, same.Facts, same.Note, same.ForClientIT, same.Fixable = "T", "Q", []Fact{{Label: "l"}}, "note", 3, 2
	sameFindings := []Finding{findings[0]}
	sameFindings[0].Title, sameFindings[0].FixID = "A title", "some-fix"
	if got := CardReadFingerprint(same, sameFindings, checks); got != base {
		t.Errorf("fields the store does not keep changed the fingerprint")
	}

	// Stored, so a change.
	cards := map[string]func(c *Card){
		"status": func(c *Card) { c.Status = StatusRed }, "status text": func(c *Card) { c.StatusText = "x" },
		"verdict": func(c *Card) { c.Verdict = "x" }, "to do": func(c *Card) { c.ToDo = 2 }, "card": func(c *Card) { c.ID = CardStorage },
	}
	for name, change := range cards {
		c := card
		change(&c)
		if CardReadFingerprint(c, findings, checks) == base {
			t.Errorf("a changed %s left the fingerprint as it was", name)
		}
	}
	fields := map[string]func(f *Finding){
		"check": func(f *Finding) { f.CheckID = "BAK03" }, "severity": func(f *Finding) { f.Severity = SeverityLow },
		"owner": func(f *Finding) { f.Owner = OwnerUs }, "when": func(f *Finding) { f.When = WhenNone },
		"effort": func(f *Finding) { f.Effort = EffortNone }, "object": func(f *Finding) { f.Object = "x" },
		"finding": func(f *Finding) { f.Finding = "x" }, "why": func(f *Finding) { f.Why = "x" },
		"do this": func(f *Finding) { f.DoThis = "x" }, "then check": func(f *Finding) { f.ThenCheck = "x" },
		"evidence": func(f *Finding) { f.Evidence = "x" }, "clock": func(f *Finding) { f.Clock = "" },
	}
	for name, change := range fields {
		f := []Finding{findings[0]}
		change(&f[0])
		if CardReadFingerprint(card, f, checks) == base {
			t.Errorf("a finding's changed %s left the fingerprint as it was", name)
		}
	}
	if CardReadFingerprint(card, nil, checks) == base || CardReadFingerprint(card, append(findings, findings[0]), checks) == base {
		t.Errorf("a finding more or less left the fingerprint as it was")
	}
	for name, k := range map[string][]CheckStatus{
		"status":  {{CheckID: "BAK02", Status: CheckPassed}, checks[1]},
		"note":    {checks[0], {CheckID: "BAK03", Status: CheckSkipped, Note: "other"}},
		"missing": {checks[0]},
		"order":   {checks[1], checks[0]},
	} {
		if CardReadFingerprint(card, findings, k) == base {
			t.Errorf("checks changed (%s) and the fingerprint did not", name)
		}
	}
	// A text moved from one field to the next is a change: the fields are told apart.
	a := []Finding{{CheckID: "X", Finding: "ab", Why: "c"}}
	b := []Finding{{CheckID: "X", Finding: "a", Why: "bc"}}
	if CardReadFingerprint(card, a, nil) == CardReadFingerprint(card, b, nil) {
		t.Errorf("two findings that split their text differently share a fingerprint")
	}
}
