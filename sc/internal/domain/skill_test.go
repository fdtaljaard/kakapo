package domain

import (
	"strings"
	"testing"
)

const sampleSkill = `---
name: month-end-load
description: When the sales database is slow at month end, and what is normal for it then.
---
The invoicing batch runs on the last working day of the month, 18:00 to 23:00.
Blocking between 18:00 and 19:00 is expected.
`

func TestParseSkill(t *testing.T) {
	k, err := ParseSkill(sampleSkill)
	if err != nil {
		t.Fatal(err)
	}
	if k.Name != "month-end-load" || !strings.HasPrefix(k.Description, "When the sales database") ||
		!strings.HasPrefix(k.Body, "The invoicing batch") || k.Extra != "" {
		t.Errorf("parsed %+v", k)
	}

	// Windows line endings, a byte order mark, a quoted name, a folded description and an extra field.
	text := "\ufeff---\r\nname: \"index-habits\"\r\ndescription: >\r\n  How the user likes\r\n  index work done.\r\nlicense: MIT\r\n---\r\nReorganise, never rebuild offline.\r\n"
	k, err = ParseSkill(text)
	if err != nil {
		t.Fatal(err)
	}
	if k.Name != "index-habits" || k.Description != "How the user likes index work done." || k.Extra != "license: MIT" {
		t.Errorf("parsed %+v", k)
	}
	// Written back, it parses to the same skill.
	again, err := ParseSkill(SkillText(k))
	if err != nil || again.Name != k.Name || again.Description != k.Description || again.Body != k.Body || again.Extra != k.Extra {
		t.Errorf("round trip: %+v, %v", again, err)
	}
}

func TestParseSkillRefuses(t *testing.T) {
	cases := map[string]string{
		"no header":      "just some text",
		"open header":    "---\nname: a\ndescription: b\n",
		"no name":        "---\ndescription: b\n---\nbody",
		"bad name":       "---\nname: Month End\ndescription: b\n---\nbody",
		"no description": "---\nname: a\n---\nbody",
		"no body":        "---\nname: a\ndescription: b\n---\n   \n",
		"long name":      "---\nname: " + strings.Repeat("a", 65) + "\ndescription: b\n---\nbody",
	}
	for what, text := range cases {
		if _, err := ParseSkill(text); err == nil {
			t.Errorf("%s: want an error", what)
		}
	}
}

func TestSkillTextQuotesAwkwardDescriptions(t *testing.T) {
	k := Skill{Name: "a", Description: "Note: a colon, and \"quotes\"", Body: "x"}
	back, err := ParseSkill(SkillText(k))
	if err != nil || back.Description != k.Description {
		t.Errorf("got %q, %v", back.Description, err)
	}
}

func TestCheckSkillScope(t *testing.T) {
	ok := []struct {
		s  SkillScope
		id int64
		db string
	}{{SkillGlobal, 0, ""}, {SkillServer, 1, ""}, {SkillDatabase, 1, "Sales"}}
	for _, c := range ok {
		if err := CheckSkillScope(c.s, c.id, c.db); err != nil {
			t.Errorf("%v: %v", c, err)
		}
	}
	bad := []struct {
		s  SkillScope
		id int64
		db string
	}{{SkillGlobal, 1, ""}, {SkillServer, 0, ""}, {SkillServer, 1, "Sales"}, {SkillDatabase, 1, ""}, {"team", 0, ""}}
	for _, c := range bad {
		if err := CheckSkillScope(c.s, c.id, c.db); err == nil {
			t.Errorf("%v: want an error", c)
		}
	}
}

func TestSkillsInScope(t *testing.T) {
	all := []Skill{
		{ID: 1, Name: "habits", Scope: SkillGlobal},
		{ID: 2, Name: "window", Scope: SkillGlobal},
		{ID: 3, Name: "window", Scope: SkillServer, ServerID: 7},
		{ID: 4, Name: "role", Scope: SkillServer, ServerID: 8},
		{ID: 5, Name: "window", Scope: SkillDatabase, ServerID: 7, Database: "Sales"},
		{ID: 6, Name: "busy", Scope: SkillDatabase, ServerID: 7, Database: "Stock"},
	}
	ids := func(ks []Skill) []int64 {
		var out []int64
		for _, k := range ks {
			out = append(out, k.ID)
		}
		return out
	}
	cases := []struct {
		id   int64
		db   string
		want []int64
	}{
		{0, "", []int64{1, 2}},
		{7, "", []int64{1, 3}},       // the server's window wins over the global one
		{7, "sales", []int64{1, 5}},  // and the database's over both; names compare case-blind
		{7, "Stock", []int64{1, 3, 6}},
		{8, "", []int64{1, 2, 4}},
	}
	for _, c := range cases {
		got := ids(SkillsInScope(all, c.id, c.db))
		if len(got) != len(c.want) {
			t.Errorf("%d/%s: got %v, want %v", c.id, c.db, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%d/%s: got %v, want %v", c.id, c.db, got, c.want)
				break
			}
		}
	}
}

// What the agent is told about an ask: each of the three places a question can be about, and the
// skills by their scope in words. No server or database is ever named.
func TestSkillCatalogue(t *testing.T) {
	skills := []Skill{
		{Name: "how-we-work", Description: "House rules.", Scope: SkillGlobal},
		{Name: "the-cluster", Description: "About this instance.", Scope: SkillServer, ServerID: 7},
		{Name: "month-end-load", Description: "When month end runs.", Scope: SkillDatabase, ServerID: 7, Database: "Sales"},
	}
	got := SkillCatalogue(skills, true, true)
	want := "The question is about one database on one SQL Server instance (\"this database\", \"this server\").\n\n" +
		"Skills you can read:\n" +
		"- how-we-work (global): House rules.\n" +
		"- the-cluster (this server): About this instance.\n" +
		"- month-end-load (this database): When month end runs.\n"
	if got != want {
		t.Errorf("a database ask:\n%s\nwant:\n%s", got, want)
	}
	if strings.Contains(got, "Sales") || strings.Contains(got, "7") {
		t.Errorf("the catalogue names the place: %s", got)
	}
	if got := SkillCatalogue(skills[:2], true, false); !strings.HasPrefix(got, "The question is about one SQL Server instance (\"this server\"), no particular database.\n\nSkills you can read:\n- how-we-work (global)") {
		t.Errorf("a server ask: %s", got)
	}
	if got, want := SkillCatalogue(nil, false, false), "The question is about no particular server: only global skills apply, and you may save only global skills.\n\nSkills you can read:\n(none yet)\n"; got != want {
		t.Errorf("an ask about no server: %q", got)
	}
}

func TestSkillScopesFor(t *testing.T) {
	for _, c := range []struct {
		onServer, onDatabase bool
		want                 string
	}{
		{false, false, "global"},
		{true, false, "global,server"},
		{true, true, "global,server,database"},
	} {
		if got := strings.Join(SkillScopesFor(c.onServer, c.onDatabase), ","); got != c.want {
			t.Errorf("SkillScopesFor(%v, %v) = %s, want %s", c.onServer, c.onDatabase, got, c.want)
		}
	}
}
