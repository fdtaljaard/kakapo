package service

import (
	"context"
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"

	"sqlmonitor/internal/domain"
)

// SCOPE.md, rule 3: the AI never applies anything itself. These tests are how that is kept
// (docs/architecture-review-2026-12-09.md, sections 5.2 and 10).
//
// A tool can only do what it can reach, and the tools are built from AgentReach, never from the
// Service. So the rule comes down to two lists, each checked against the code: what every method of
// AgentReach changes, and what every tool changes. A new method or a new tool fails here until its
// line is written, and the person writing it reads this first:
//
//   - A tool may read: the case file, the page the user is on, and later SQL Server, read-only.
//   - A tool may write to kakapo's own case file (a skill, a log row).
//   - A tool may draft a change that a person then previews and applies with their own click.
//   - No tool, and no method of AgentReach, runs a fix or sends SQL Server a statement that changes
//     it. Not behind an option, not "only when safe", not for a fix that seems harmless.

// What each method of AgentReach changes.
var agentReachChanges = map[string]string{
	"Skills":         "nothing: reads skills from the case file",
	"SaveAgentSkill": "the case file: writes one skill version, marked as the agent's",
}

// What each of the agent's tools changes.
var agentToolChanges = map[string]string{
	"read_skill": "nothing: reads a skill already loaded for this ask",
	"save_skill": "the case file: one skill version, through SaveAgentSkill",
}

func TestAgentReachCannotApplyAFix(t *testing.T) {
	reach := reflect.TypeOf((*AgentReach)(nil)).Elem()
	names := []string{}
	for i := 0; i < reach.NumMethod(); i++ {
		name := reach.Method(i).Name
		names = append(names, name)
		if agentReachChanges[name] == "" {
			t.Errorf("AgentReach.%s is new: write in agentReachChanges what it changes. It may never change a SQL Server (SCOPE rule 3).", name)
		}
	}
	if len(names) != len(agentReachChanges) {
		t.Errorf("agentReachChanges lists %d methods, AgentReach has %v", len(agentReachChanges), names)
	}
	// The Service's ways to change a server are not part of what the tools are handed.
	svc := reflect.TypeOf(&Service{})
	for _, apply := range []string{"ApplyPreviewedFix", "ApplyFixWithOptions", "ApplyFix", "ApplyQueryStoreFix"} {
		if _, ok := svc.MethodByName(apply); !ok {
			t.Errorf("Service.%s is gone or renamed: name the way a fix is applied now, so this test still guards it", apply)
		}
		if _, ok := reach.MethodByName(apply); ok {
			t.Errorf("AgentReach has %s", apply)
		}
	}
	// And the tools are built from AgentReach, not from the Service.
	build := reflect.TypeOf(agentTools)
	for i := 0; i < build.NumIn(); i++ {
		if in := build.In(i); in == svc || in == reflect.TypeOf(Service{}) {
			t.Errorf("agentTools takes the Service itself (argument %d): it must take AgentReach", i+1)
		}
	}
	if build.In(0) != reach {
		t.Errorf("agentTools' first argument is %v, want AgentReach", build.In(0))
	}
}

// recordingReach stands in for the Service: it notes every call the tools make.
type recordingReach struct{ calls []string }

func (r *recordingReach) Skills(context.Context, int64, string) ([]domain.Skill, error) {
	r.calls = append(r.calls, "Skills")
	return nil, nil
}

func (r *recordingReach) SaveAgentSkill(_ context.Context, serverID int64, database string, d domain.SkillDraft) (domain.Skill, error) {
	r.calls = append(r.calls, "SaveAgentSkill")
	return domain.Skill{Name: d.Name, Scope: d.Scope, ServerID: serverID, Database: database, Version: 1}, nil
}

// Every tool the agent has, in the widest ask there is (a database on a server), is run once: each is
// on the list, and all they reach of kakapo is what the list says.
func TestNoAgentToolAppliesAFix(t *testing.T) {
	reach := &recordingReach{}
	use := &agentUse{}
	skills := []domain.Skill{{Name: "month-end-load", Description: "When month end runs.", Body: "The batch starts at 18:00.", Scope: domain.SkillDatabase, ServerID: 1, Database: "Sales"}}
	tools := agentTools(reach, 1, "Sales", skills, use)

	inputs := map[string]string{
		"read_skill": `{"name":"month-end-load"}`,
		"save_skill": `{"name":"backup-window","description":"When backups may run.","scope":"database","body":"At 02:00.","note":"said so"}`,
	}
	names := []string{}
	for _, tool := range tools {
		names = append(names, tool.Name)
		if agentToolChanges[tool.Name] == "" {
			t.Errorf("the tool %s is new: write in agentToolChanges what it changes. No tool applies a fix (SCOPE rule 3).", tool.Name)
			continue
		}
		input, ok := inputs[tool.Name]
		if !ok {
			t.Errorf("the tool %s has no input here: add one, so it is run", tool.Name)
			continue
		}
		if !json.Valid([]byte(input)) {
			t.Fatalf("%s: the test's input is not JSON", tool.Name)
		}
		if _, err := tool.Run(context.Background(), json.RawMessage(input)); err != nil {
			t.Errorf("%s: %v", tool.Name, err)
		}
	}
	sort.Strings(names)
	if want := []string{"read_skill", "save_skill"}; !reflect.DeepEqual(names, want) {
		t.Errorf("the agent's tools are %v, the list says %v", names, want)
	}
	if want := []string{"SaveAgentSkill"}; !reflect.DeepEqual(reach.calls, want) {
		t.Errorf("the tools reached %v of kakapo, want %v", reach.calls, want)
	}
	if len(use.skillsRead) != 1 || len(use.skillsSaved) != 1 {
		t.Errorf("what the tools did was not noted: %+v", use)
	}
}

// What one ask's tools did is that ask's alone: two asks never share it.
func TestAgentUseIsPerAsk(t *testing.T) {
	reach := &recordingReach{}
	first, second := &agentUse{}, &agentUse{}
	skills := []domain.Skill{{Name: "a-skill", Description: "d", Body: "b", Scope: domain.SkillGlobal}}
	one := agentTools(reach, 0, "", skills, first)
	agentTools(reach, 0, "", skills, second)
	if _, err := one[0].Run(context.Background(), json.RawMessage(`{"name":"a-skill"}`)); err != nil {
		t.Fatal(err)
	}
	if len(first.skillsRead) != 1 || len(second.skillsRead) != 0 {
		t.Errorf("first %+v, second %+v", first, second)
	}
	// Asked about no server, the save tool offers only the global scope and refuses any other.
	if _, err := one[1].Run(context.Background(), json.RawMessage(`{"name":"x","description":"y","scope":"server","body":"z","note":"n"}`)); err == nil || !strings.Contains(err.Error(), "You cannot save into scope") {
		t.Errorf("a server skill from an ask about no server: %v", err)
	}
	if len(reach.calls) != 0 {
		t.Errorf("a refused save reached kakapo: %v", reach.calls)
	}
}

// What a tool says when it is used wrongly goes to the model word for word; these are those words.
func TestAgentToolRefusals(t *testing.T) {
	reach := &recordingReach{}
	tools := agentTools(reach, 1, "", nil, &agentUse{})
	read, save := tools[0], tools[1]
	for _, c := range []struct {
		tool  string
		input string
		want  string
	}{
		{"read_skill", `{"name":"nowhere"}`, `There is no skill named "nowhere". Use a name from the list.`},
		{"read_skill", `{"name":7}`, "The input was not valid: "},
		{"save_skill", `[]`, "The input was not valid: "},
		{"save_skill", `{"name":"x","description":"y","scope":"database","body":"z","note":"n"}`,
			`You cannot save into scope "database" for this question. Use one of: global, server.`},
	} {
		tool := read
		if c.tool == "save_skill" {
			tool = save
		}
		if _, err := tool.Run(context.Background(), json.RawMessage(c.input)); err == nil || !strings.HasPrefix(err.Error(), c.want) {
			t.Errorf("%s %s: got %v, want %q", c.tool, c.input, err, c.want)
		}
	}
	if len(reach.calls) != 0 {
		t.Errorf("a refused call reached kakapo: %v", reach.calls)
	}
}

// An ask about a database sees the global and the server's skills with the database's own, and the
// agent can read each of them.
func TestAgentSeesEveryScopeAbove(t *testing.T) {
	ctx := context.Background()
	svc, st, _, fake, _ := newAIService(t)
	srv, err := st.InsertServer(ctx, domain.ServerInput{Name: "A", Host: "a.invalid", Auth: domain.AuthWindows}, domain.ConnectionInfo{})
	if err != nil {
		t.Fatal(err)
	}
	upload := func(name string, scope domain.SkillScope, serverID int64, database string) {
		t.Helper()
		text := "---\nname: " + name + "\ndescription: About " + name + ".\n---\n\nThe text of " + name + ".\n"
		if _, err := svc.UploadSkill(ctx, text, scope, serverID, database); err != nil {
			t.Fatal(err)
		}
	}
	upload("house-rules", domain.SkillGlobal, 0, "")
	upload("the-instance", domain.SkillServer, srv.ID, "")
	upload("the-sales-db", domain.SkillDatabase, srv.ID, "Sales")
	upload("another-db", domain.SkillDatabase, srv.ID, "Stock")
	if _, err := svc.SaveAIKey(ctx, goodKey); err != nil {
		t.Fatal(err)
	}
	fake.replies = []string{
		message("tool_use", toolUse("tu_1", "read_skill", `{"name":"house-rules"}`), toolUse("tu_2", "read_skill", `{"name":"another-db"}`)),
		message("end_turn", text("Read.")),
	}
	res, err := svc.AskAgent(ctx, "What do you know?", srv.ID, "Sales")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"house-rules (global)", "the-instance (this server)", "the-sales-db (this database)"} {
		if !strings.Contains(fake.bodies[0], want) {
			t.Errorf("the first request does not list %s", want)
		}
	}
	if strings.Contains(fake.bodies[0], "another-db") {
		t.Errorf("a skill of another database is listed")
	}
	if !strings.Contains(fake.bodies[1], "The text of house-rules.") || !strings.Contains(fake.bodies[1], `There is no skill named \"another-db\"`) {
		t.Errorf("second request: %s", fake.bodies[1])
	}
	if len(res.SkillsRead) != 1 || res.SkillsRead[0] != "house-rules" || len(res.SkillsSaved) != 0 {
		t.Errorf("%+v", res)
	}
}
