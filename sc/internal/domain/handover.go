package domain

import (
	"strings"
	"time"
)

// The Copy block of a finding (docs/phase4a-contract.md, SCOPE section 3 item 10): the finding, why, do
// this and evidence as one plain-text block, ready for whoever owns it. It is written here, once, and
// the browser copies what it is given (docs/architecture-review-2026-12-09.md, section 11 step 6), so
// the page, a pasted mail and the AI's page context read the same words.

// HandoverPlace is where the hand-over texts of one answer say their findings were read. An empty
// field leaves its part out.
type HandoverPlace struct {
	Server   string // @@SERVERNAME, or the registered host when it could not be read
	Database string
	// Machine is the Windows machine SQL Server runs on: a step that needs hands on the server names it.
	Machine string
	Version string // the kakapo build stamp
	// Zone is the clock the "As of" line is written on: the one the screen shows, kakapo's own. The
	// caller passes it, so nothing here reads the machine's clock. Nil writes UTC.
	Zone *time.Location
}

// handoverOwners says who a block is for, in the "What to do" line.
var handoverOwners = map[string]string{
	OwnerUs:       "ours",
	OwnerClientIT: "the infrastructure team",
	OwnerVendor:   "the vendor",
}

// FindingHandover is one finding as a hand-over block: a blank line between sections, a section whose
// field is empty left out. "None" (no window, no effort) says nothing, so it is left out of the "What
// to do" line, as on the card. asOf is when the finding was read; the zero time leaves the line out.
func FindingHandover(f Finding, p HandoverPlace, asOf time.Time) string {
	head := f.Title + " (" + f.CheckID + ", " + string(f.Severity) + ")"
	if object := HandoverObject(f.Object, p.Server, p.Database); object != "" {
		head += ": " + object
	}
	if where := joinFilled(" / ", p.Server, p.Database); where != "" {
		head += " on " + where
	}
	if !asOf.IsZero() {
		head += "\nAs of " + handoverTime(asOf, p.Zone)
	}

	owner := handoverOwners[f.Owner]
	if owner == "" {
		owner = f.Owner
	}
	meta := []string{}
	for _, v := range []string{owner, f.When, f.Effort} {
		if v != "" && v != "None" {
			meta = append(meta, v)
		}
	}
	do := "What to do"
	if f.OnServerMachine() {
		do += " " + MachineWords(p.Machine)
	}
	if len(meta) > 0 {
		do += " (" + strings.Join(meta, "; ") + ")"
	}

	version := ""
	if p.Version != "" {
		version = "From kakapo build " + p.Version
	}
	return joinFilled("\n\n",
		head,
		handoverSection("What was found", f.Finding),
		handoverSection("Why it matters", f.Why),
		handoverSection(do, f.DoThis),
		handoverSection("Then check", f.ThenCheck),
		handoverSection("Evidence", f.Evidence),
		version,
	)
}

// HandoverObject is what the finding is about (the table, file, column or job: Finding.Object), or ""
// when it only repeats the database or the server the block already names. Without it "a heap with no
// index, 409 MB" leaves the reader asking which table. The finding card on screen follows the same rule
// (web/src/lib/handover.ts, findingObject); the two are pinned with the same cases.
func HandoverObject(object, server, database string) string {
	o := strings.TrimSpace(object)
	bare := func(s string) string {
		s = strings.TrimSpace(s)
		if len(s) >= 2 && strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
			s = s[1 : len(s)-1]
		}
		return strings.ToLower(s)
	}
	if o == "" || bare(o) == bare(database) || bare(o) == bare(server) {
		return ""
	}
	return o
}

// MachineWords says where a step that needs hands on the server is done: "on the SQL Server machine,
// SQL01". The finding card's label on screen says the same (web/src/lib/handover.ts, machineWords).
func MachineWords(machine string) string {
	if machine == "" {
		return "on the SQL Server machine"
	}
	return "on the SQL Server machine, " + machine
}

// handoverTime writes when a finding was read as a date, a time and the clock they are on: "2026-12-10
// 09:21 (UTC+2)". A pasted block is read later and elsewhere, so it does not say "09:21" or "yesterday".
func handoverTime(t time.Time, zone *time.Location) string {
	if zone == nil {
		zone = time.UTC
	}
	t = t.In(zone)
	_, seconds := t.Zone()
	return sqlTime(t) + " (" + utcOffsetText(seconds/60) + ")"
}

func handoverSection(label, text string) string {
	body := strings.TrimSpace(text)
	if body == "" {
		return ""
	}
	return label + "\n" + body
}

// joinFilled joins the parts that are not empty.
func joinFilled(sep string, parts ...string) string {
	filled := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			filled = append(filled, part)
		}
	}
	return strings.Join(filled, sep)
}

// withHandover returns the findings with their hand-over text written, as copies: the findings a read
// stored, or took from the case file, are left as they are. A text already there is written again, so
// one read back from the case file never shows an older place or time.
func withHandover(findings []Finding, p HandoverPlace, asOf time.Time) []Finding {
	if findings == nil {
		return nil
	}
	out := make([]Finding, len(findings))
	for i, f := range findings {
		f.Handover = FindingHandover(f, p, asOf)
		out[i] = f
	}
	return out
}

// WithHandover returns the card's answer with the hand-over text of every finding it carries: the
// list's as of the card's read, and each stored report's as of when that report was read. The service
// calls it on what it sends, after the read was stored, so no hand-over text is kept in the case file.
func (d CardDetail) WithHandover(p HandoverPlace) CardDetail {
	asOf := time.Time{}
	if d.Card.AsOf != nil {
		asOf = *d.Card.AsOf
	}
	d.Findings = withHandover(d.Findings, p, asOf)
	if d.Deadlocks != nil {
		r := d.Deadlocks.WithHandover(p)
		d.Deadlocks = &r
	}
	if d.Blocking != nil {
		h := d.Blocking.WithHandover(p)
		d.Blocking = &h
	}
	if d.CheckdbRoom != nil {
		r := d.CheckdbRoom.WithHandover(p)
		d.CheckdbRoom = &r
	}
	return d
}

// WithHandover returns the deadlock report with the hand-over text of its findings, as of its read.
func (r DeadlockReport) WithHandover(p HandoverPlace) DeadlockReport {
	r.Findings = withHandover(r.Findings, p, r.CapturedAt)
	return r
}

// WithHandover returns the blocking history with the hand-over text of its findings, as of its read.
func (h BlockingHistory) WithHandover(p HandoverPlace) BlockingHistory {
	h.Findings = withHandover(h.Findings, p, h.CapturedAt)
	return h
}

// WithHandover returns the CHECKDB room result with the hand-over text of its finding, as of its run.
func (r CheckdbRoom) WithHandover(p HandoverPlace) CheckdbRoom {
	r.Finding.Handover = FindingHandover(r.Finding, p, r.CapturedAt)
	return r
}
