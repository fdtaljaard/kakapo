package service

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"sqlmonitor/internal/domain"
)

// What the agent's first request to Anthropic carries is pinned here, whole: the system prompt, the
// list of skills with its cache marker, both tools with their strict schemas and the scopes this ask
// may save into, the model, the effort and the fallback. No live call has proven the request yet, so
// the stand-in is the only witness: a change to how tools are wired must leave this file's golden
// copy as it is, and a change that means to alter the request updates it on purpose
// (KAKAPO_UPDATE_GOLDEN=1).
func TestAgentRequestIsPinned(t *testing.T) {
	ctx := context.Background()
	svc, st, _, fake, _ := newAIService(t)
	srv, err := st.InsertServer(ctx, domain.ServerInput{Name: "A", Host: "a.invalid", Auth: domain.AuthWindows}, domain.ConnectionInfo{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UploadSkill(ctx, sampleUpload, domain.SkillDatabase, srv.ID, "Sales"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveAIKey(ctx, goodKey); err != nil {
		t.Fatal(err)
	}
	fake.replies = []string{message("end_turn", text("Yes."))}
	if _, err := svc.AskAgent(ctx, "Is blocking at 18:30 on month end a problem?", srv.ID, "Sales"); err != nil {
		t.Fatal(err)
	}

	var got any
	if err := json.Unmarshal([]byte(fake.bodies[0]), &got); err != nil {
		t.Fatal(err)
	}
	golden := filepath.Join("testdata", "agent_request.json")
	if os.Getenv("KAKAPO_UPDATE_GOLDEN") == "1" {
		b, _ := json.MarshalIndent(got, "", "  ")
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s", golden)
		return
	}
	b, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (run once with KAKAPO_UPDATE_GOLDEN=1)", err)
	}
	var want any
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		now, _ := json.MarshalIndent(got, "", "  ")
		t.Errorf("the agent's request changed. It was:\n%s\nIt is now:\n%s", b, now)
	}
}
