package domain

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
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
	head := findingHead(f, p)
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

	return joinFilled("\n\n",
		head,
		handoverSection("What was found", f.Finding),
		handoverSection("Why it matters", f.Why),
		handoverSection(do, f.DoThis),
		handoverSection("Then check", f.ThenCheck),
		handoverSection("Evidence", f.Evidence),
		handoverBuild(p.Version),
	)
}

// findingHead is the first line of a finding's block: its title, check, severity, object and place.
func findingHead(f Finding, p HandoverPlace) string {
	head := f.Title + " (" + f.CheckID + ", " + string(f.Severity) + ")"
	if object := HandoverObject(f.Object, p.Server, p.Database); object != "" {
		head += ": " + object
	}
	if where := joinFilled(" / ", p.Server, p.Database); where != "" {
		head += " on " + where
	}
	return head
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
// list's as of the card's read, and each stored report's as of when that report was read; and the
// maintenance plan's, as of the card's read. The service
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
	if d.MaintenancePlan != nil {
		plan := *d.MaintenancePlan
		plan.Handover = PlanHandover(plan, p, asOf)
		d.MaintenancePlan = &plan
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

// The build line a Copy text ends with: "From kakapo build ...", or "" when the build is not known.
func handoverBuild(version string) string {
	if version == "" {
		return ""
	}
	return "From kakapo build " + version
}

// WithBuildLine is a page's Copy text with the build line under it. The query and tuning pages' texts
// say where and when themselves; the service adds the line as the answer leaves.
func WithBuildLine(text, version string) string {
	return joinFilled("\n\n", text, handoverBuild(version))
}

// WithHandover returns the tree with what its Copy text ends with: when it was read, on kakapo's clock,
// and the build. The chains the page saw while it watched are the page's own (it polls; kakapo keeps
// none), so the page adds those under this text.
func (t BlockingTree) WithHandover(p HandoverPlace) BlockingTree {
	asOf := ""
	if !t.CapturedAt.IsZero() {
		asOf = "As of " + handoverTime(t.CapturedAt, p.Zone)
	}
	t.Handover = joinFilled("\n\n", t.Handover, joinFilled("\n", asOf, handoverBuild(p.Version)))
	return t
}

// DecisionHandover is a decision's row as a hand-over block (docs/phase5m-contract.md, section 1): the
// verdict and its sentence, what kakapo found, what to do first, what it costs, the record and the
// sources. asOf is when the page read it; the zero time leaves the line out.
func DecisionHandover(d Decision, p HandoverPlace, asOf time.Time) string {
	head := d.Title + " (" + d.CheckID + "): " + d.Tag
	if where := joinFilled(" / ", p.Server, p.Database); where != "" {
		head += " on " + where
	}
	if !asOf.IsZero() {
		head += "\nAs of " + handoverTime(asOf, p.Zone)
	}
	lines := func(ls []DecisionLine) string {
		out := make([]string, 0, len(ls))
		for _, l := range ls {
			line := "- " + l.Label + ": " + l.Text
			if l.Window != "" {
				line += " (" + l.Window + ")"
			}
			out = append(out, line)
		}
		return strings.Join(out, "\n")
	}
	first := make([]string, 0, len(d.DoFirst))
	for _, s := range d.DoFirst {
		first = append(first, "- "+s.Text)
	}
	record := d.RecordLine
	if record != "" && d.ReviewDue {
		record += " (review due)"
	}
	return joinFilled("\n\n",
		head,
		handoverSection("Question", d.Question),
		handoverSection("Verdict", d.Sentence),
		handoverSection("What kakapo found", lines(d.Found)),
		handoverSection("Do first", strings.Join(first, "\n")),
		handoverSection("What it costs", joinFilled("\n", lines(d.Costs), d.NotMeasured, lines(d.Facts))),
		handoverSection("Decision", record),
		handoverSection("Then check", d.ThenCheck),
		handoverSection("Sources", strings.Join(d.Sources, "\n")),
		handoverBuild(p.Version),
	)
}

// RecordHandover is a record made after the page was read, as the part the row's Copy adds under the
// block it was given: the block still says what stood when it was read.
func RecordHandover(r DecisionRecord) string {
	return handoverSection("Decided since", r.Line)
}

// WithHandover returns the database page's answer with the hand-over text of every decision on it, as
// of the page's read. The service calls it as the answer leaves.
func (o Overview) WithHandover(p HandoverPlace) Overview {
	if o.Decisions != nil {
		out := make([]Decision, len(o.Decisions))
		for i, d := range o.Decisions {
			d.Handover = DecisionHandover(d, p, o.CheckedAt)
			out[i] = d
		}
		o.Decisions = out
	}
	o.Handover = overviewHandover(o, p)
	return o
}

// handoverDashes is the line between the blocks of a text that joins several
// (web/src/lib/handover.ts has the same line for "Copy all").
var handoverDashes = strings.Repeat("-", 40)

// overviewHandover is the database page as text: where and when, the database's state when it is
// not simply online, the red flags, each card's answer, the maintenance plan's state, and each
// decision's block. The page has no Copy button for it; it is what the page hands the assistant when
// the person asks about what is on screen. The decisions must carry their text already.
func overviewHandover(o Overview, p HandoverPlace) string {
	if len(o.Cards) == 0 {
		return ""
	}
	head := "Database " + o.Database.Name
	if p.Server != "" {
		head += " on " + p.Server
	}
	if !o.CheckedAt.IsZero() {
		head += "\nAs of " + handoverTime(o.CheckedAt, p.Zone)
	}
	state := ""
	switch {
	case o.Database.State != "" && o.Database.State != "ONLINE":
		state = "The database is " + o.Database.State + "."
	case o.Database.IsSecondaryReplica:
		state = "The database is a secondary replica here."
	case o.Database.ReadOnly:
		state = "The database is read-only."
	}
	flags := []string{}
	for _, f := range append(append([]RedFlag{}, o.RedFlags.Flags...), o.RedFlags.Rest...) {
		flags = append(flags, "- "+f.Sentence)
	}
	parts := []string{head, state, handoverSection("Needs attention now", strings.Join(flags, "\n"))}
	for _, c := range o.Cards {
		parts = append(parts, cardAnswer(c))
	}
	if o.MaintenancePlan != nil {
		parts = append(parts, handoverSection("Maintenance plan", o.MaintenancePlan.Text))
	}
	text := joinFilled("\n\n", parts...)
	for _, d := range o.Decisions {
		if d.Handover != "" {
			text += "\n\n" + handoverDashes + "\n\n" + d.Handover
		}
	}
	if len(o.Decisions) > 0 {
		return text // each decision's block ends with the build line
	}
	return joinFilled("\n\n", text, handoverBuild(p.Version))
}

// cardAnswer is a card's answer as the database page's text says it: its title and state, its
// question, its verdict and note, and its counts.
func cardAnswer(c Card) string {
	lines := []string{c.Title + ": " + c.StatusText, c.Question, c.Verdict, c.Note}
	if c.ToDo > 0 {
		// The counts as the card says them on screen (countsText in web/src/components/instance-card.tsx).
		counts := []string{fmt.Sprintf("%d to do", c.ToDo)}
		if c.ForClientIT > 0 {
			counts = append(counts, fmt.Sprintf("%d for the client's IT", c.ForClientIT))
		}
		if c.Fixable > 0 {
			counts = append(counts, fmt.Sprintf("%d can be applied from kakapo", c.Fixable))
		}
		lines = append(lines, strings.Join(counts, ", ")+".")
	}
	return joinFilled("\n", lines...)
}

// planRowWords are a plan piece's status in words, as the Maintenance plan row shows them
// (web/src/lib/plan-words.ts; the two are pinned with the same cases).
var planRowWords = map[string]string{
	PlanInPlace:   "in place",
	PlanOtherJob:  "in place (another job)",
	PlanNeverRan:  "not run yet",
	PlanMissing:   "missing",
	PlanDisabled:  "disabled",
	PlanFailing:   "failing",
	PlanNotNeeded: "not needed",
	PlanOptional:  "optional",
	PlanUnknown:   "not read",
	PlanOverdue:   "not run",
}

// PlanStatusWord is a plan piece's status in words; a status kakapo has no words for is given as it is.
func PlanStatusWord(status string) string {
	if w, ok := planRowWords[status]; ok {
		return w
	}
	return status
}

// PlanJobWords says the job behind a piece and its runs: "kakapo: Shop full backup, daily 22:00; last
// run 2026-11-03 22:00 (succeeded, 4 min); next 2026-11-04 22:00".
func PlanJobWords(p PlanPiece) string {
	job := p.Job
	if p.Schedule != "" {
		job += ", " + p.Schedule
	}
	parts := []string{job}
	if p.LastRun != "" {
		last := "last run " + p.LastRun
		if how := joinFilled(", ", p.LastOutcome, p.LastDuration); how != "" {
			last += " (" + how + ")"
		}
		parts = append(parts, last)
	} else {
		parts = append(parts, "not run yet")
	}
	if p.NextRun != "" {
		parts = append(parts, "next "+p.NextRun)
	}
	return strings.Join(parts, "; ")
}

// PlanHandover is the whole maintenance plan as a hand-over block for the client's IT: where and when
// it was read, the plan as a table (piece, status, what kakapo proposes, the job and its runs), why
// these times, and the sources, once for each kind of piece.
func PlanHandover(plan MaintenancePlan, p HandoverPlace, asOf time.Time) string {
	head := "Maintenance plan"
	if where := joinFilled(" / ", p.Server, p.Database); where != "" {
		head += " for " + where
	}
	if !asOf.IsZero() {
		head += "\nAs of " + handoverTime(asOf, p.Zone)
	}

	header := []string{"Piece", "Status", "Proposed", "Job, or why not"}
	rows := make([][]string, 0, len(plan.Pieces))
	for _, piece := range plan.Pieces {
		last := piece.Note
		if piece.Job != "" {
			last = PlanJobWords(piece)
		}
		rows = append(rows, []string{piece.Title, PlanStatusWord(piece.Status), piece.Cadence, last})
	}
	// The first three columns are padded to their widest cell, counted in characters, not bytes.
	widths := make([]int, 3)
	for i := range widths {
		widths[i] = utf8.RuneCountInString(header[i])
		for _, r := range rows {
			widths[i] = max(widths[i], utf8.RuneCountInString(r[i]))
		}
	}
	line := func(cells []string) string {
		out := make([]string, 0, 4)
		for i := range widths {
			out = append(out, cells[i]+strings.Repeat(" ", widths[i]-utf8.RuneCountInString(cells[i])))
		}
		return strings.TrimRight(strings.Join(append(out, cells[3]), " | "), " ")
	}
	rule := make([]string, 0, 4)
	for _, w := range widths {
		rule = append(rule, strings.Repeat("-", w))
	}
	rule = append(rule, strings.Repeat("-", utf8.RuneCountInString(header[3])))
	table := []string{line(header), strings.Join(rule, "-|-")}
	for _, r := range rows {
		table = append(table, line(r))
	}

	sources, seen := []string{}, map[string]bool{}
	for _, piece := range plan.Pieces {
		if seen[piece.ID] {
			continue
		}
		seen[piece.ID] = true
		sources = append(sources, "- "+piece.Title+" ("+piece.Cadence+"): "+piece.Source)
	}
	return joinFilled("\n\n",
		head,
		plan.Note,
		strings.Join(table, "\n"),
		handoverSection("Why these times", plan.Order),
		handoverSection("Sources", strings.Join(sources, "\n")),
		handoverBuild(p.Version),
	)
}
