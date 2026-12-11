package service

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"sqlmonitor/internal/ai"
	"sqlmonitor/internal/domain"
)

// What the agent's first request to Anthropic carries is pinned here, whole: the system prompt, the
// list of kakapo's checks and of the skills with its cache marker, every tool with its strict schema
// and the scopes this ask may save into, the model, the effort and the fallback. No live call has proven the request yet, so
// the stand-in is the only witness: a change to how tools are wired must leave this file's golden
// copy as it is, and a change that means to alter the request updates it on purpose
// (KAKAPO_UPDATE_GOLDEN=1).
func TestAgentRequestIsPinned(t *testing.T) {
	pinnedRequest(t, "agent_request.json", ai.Page{})
}

// The same ask sent with a page: the request differs from the one above in the user's turn, which
// carries the page between its marks before the question, and in what a page can reach
// (conversation.go): no save_skill, the context's words that the agent cannot save from here, and
// read_history in its place. Nothing of the page is in the system blocks.
func TestAgentRequestWithAPageIsPinned(t *testing.T) {
	pinnedRequest(t, "agent_request_page.json", ai.Page{
		Title: "Blocking",
		Text:  "Blocking chain on SQL01 (database Sales)\n\nSession 64 has blocked 2 sessions for 6 minutes.\n\nAs of 2026-12-10 09:21 (UTC+2)",
	})
}

func pinnedRequest(t *testing.T, name string, page ai.Page) {
	t.Helper()
	pinnedRequestAt(t, name, ai.AccessStrict, page)
}

// pinnedRequestAt is pinnedRequest on a server set to level.
func pinnedRequestAt(t *testing.T, name string, level ai.Access, page ai.Page) {
	t.Helper()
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
	if level != ai.AccessStrict {
		if _, err := svc.SetAIAccess(ctx, srv.ID, string(level)); err != nil {
			t.Fatal(err)
		}
	}
	fake.replies = []string{message("end_turn", text("Yes."))}
	if _, err := svc.AskAgent(ctx, "Is blocking at 18:30 on month end a problem?", srv.ID, "Sales", page); err != nil {
		t.Fatal(err)
	}

	var got any
	if err := json.Unmarshal([]byte(fake.bodies[0]), &got); err != nil {
		t.Fatal(err)
	}
	golden := filepath.Join("testdata", name)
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
