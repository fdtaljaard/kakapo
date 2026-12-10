package domain

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Severity is how bad a finding is, in the words of the HTML reports. The scan ranks 1..5.
type Severity string

const (
	SeverityCritical Severity = "Critical"
	SeverityHigh     Severity = "High"
	SeverityMedium   Severity = "Medium"
	SeverityLow      Severity = "Low"
	SeverityInfo     Severity = "Info"
)

// SeverityFromRank turns the scan's rank (1 most severe .. 5 information) into a Severity.
// A rank outside 1..5 is clamped.
func SeverityFromRank(rank int) Severity {
	switch {
	case rank <= 1:
		return SeverityCritical
	case rank == 2:
		return SeverityHigh
	case rank == 3:
		return SeverityMedium
	case rank == 4:
		return SeverityLow
	}
	return SeverityInfo
}

// Rank is the scan's rank of a severity: 1 for Critical .. 5 for Info.
func (s Severity) Rank() int {
	switch s {
	case SeverityCritical:
		return 1
	case SeverityHigh:
		return 2
	case SeverityMedium:
		return 3
	case SeverityLow:
		return 4
	}
	return 5
}

// Actionable says whether a finding of this severity needs someone to act: all but Info.
func (s Severity) Actionable() bool { return s.Rank() <= 4 }

// NeedsAttention: Critical, High or Medium. Low and Info are the smaller things a page may fold away.
func (s Severity) NeedsAttention() bool { return s.Rank() <= 3 }

// Owners.
const (
	OwnerUs       = "Us"
	OwnerClientIT = "Client IT"
	OwnerVendor   = "Vendor"
)

// When a change can be made.
const (
	WhenOnline      = "Online"
	WhenWindow      = "Window"
	WhenDecideFirst = "Decide first"
	WhenNone        = "None"
)

// WhenFromChangeType maps the scan's ChangeType to When: Online, Offline -> Window,
// Planned -> Decide first, None.
func WhenFromChangeType(changeType string) string {
	switch changeType {
	case "Online":
		return WhenOnline
	case "Offline":
		return WhenWindow
	case "Planned":
		return WhenDecideFirst
	}
	return WhenNone
}

// Efforts.
const (
	EffortQuickWin = "Quick win"
	EffortModerate = "Moderate"
	EffortProject  = "Project"
	EffortNone     = "None"
)

// Finding is one row of what a check found, with the same columns for every card and the same
// words as the HTML reports.
type Finding struct {
	CheckID   string   `json:"checkId"`
	Title     string   `json:"title"`
	Severity  Severity `json:"severity"`
	Owner     string   `json:"owner"`
	When      string   `json:"when"`
	Effort    string   `json:"effort"`
	Object    string   `json:"object"`
	Finding   string   `json:"finding"`
	Why       string   `json:"why"`
	DoThis    string   `json:"doThis"`
	ThenCheck string   `json:"thenCheck"`
	Evidence  string   `json:"evidence"`
	// FixID names the fix the app can apply for this finding (docs/phase3c-contract.md); "" when
	// there is none, and then it is left out of the JSON.
	FixID string `json:"fixId,omitempty"`
	// AltFixID is a second fix the app can apply for the same finding when there are two ways out (BAK02:
	// schedule log backups, or switch to SIMPLE); it is its own Apply next to FixID's. Left out when
	// there is none.
	AltFixID string `json:"altFixId,omitempty"`
	// Clock says which clock a Performance finding reads (docs/phase3e-contract.md): ClockNow,
	// ClockSinceRestart or ClockWindow; "" on the other cards, and then it is left out of the JSON.
	Clock string `json:"clock,omitempty"`
	// Handover is the finding as one plain-text block for whoever owns it: what Copy copies
	// (handover.go). The service writes it on the findings it sends, after the read was stored; a
	// stored finding has none, and it is no part of what makes a read a change (CardReadFingerprint).
	Handover string `json:"handover,omitempty"`
}

// serverMachineChecks are the checks whose "Do this" needs hands on the Windows machine SQL Server runs
// on (a Windows right, the power plan, a service, the disk), not a statement from anywhere.
var serverMachineChecks = map[string]bool{
	"INS07": true, "INS08": true, "INS12": true, "INS13": true, "MNT01": true, "STO01": true, "STO09": true,
}

// OnServerMachine says whether the finding's "Do this" is done on the SQL Server machine itself.
func (f Finding) OnServerMachine() bool { return serverMachineChecks[f.CheckID] }

// MarshalJSON adds onServerMachine, so the page can say which machine the step is done on.
func (f Finding) MarshalJSON() ([]byte, error) {
	type plain Finding
	return json.Marshal(struct {
		plain
		OnServerMachine bool `json:"onServerMachine,omitempty"`
	}{plain(f), f.OnServerMachine()})
}

// Clocks of a Performance finding: right now, since the last restart, or a window (the last 7 days).
const (
	ClockNow          = "now"
	ClockSinceRestart = "since-restart"
	ClockWindow       = "window"
)

// Check statuses.
const (
	CheckPassed  = "passed"
	CheckFinding = "finding"
	CheckSkipped = "skipped"
)

// CheckStatus says what became of one check behind a card.
type CheckStatus struct {
	CheckID string `json:"checkId"`
	Title   string `json:"title"`
	Status  string `json:"status"` // passed, finding, skipped
	Note    string `json:"note"`   // why skipped; "" otherwise
}

// CardDetail is one card with everything behind it.
type CardDetail struct {
	Card     Card          `json:"card"`
	Findings []Finding     `json:"findings"` // ranked
	Checks   []CheckStatus `json:"checks"`   // in catalogue order
	// CheckdbRoom is the last stored STO10 result: written for the Storage card (null when it was
	// never run), left out for every other card (see MarshalJSON).
	CheckdbRoom *CheckdbRoom `json:"checkdbRoom,omitempty"`
	// CheckdbRun is the last stored CHECKDB run from the app (checkdb-now, docs/phase4d-contract.md):
	// written for the Backups and Storage cards (null when none ran), left out for every other card
	// (see MarshalJSON).
	CheckdbRun *CheckdbRun `json:"checkdbRun,omitempty"`
	// Fixes are the fixes available on this card right now: written for the Setup and Upkeep
	// cards ([] when none), left out for every other card (see MarshalJSON).
	Fixes []Fix `json:"fixes,omitempty"`
	// Deadlocks is the last stored deadlock report (DLK01): written for the Performance card (null
	// when it was never run), left out for every other card (see MarshalJSON).
	Deadlocks *DeadlockReport `json:"deadlocks,omitempty"`
	// Blocking is the last stored blocking history (BLK01, docs/phase5d-contract.md): written for the
	// Performance card as blockingHistory (null when it was never read), left out for every other card
	// (see MarshalJSON).
	Blocking *BlockingHistory `json:"blockingHistory,omitempty"`
	// MaintenancePlan is the Upkeep card's Maintenance plan row (docs/phase5b-contract.md): every
	// piece of regular maintenance and where it stands; nil (left out) for every other card, and when
	// the Upkeep card itself could not be read (a plan whose jobs could not be read says so in it).
	MaintenancePlan *MaintenancePlan `json:"maintenancePlan,omitempty"`
	// Trend is the Performance card's "better or worse than usual" (docs/phase5k-contract.md): written
	// for the Performance card (null when it could not be built), left out for every other card.
	Trend *PerformanceTrend `json:"trend,omitempty"`
	// Drives is the Storage card's answer first (docs/phase5l-contract.md part 5): one bar per drive;
	// nil (left out) for every other card and when the volumes could not be read.
	Drives *StorageDrives `json:"drives,omitempty"`
	// ForeignKeys is the Design card's fold (docs/phase5n-contract.md, section 3): the keys that would
	// cost work if rows were deleted, and the window; nil (left out) for every other card and when the
	// foreign keys could not be read.
	ForeignKeys *DesignForeignKeys `json:"foreignKeys,omitempty"`
	// NoKeyTables is the Design card's fold of the smaller tables without a primary key
	// (docs/phase5s-contract.md, decision 2); nil (left out) for every other card and when they could not
	// be read.
	NoKeyTables *DesignNoKeyTables `json:"noKeyTables,omitempty"`
}

// Check is one check the app implements and what kakapo knows about it: which card it belongs to, its
// title, the question it answers, who acts on it, how to see that the action worked, the rule it holds
// a server to, why that matters and what the rule rests on (docs/architecture-review-2026-12-09.md,
// 5.5). The records are written per card in knowledge_<card>.go.
type Check struct {
	ID        string
	Card      CardID
	Title     string
	Question  string
	Owner     string
	ThenCheck string
	// Rule is what the check holds a server to and when it speaks up, in plain words. Where the builder
	// keeps a number as a constant the rule is built from it, so the two cannot drift apart.
	Rule string
	// Why is why it matters. It is the finding's "Why it matters" unless the builder says it another
	// way for the case it found (a variant, or a sentence with a measured number in it).
	Why string
	// Sources are what the rule rests on: at least one (SCOPE rule 2), and a test keeps it so.
	Sources []Source
}

// Source is one thing a check's rule rests on. Only what was read counts: a page of Microsoft's
// documentation that was opened, a published script or article the check was taken from, or kakapo's own
// reasoning, said in a sentence.
type Source struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
	// URL is given only for a page that was opened and read when the record was written.
	URL string `json:"url,omitempty"`
	// Note is what was taken from the source. For SourceOurs it is the reasoning, and it is required.
	Note string `json:"note,omitempty"`
}

// Kinds of source.
const (
	SourceMicrosoft    = "microsoft"    // Microsoft's documentation: the authority on what SQL Server does
	SourcePractitioner = "practitioner" // a published script or article of a named expert: practice and thresholds
	SourceOurs         = "ours"         // kakapo's own rule or number, with its reasoning in Note
)

// learn is a page of Microsoft's documentation that was opened and read, with what was taken from it.
func learn(title, url, taken string) Source {
	return Source{Kind: SourceMicrosoft, Title: "Microsoft Learn: " + title, URL: url, Note: taken}
}

// published is a published script or article of a named expert, with what was taken from it.
func published(title, taken string) Source {
	return Source{Kind: SourcePractitioner, Title: title, Note: taken}
}

// ours is kakapo's own rule or number, with the reasoning behind it.
func ours(reasoning string) Source {
	return Source{Kind: SourceOurs, Title: "kakapo", Note: reasoning}
}

// Checks is the catalogue of the checks the app implements, in catalogue order: the order of the checks
// list on every card. Titles come from the scan's catalogue, questions, owners and "then check" from
// Checks.csv. The order and those words are pinned by TestCheckCatalogueIsPinned.
var Checks = slices.Concat(backupsKnowledge, storageKnowledge, setupKnowledge, upkeepKnowledge,
	performanceKnowledge, designKnowledge, decisionsKnowledge)

// Text is the check's record as plain text: what it asks, the rule, why it matters, how to see it was
// dealt with, and what it rests on. It is the one rendering for anything that shows or hands on what
// kakapo knows about a check (Copy, a glossary, the AI's reference).
func (c Check) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s\n", c.ID, c.Title)
	if def, ok := FindCardDef(c.Card); ok {
		fmt.Fprintf(&b, "Card: %s. Acted on by: %s.\n", def.Title, c.Owner)
	} else {
		fmt.Fprintf(&b, "Acted on by: %s.\n", c.Owner)
	}
	fmt.Fprintf(&b, "Question: %s\n", c.Question)
	if c.Rule != "" {
		fmt.Fprintf(&b, "Rule: %s\n", c.Rule)
	}
	if c.Why != "" {
		fmt.Fprintf(&b, "Why it matters: %s\n", c.Why)
	}
	fmt.Fprintf(&b, "Then check: %s\n", c.ThenCheck)
	if len(c.Sources) > 0 {
		b.WriteString("Based on:\n")
		for _, s := range c.Sources {
			b.WriteString("- " + s.Text() + "\n")
		}
	}
	return b.String()
}

// Text is the source on one line: its title, what was taken from it, and its address when it has one.
func (s Source) Text() string {
	out := s.Title
	if s.Note != "" {
		out += ": " + s.Note
	}
	if s.URL != "" {
		out += " (" + s.URL + ")"
	}
	return out
}

// sourceTitles are the sources by their titles, as a row shows them.
func sourceTitles(sources []Source) []string {
	out := []string{}
	for _, s := range sources {
		out = append(out, s.Title)
	}
	return out
}

// CheckByID returns a check of the catalogue by its id.
func CheckByID(id string) (Check, bool) {
	for _, c := range Checks {
		if c.ID == id {
			return c, true
		}
	}
	return Check{}, false
}

// ChecksFor returns the checks behind one card, in catalogue order.
func ChecksFor(card CardID) []Check {
	out := []Check{}
	for _, c := range Checks {
		if c.Card == card {
			out = append(out, c)
		}
	}
	return out
}

// mustCheck is a check of the catalogue by its id. A builder that names a check the catalogue does not
// have is a mistake in the code, not something a server can cause: it stops at once, where a test sees it.
func mustCheck(id string) Check {
	c, ok := CheckByID(id)
	if !ok {
		panic("domain: no check " + id + " in the catalogue")
	}
	return c
}

// seeCheck names checks for the reader where a text points at them: by title and card, not by id, since
// the reader sees titles. The checks named together are on one card.
func seeCheck(ids ...string) string {
	titles := []string{}
	for _, id := range ids {
		titles = append(titles, `"`+mustCheck(id).Title+`"`)
	}
	out := strings.Join(titles, " and ")
	if def, ok := FindCardDef(mustCheck(ids[0]).Card); ok {
		out += " under " + def.Title
	}
	return out
}

// fromRecord, given as a finding's "why", takes the check's own Why from its record. It is not the empty
// text: a finding that gives no why (the instance summary) stays without one.
const fromRecord = "\x00why from the record"

// findingBuild is what every card's builder shares (docs/architecture-review-2026-12-09.md, 5.6): the
// findings so far, the checks that could not run with the note that says why, and what became of each
// check behind the card. A card's builder embeds it and adds its facts and its checks.
//
// Two cards read their checks list a little differently, as they always did: on Backups an Info finding
// marks its check as a finding too (anyFinding), and on Upkeep a check that found something to act on is
// a finding even when part of it could not run (findingFirst).
type findingBuild struct {
	card     CardID
	findings []Finding
	// notes is a check's note: why it was skipped, or (Performance) where it read from. skipped says
	// which notes are a skip.
	notes   map[string]string
	skipped map[string]bool

	anyFinding   bool
	findingFirst bool
}

func newFindingBuild(card CardID) findingBuild {
	return findingBuild{card: card, findings: []Finding{}, notes: map[string]string{}, skipped: map[string]bool{}}
}

// add adds a finding of a check, ranked 1 to 5 as the scan ranks and timed by the scan's change type.
// Its title, owner and "then check" come from the check's record, and so does its why when why is
// fromRecord. The finding is returned so a card can set what only it has (a clock, a second fix); the
// pointer holds until the next add.
func (b *findingBuild) add(id string, rank int, changeType, effort, object, finding, why, doThis, evidence, fixID string) *Finding {
	return b.addAs(id, SeverityFromRank(min(rank, 5)), WhenFromChangeType(changeType), effort, object, finding, why, doThis, evidence, fixID)
}

// addAs is add for a builder that judges the severity and the when itself.
func (b *findingBuild) addAs(id string, sev Severity, when, effort, object, finding, why, doThis, evidence, fixID string) *Finding {
	chk := mustCheck(id)
	if why == fromRecord {
		why = chk.Why
	}
	b.findings = append(b.findings, Finding{
		CheckID: id, Title: chk.Title, Severity: sev, Owner: chk.Owner, When: when, Effort: effort, Object: object,
		Finding: finding, Why: why, DoThis: doThis, ThenCheck: chk.ThenCheck, Evidence: evidence, FixID: fixID,
	})
	return &b.findings[len(b.findings)-1]
}

// find is the first finding of a check, as the findings stand.
func (b *findingBuild) find(id string) (Finding, bool) {
	for _, x := range b.findings {
		if x.CheckID == id {
			return x, true
		}
	}
	return Finding{}, false
}

// all are the findings of a check.
func (b *findingBuild) all(id string) []Finding {
	out := []Finding{}
	for _, x := range b.findings {
		if x.CheckID == id {
			out = append(out, x)
		}
	}
	return out
}

// actionable says whether any of the checks found something to act on.
func (b *findingBuild) actionable(ids ...string) bool {
	for _, x := range b.findings {
		for _, id := range ids {
			if x.CheckID == id && x.Severity.Actionable() {
				return true
			}
		}
	}
	return false
}

// skip marks checks as not run, with the note that says why. A check already skipped keeps its note.
func (b *findingBuild) skip(note string, ids ...string) {
	for _, id := range ids {
		if !b.skipped[id] {
			b.skipped[id], b.notes[id] = true, note
		}
	}
}

// skipNow marks one check as not run with this note, whatever it said before.
func (b *findingBuild) skipNow(id, note string) { b.skipped[id], b.notes[id] = true, note }

// skipAll marks every check of the card as not run: nothing could be read.
func (b *findingBuild) skipAll(note string) {
	for _, c := range ChecksFor(b.card) {
		b.skipNow(c.ID, note)
	}
}

// checks says what became of each check behind the card, in catalogue order: skipped with its note, a
// finding when it found something to act on, passed otherwise. A check's note is kept whatever its
// status. stored, when given, answers for a check whose result is a stored report (the room for CHECKDB,
// the deadlock report, the blocking history): it gets the status as it stands and says whether it took over.
func (b *findingBuild) checks(stored func(st CheckStatus) (CheckStatus, bool)) []CheckStatus {
	out := []CheckStatus{}
	for _, c := range ChecksFor(b.card) {
		st := CheckStatus{CheckID: c.ID, Title: c.Title, Status: CheckPassed, Note: b.notes[c.ID]}
		if stored != nil {
			if own, ok := stored(st); ok {
				out = append(out, own)
				continue
			}
		}
		found := b.actionable(c.ID)
		if b.anyFinding {
			_, found = b.find(c.ID)
		}
		switch {
		case b.skipped[c.ID] && !(b.findingFirst && found):
			st.Status = CheckSkipped
		case found:
			st.Status = CheckFinding
		}
		out = append(out, st)
	}
	return out
}

var effortOrder = map[string]int{EffortQuickWin: 0, EffortModerate: 1, EffortProject: 2, EffortNone: 3}
var whenOrder = map[string]int{WhenOnline: 0, WhenWindow: 1, WhenDecideFirst: 2, WhenNone: 3}

// RankFindings orders findings as every card shows them: severity, then effort (quick win
// first), then when (Online first), then check id.
func RankFindings(fs []Finding) {
	sort.SliceStable(fs, func(i, j int) bool {
		a, b := fs[i], fs[j]
		if a.Severity.Rank() != b.Severity.Rank() {
			return a.Severity.Rank() < b.Severity.Rank()
		}
		if effortOrder[a.Effort] != effortOrder[b.Effort] {
			return effortOrder[a.Effort] < effortOrder[b.Effort]
		}
		if whenOrder[a.When] != whenOrder[b.When] {
			return whenOrder[a.When] < whenOrder[b.When]
		}
		return a.CheckID < b.CheckID
	})
}
