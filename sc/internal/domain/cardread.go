package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
)

// CardReadFingerprint names what the case file keeps of one read of a card: the card's status, its
// status text, verdict and count of things to do, every finding as stored and every check's status
// and note, as a short hash (docs/architecture-review-2026-12-09.md, 5.4). Two reads with the same
// fingerprint would store the same rows, so the second is not stored again: the case file keeps one
// row per change, and when the read was last seen as it is.
//
// The whole stored content counts, the evidence included: a finding whose words carry a live number
// (megabytes in use now, a share of CPU) is a change whenever that number moves.
func CardReadFingerprint(c Card, findings []Finding, checks []CheckStatus) string {
	h := sha256.New()
	write := func(parts ...string) {
		for _, part := range parts {
			// The length first, so two parts can never be read as one split elsewhere.
			fmt.Fprintf(h, "%d:%s", len(part), part)
		}
	}
	write(string(c.ID), c.Status, c.StatusText, c.Verdict, fmt.Sprint(c.ToDo))
	write(fmt.Sprint(len(findings)))
	for _, f := range findings {
		write(f.CheckID, string(f.Severity), f.Owner, f.When, f.Effort, f.Object, f.Finding, f.Why, f.DoThis, f.ThenCheck, f.Evidence, f.Clock)
	}
	write(fmt.Sprint(len(checks)))
	for _, k := range checks {
		write(k.CheckID, k.Status, k.Note)
	}
	_, _ = io.WriteString(h, "v1")
	return hex.EncodeToString(h.Sum(nil)[:16])
}
