package domain

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every check says what it holds a server to, why that matters and what it rests on (SCOPE rule 2: every
// recommendation rests on a fact and a source). A source is one of three kinds; Microsoft's documentation
// is cited by the address of the page that was read, and kakapo's own rule or number says its reasoning.
func TestEveryCheckHasItsKnowledge(t *testing.T) {
	for _, c := range Checks {
		if c.Rule == "" || c.Why == "" {
			t.Errorf("%s: no rule or no why", c.ID)
		}
		if len(c.Sources) == 0 {
			t.Errorf("%s: no source", c.ID)
		}
		for _, s := range c.Sources {
			switch s.Kind {
			case SourceMicrosoft:
				if !strings.HasPrefix(s.URL, "https://learn.microsoft.com/") || s.Note == "" || !strings.HasPrefix(s.Title, "Microsoft Learn: ") {
					t.Errorf("%s: a Microsoft source needs the page's address and what was taken: %+v", c.ID, s)
				}
			case SourcePractitioner:
				if s.Title == "" || s.Note == "" {
					t.Errorf("%s: a published source needs its title and what was taken: %+v", c.ID, s)
				}
			case SourceOurs:
				if len(s.Note) < 30 {
					t.Errorf("%s: kakapo's own rule needs its reasoning in a sentence: %+v", c.ID, s)
				}
			default:
				t.Errorf("%s: unknown kind of source %q", c.ID, s.Kind)
			}
		}
		// A check kakapo alone decided cannot stand on that alone unless nothing else was read: say so
		// by having at least one source that is not empty words.
		for _, text := range []string{c.Rule, c.Why} {
			if strings.Contains(text, "%!") {
				t.Errorf("%s: a number did not print in %q", c.ID, text)
			}
		}
	}
}

// The record as text carries every part, and a source's address when it has one.
func TestCheckText(t *testing.T) {
	c := Check{ID: "XXX01", Card: CardBackups, Title: "A title", Question: "A question?", Owner: OwnerUs, ThenCheck: "Look again.",
		Rule: "The rule.", Why: "The why.",
		Sources: []Source{learn("A page", "https://learn.microsoft.com/x", "what was taken"), ours("Because it is so, in a full sentence.")}}
	want := "XXX01: A title\n" +
		"Card: Backups and data safety. Acted on by: Us.\n" +
		"Question: A question?\n" +
		"Rule: The rule.\n" +
		"Why it matters: The why.\n" +
		"Then check: Look again.\n" +
		"Based on:\n" +
		"- Microsoft Learn: A page: what was taken (https://learn.microsoft.com/x)\n" +
		"- kakapo: Because it is so, in a full sentence.\n"
	if got := c.Text(); got != want {
		t.Errorf("text:\n%s\nwant:\n%s", got, want)
	}
	if got := mustCheck("BAK04").Text(); !strings.Contains(got, "suspect_pages") || !strings.Contains(got, "Based on:") {
		t.Errorf("a real record as text:\n%s", got)
	}
}

// A builder that names a check the catalogue does not have stops at once (mustCheck). This reads the
// package's own source and holds every check id written in it against the catalogue, so a mistyped id
// is found here, not on a client's server.
func TestCheckIDsInTheCodeAreInTheCatalogue(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	id := regexp.MustCompile(`"([A-Z]{3}[0-9]{2})"`)
	// The index guards (index_fix.go) label a warning with the triage's own check for it. kakapo does not
	// run these as checks of a card, so they have no record; they are labels only, never a builder's id.
	triageOnly := map[string]bool{"IDX02": true, "IDX08": true, "IDX09": true}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(src), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue
			}
			for _, m := range id.FindAllStringSubmatch(line, -1) {
				if _, ok := CheckByID(m[1]); !ok && !triageOnly[m[1]] {
					t.Errorf("%s names %s, which is not in the catalogue", name, m[1])
				}
			}
		}
	}
}

// A finding takes its why from the record only when the builder says so: one that gives no why stays
// without one (INS01's instance summary), and one that gives its own keeps it.
func TestFindingWhyFromTheRecord(t *testing.T) {
	b := newFindingBuild(CardBackups)
	rec := b.add("BAK04", 1, "None", EffortNone, "x", "f", fromRecord, "d", "e", "")
	if rec.Why != mustCheck("BAK04").Why || rec.Why == "" {
		t.Errorf("from the record: %q", rec.Why)
	}
	if x := b.add("BAK04", 1, "None", EffortNone, "x", "f", "", "d", "e", ""); x.Why != "" {
		t.Errorf("no why given: %q", x.Why)
	}
	if x := b.add("BAK04", 1, "None", EffortNone, "x", "f", "its own", "d", "e", ""); x.Why != "its own" {
		t.Errorf("its own why: %q", x.Why)
	}
}

// fromRecord is a marker, not a text: it may only stand as the bare "why" argument of an add call, where the
// builder swaps it for the record's. Anywhere else (joined to a text, kept in a variable) it would reach
// the screen.
func TestFromRecordIsOnlyAnArgument(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	use := regexp.MustCompile(`\bfromRecord\b`)
	arg := regexp.MustCompile(`(^|[,(] ?)fromRecord,`)
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") || name == "finding.go" {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			line = strings.TrimSpace(line)
			if n := len(use.FindAllString(line, -1)); n != len(arg.FindAllString(line, -1)) {
				t.Errorf("%s:%d uses fromRecord as something other than an argument: %s", name, i+1, line)
			}
		}
	}
}

// mustCheck stops on an id the catalogue does not have.
func TestMustCheckStopsOnAnUnknownID(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("an unknown check id did not stop the builder")
		}
	}()
	b := newFindingBuild(CardBackups)
	b.add("NOP99", 1, "Online", EffortQuickWin, "x", "f", fromRecord, "d", "e", "")
}

// The catalogue's order and its words are pinned (testdata/check_catalogue.json). The order is the order
// of the checks list on every card and is part of what a stored card read is compared by
// (CardReadFingerprint): a reorder would store every card once more. A title, question, owner or "then
// check" shows on the cards, so changing one is a change of wording, made on purpose:
// KAKAPO_UPDATE_GOLDEN=1 rewrites the file.
func TestCheckCatalogueIsPinned(t *testing.T) {
	type pinned struct {
		ID, Card, Title, Question, Owner, ThenCheck string
	}
	got := []pinned{}
	for _, c := range Checks {
		got = append(got, pinned{c.ID, string(c.Card), c.Title, c.Question, c.Owner, c.ThenCheck})
	}
	now, _ := json.MarshalIndent(got, "", "  ")
	now = append(now, '\n')
	golden := filepath.Join("testdata", "check_catalogue.json")
	if os.Getenv("KAKAPO_UPDATE_GOLDEN") == "1" {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, now, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s", golden)
		return
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (run once with KAKAPO_UPDATE_GOLDEN=1)", err)
	}
	if string(want) != string(now) {
		t.Errorf("the check catalogue changed (order, or a title, question, owner or then-check). It is now:\n%s", now)
	}
}

// The row versioning decision shows its sources by title, and they are the record's: these four, as the
// row has always shown them.
func TestRowVersioningSourcesAreTheRecords(t *testing.T) {
	want := []string{
		"Microsoft Learn: Transaction locking and row versioning guide",
		"Microsoft Learn: Accelerated database recovery",
		"Microsoft Learn: sys.dm_tran_version_store_space_usage, sys.dm_tran_persistent_version_store_stats",
		"DarlingData sp_HumanEventsBlockViewer (MIT): You Might Need RCSI",
	}
	got := BuildRowVersioningDecision(RowVersioningInputs{}).Sources
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("sources %q", got)
	}
}

// The list an AI picks a check from holds every check of the catalogue once, by id and title, and each
// card's title once. What it is handed for an id is the record's own text, with the fixes kakapo offers.
func TestCheckListAndKnowledge(t *testing.T) {
	list := CheckList()
	for _, c := range Checks {
		line := "- " + c.ID + ": " + c.Title + "\n"
		if n := strings.Count(list, line); n != 1 {
			t.Errorf("the list holds %q %d times, want once", strings.TrimSpace(line), n)
		}
	}
	if got, want := strings.Count(list, "\n- "), len(Checks); got != want {
		t.Errorf("the list has %d lines for %d checks", got, want)
	}
	for _, title := range []string{"Backups and data safety:", "Setup and configuration:", "Decisions:"} {
		if strings.Count(list, title+"\n") != 1 {
			t.Errorf("the list does not name the card %q once", title)
		}
	}

	c, record, ok := CheckKnowledge(" ins02 ")
	if !ok || c.ID != "INS02" || !strings.HasPrefix(record, c.Text()) {
		t.Fatalf("INS02 in any case: %v %q", ok, record)
	}
	if !strings.Contains(record, "Fixes kakapo offers from a finding of this check (a person previews and applies them):\n- Max server memory (max server memory (MB), server)\n") {
		t.Errorf("the record does not list its fix: %s", record)
	}
	if got := CheckName(c); got != "Max server memory is configured (Setup and configuration)" {
		t.Errorf("CheckName: %q", got)
	}
	// A check with no fix has no fixes line; an id that is not a check has no record.
	if _, record, _ := CheckKnowledge("BAK05"); strings.Contains(record, "Fixes kakapo offers") {
		t.Errorf("BAK05 lists a fix: %s", record)
	}
	if _, _, ok := CheckKnowledge("XYZ99"); ok {
		t.Error("XYZ99 is not a check")
	}
}
