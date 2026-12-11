package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"sqlmonitor/internal/ai"
	"sqlmonitor/internal/ai/aitest"
	"sqlmonitor/internal/cred"
	"sqlmonitor/internal/domain"
	"sqlmonitor/internal/store"
)

// Nothing here reaches Anthropic: every client points at a stand-in server (docs/phase5y-contract.md,
// "Done when").

const goodKey = "sk-ant-api03-test-key-0123456789-a1B2"

type fakeKeys map[string]string

func (f fakeKeys) SetKey(p, k string) error { f[p] = k; return nil }
func (f fakeKeys) DeleteKey(p string) error { delete(f, p); return nil }
func (f fakeKeys) Key(p string) (string, error) {
	if k, ok := f[p]; ok {
		return k, nil
	}
	return "", cred.ErrNoKey
}

// standIn is a stand-in for Anthropic's API: it accepts goodKey, answers the model check, and plays
// the scripted message replies in order, keeping every request body it was sent.
type standIn struct {
	mu      sync.Mutex
	replies []string
	bodies  []string
}

func (s *standIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Header.Get("X-Api-Key") != goodKey && r.Header.Get("Authorization") != "Bearer "+goodKey {
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`)
		return
	}
	switch {
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/models/"):
		id := strings.TrimPrefix(r.URL.Path, "/v1/models/")
		fmt.Fprintf(w, `{"id":%q,"type":"model","display_name":"x","created_at":"2026-01-01T00:00:00Z"}`, id)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/messages":
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.bodies = append(s.bodies, string(body))
		if len(s.replies) == 0 {
			w.WriteHeader(http.StatusInternalServerError)
			io.WriteString(w, `{"type":"error","error":{"type":"api_error","message":"no reply scripted"}}`)
			return
		}
		// kakapo asks for every reply as a stream.
		aitest.Stream(w, s.replies[0])
		s.replies = s.replies[1:]
	default:
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"type":"error","error":{"type":"not_found_error","message":"no such route"}}`)
	}
}

func message(stop string, content ...string) string {
	return fmt.Sprintf(`{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5","stop_reason":%q,
	  "content":[%s],"usage":{"input_tokens":100,"output_tokens":20}}`, stop, strings.Join(content, ","))
}

func toolUse(id, name, input string) string {
	return fmt.Sprintf(`{"type":"tool_use","id":%q,"name":%q,"input":%s}`, id, name, input)
}

func text(t string) string {
	b, _ := json.Marshal(t)
	return `{"type":"text","text":` + string(b) + `}`
}

// aiService is the service and the AI over one case file, as main builds them, so a test reads as it
// did when the AI's functions were the service's.
type aiService struct {
	*Service
	*AI
}

func newAIService(t *testing.T) (aiService, *store.Store, fakeKeys, *standIn, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.duckdb")
	st, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	fake := &standIn{}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	keys := fakeKeys{}
	svc := New(st, fakeCreds{}, "test")
	assistant := NewAI(st, keys, svc, svc, ai.Endpoint{BaseURL: srv.URL, NoRetries: true}) // the stand-in, never Anthropic
	return aiService{svc, assistant}, st, keys, fake, path
}

func TestAIKeyIsCheckedStoredAndNeverShown(t *testing.T) {
	ctx := context.Background()
	svc, st, keys, _, path := newAIService(t)

	s, err := svc.AISettings(ctx)
	if err != nil || s.HasKey || s.Model != "claude-opus-5-5" {
		t.Fatalf("before setup: %+v, %v", s, err)
	}
	var se *Error
	if _, err := svc.AITestMessage(ctx); !errors.As(err, &se) || se.Kind != KindConflict {
		t.Errorf("no key: want KindConflict, got %v", err)
	}

	// A key Anthropic does not accept changes nothing.
	if _, err := svc.SaveAIKey(ctx, "sk-ant-wrong-0000000000"); !errors.As(err, &se) || se.Kind != KindUnreachable ||
		!strings.Contains(err.Error(), "did not accept this API key") {
		t.Errorf("bad key: got %v", err)
	}
	if len(keys) != 0 {
		t.Errorf("a refused key was stored")
	}

	// A pasted key with a line break in it is cleaned, checked and stored.
	s, err = svc.SaveAIKey(ctx, " sk-ant-api03-test-key-\n0123456789-a1B2 ")
	if err != nil {
		t.Fatal(err)
	}
	if keys["anthropic"] != goodKey || !s.HasKey || s.KeyHint != "sk-ant-…a1B2" {
		t.Errorf("after save: %+v, stored %q", s, keys["anthropic"])
	}
	out, _ := json.Marshal(s)
	if strings.Contains(string(out), goodKey) || strings.Contains(string(out), "0123456789") {
		t.Errorf("the settings carry the key: %s", out)
	}

	// The model: an unknown one is refused; a known one is checked and saved.
	if _, err := svc.SetAIModel(ctx, "gpt-4"); !errors.As(err, &se) || se.Kind != KindInvalid {
		t.Errorf("unknown model: got %v", err)
	}
	if s, err = svc.SetAIModel(ctx, "claude-sonnet-5-5"); err != nil || s.Model != "claude-sonnet-5-5" {
		t.Errorf("model: %+v, %v", s, err)
	}

	// The key appears nowhere in the data file once it is closed.
	st.Close()
	for _, f := range []string{path, path + ".wal"} {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if bytes.Contains(raw, []byte("0123456789-a1B2")) {
			t.Errorf("%s holds the key", filepath.Base(f))
		}
	}
}

// The access level is each server's own: strict until a built level is chosen for that server, and
// raising one server raises no other. A level that is not built is refused and changes nothing; a saved
// value that is not a built level reads as strict; a question about no server is always strict.
func TestAIAccessLevel(t *testing.T) {
	ctx := context.Background()
	svc, st, _, _, _ := newAIService(t)
	var ids []int64
	for _, name := range []string{"A", "B"} {
		srv, err := st.InsertServer(ctx, domain.ServerInput{Name: name, Host: name + ".invalid", Auth: domain.AuthWindows}, domain.ConnectionInfo{})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, srv.ID)
	}
	levels := func(s AISettings) string {
		out := []string{}
		for _, a := range s.ServerAccess {
			out = append(out, a.Name+"="+string(a.Access))
		}
		return strings.Join(out, " ")
	}

	s, err := svc.AISettings(ctx)
	if err != nil || s.Access != ai.AccessStrict || len(s.AccessLevels) != 4 || levels(s) != "A=strict B=strict" {
		t.Fatalf("before anything is set: %+v, %v", s, err)
	}
	var se *Error
	for _, c := range []struct {
		server int64
		level  string
		kind   Kind
	}{
		{ids[0], "full", KindConflict},
		{ids[0], "everything", KindInvalid},
		{ids[0], "", KindInvalid},
		{999, "read", KindNotFound},
		{0, "read", KindNotFound},
	} {
		if _, err := svc.SetAIAccess(ctx, c.server, c.level); !errors.As(err, &se) || se.Kind != c.kind {
			t.Errorf("setting %q on server %d: want kind %v, got %v", c.level, c.server, c.kind, err)
		}
		if v, _ := st.ServerAIAccess(ctx, ids[0]); v != "" {
			t.Errorf("a refused level %q was saved as %q", c.level, v)
		}
	}
	if _, err := svc.SetAIAccess(ctx, ids[0], "full"); err == nil || !strings.Contains(err.Error(), "Full access is not built yet") {
		t.Errorf("the refusal should name the level in plain words: %v", err)
	}

	// One server is raised: the other one, and a question about no server, stay where they were.
	if s, err := svc.SetAIAccess(ctx, ids[0], "read"); err != nil || levels(s) != "A=read B=strict" || s.Access != ai.AccessStrict {
		t.Fatalf("raising one server: %s, %v", levels(s), err)
	}
	for id, want := range map[int64]ai.Access{ids[0]: ai.AccessRead, ids[1]: ai.AccessStrict, 0: ai.AccessStrict} {
		if level, err := svc.access(ctx, id); err != nil || level != want {
			t.Errorf("server %d is at %q, %v: want %q", id, level, err, want)
		}
	}
	if _, err := svc.access(ctx, 999); !errors.As(err, &se) || se.Kind != KindNotFound {
		t.Errorf("a server that is not registered has a level: %v", err)
	}
	// The wider read-only option is a level of its own, and it too is one server's.
	if s, err := svc.SetAIAccess(ctx, ids[0], "read-schema"); err != nil || levels(s) != "A=read-schema B=strict" {
		t.Fatalf("the schema option: %s, %v", levels(s), err)
	}
	if level, err := svc.access(ctx, ids[0]); err != nil || level != ai.AccessReadSchema || !level.Allows(ai.AccessRead) || level.Allows(ai.AccessFull) {
		t.Errorf("the schema option is read as %q, %v", level, err)
	}
	if s, err := svc.SetAIAccess(ctx, ids[0], "strict"); err != nil || levels(s) != "A=strict B=strict" {
		t.Errorf("back to strict: %s, %v", levels(s), err)
	}
	if v, _ := st.ServerAIAccess(ctx, ids[0]); v != "" {
		t.Errorf("the strict level is kept as %q, want nothing saved", v)
	}
	// A value that got into the file another way never widens what the AI is offered.
	for _, stored := range []string{"full", "everything"} {
		if err := st.SetServerAIAccess(ctx, ids[0], stored); err != nil {
			t.Fatal(err)
		}
		if level, err := svc.access(ctx, ids[0]); err != nil || level != ai.AccessStrict {
			t.Errorf("stored %q reads as %q, %v: want strict", stored, level, err)
		}
	}
}

func TestRemoveAIKey(t *testing.T) {
	ctx := context.Background()
	svc, _, keys, _, _ := newAIService(t)
	if _, err := svc.SaveAIKey(ctx, goodKey); err != nil {
		t.Fatal(err)
	}
	s, err := svc.RemoveAIKey(ctx)
	if err != nil || s.HasKey || s.KeyHint != "" || len(keys) != 0 {
		t.Errorf("after remove: %+v, %v, %v", s, err, keys)
	}
}

func TestAITestMessage(t *testing.T) {
	ctx := context.Background()
	svc, _, _, fake, _ := newAIService(t)
	if _, err := svc.SaveAIKey(ctx, goodKey); err != nil {
		t.Fatal(err)
	}
	fake.replies = []string{message("end_turn", text("kakapo can talk to me."))}
	reply, err := svc.AITestMessage(ctx)
	if err != nil || reply.Text != "kakapo can talk to me." || reply.InputTokens != 100 {
		t.Errorf("reply %+v, %v", reply, err)
	}
	if !strings.Contains(fake.bodies[0], `"effort":"low"`) || !strings.Contains(fake.bodies[0], `"fallbacks":"default"`) {
		t.Errorf("request: %s", fake.bodies[0])
	}

	// Claude Haiku 5.5 has no server-side fallback, so it is not asked for one.
	if _, err := svc.SetAIModel(ctx, "claude-haiku-5-5"); err != nil {
		t.Fatal(err)
	}
	fake.replies = []string{message("end_turn", text("Hello."))}
	if _, err := svc.AITestMessage(ctx); err != nil {
		t.Fatal(err)
	}
	if last := fake.bodies[len(fake.bodies)-1]; strings.Contains(last, "fallbacks") || !strings.Contains(last, `"model":"claude-haiku-5-5"`) {
		t.Errorf("Haiku request: %s", last)
	}

	// A refusal is an error, and nothing from it is kept.
	fake.replies = []string{`{"id":"m","type":"message","role":"assistant","model":"claude-opus-5-5","stop_reason":"refusal",
	  "stop_details":{"type":"refusal","category":null,"explanation":"Not this."},"content":[],"usage":{"input_tokens":1,"output_tokens":0}}`}
	if _, err := svc.AITestMessage(ctx); err == nil || !strings.Contains(err.Error(), "Claude declined this request: Not this.") {
		t.Errorf("refusal: got %v", err)
	}
}

func TestSkillsUploadListViewRemove(t *testing.T) {
	ctx := context.Background()
	svc, st, _, _, _ := newAIService(t)
	srv, err := st.InsertServer(ctx, domain.ServerInput{Name: "client", Host: "nowhere.invalid", Auth: domain.AuthWindows}, domain.ConnectionInfo{})
	if err != nil {
		t.Fatal(err)
	}
	skill := func(name, desc string) string {
		return "---\nname: " + name + "\ndescription: " + desc + "\n---\nSome text.\n"
	}

	var se *Error
	if _, err := svc.UploadSkill(ctx, "no header", domain.SkillGlobal, 0, ""); !errors.As(err, &se) || se.Kind != KindInvalid {
		t.Errorf("bad text: got %v", err)
	}
	if _, err := svc.UploadSkill(ctx, skill("a", "b"), domain.SkillServer, 999, ""); !errors.As(err, &se) || se.Kind != KindNotFound {
		t.Errorf("unknown server: got %v", err)
	}
	if _, err := svc.UploadSkill(ctx, skill("a", "b"), domain.SkillDatabase, srv.ID, ""); !errors.As(err, &se) || se.Kind != KindInvalid {
		t.Errorf("database scope without a database: got %v", err)
	}

	g, err := svc.UploadSkill(ctx, skill("habits", "How the user works."), domain.SkillGlobal, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UploadSkill(ctx, skill("busy-hours", "When Sales is busy."), domain.SkillDatabase, srv.ID, "Sales"); err != nil {
		t.Fatal(err)
	}
	// The same name in the same scope is a new version of it.
	g2, err := svc.UploadSkill(ctx, skill("habits", "How the user works, version two."), domain.SkillGlobal, 0, "")
	if err != nil || g2.ID != g.ID || g2.Version != 2 || g2.MadeBy != domain.SkillByYou {
		t.Errorf("second upload: %+v, %v", g2, err)
	}

	global, _ := svc.Skills(ctx, 0, "")
	onDB, _ := svc.Skills(ctx, srv.ID, "Sales")
	if len(global) != 1 || len(onDB) != 2 {
		t.Errorf("global %d skills, database %d", len(global), len(onDB))
	}

	d, err := svc.Skill(ctx, g.ID)
	if err != nil || len(d.Versions) != 2 || !strings.Contains(d.Text, "version two") || !strings.HasPrefix(d.Text, "---\nname: habits\n") {
		t.Errorf("detail %+v, %v", d, err)
	}

	if err := svc.RemoveSkill(ctx, g.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.RemoveSkill(ctx, g.ID); !errors.As(err, &se) || se.Kind != KindNotFound {
		t.Errorf("second remove: got %v", err)
	}
	if global, _ = svc.Skills(ctx, 0, ""); len(global) != 0 {
		t.Errorf("removed skill still listed")
	}
	// Uploaded again after removal, it is a new skill; the old one keeps its history.
	g3, err := svc.UploadSkill(ctx, skill("habits", "Back."), domain.SkillGlobal, 0, "")
	if err != nil || g3.ID == g.ID || g3.Version != 1 {
		t.Errorf("re-upload: %+v, %v", g3, err)
	}
}

// The agent reads the skill that applies, saves what it learned, answers, and the ask is logged. The
// requests never carry the server's name.
func TestAgentReadsAndSavesSkills(t *testing.T) {
	ctx := context.Background()
	svc, st, _, fake, _ := newAIService(t)
	srv, err := st.InsertServer(ctx, domain.ServerInput{Name: "Unique-Client-Name", Host: "unique-host.invalid", Auth: domain.AuthWindows}, domain.ConnectionInfo{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UploadSkill(ctx, sampleUpload, domain.SkillDatabase, srv.ID, "Sales"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveAIKey(ctx, goodKey); err != nil {
		t.Fatal(err)
	}

	fake.replies = []string{
		message("tool_use", toolUse("tu_1", "read_skill", `{"name":"month-end-load"}`)),
		message("tool_use", text("Noted."), toolUse("tu_2", "save_skill",
			`{"name":"backup-window","description":"When backups of Sales may run.","scope":"database",
			  "body":"Full backups run at 02:00; never start one during the invoicing batch.","note":"the user said so"}`)),
		message("end_turn", text("Blocking at 18:30 on the last working day is expected. I saved backup-window.")),
	}
	res, err := svc.AskAgent(ctx, "Blocking at 18:30 on month end: a problem? Also, backups run at 02:00.", srv.ID, "Sales", ai.Page{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Rounds != 3 || !strings.HasPrefix(res.Answer, "Blocking at 18:30") || res.InputTokens != 300 || res.OutputTokens != 60 {
		t.Errorf("result %+v", res)
	}
	if len(res.SkillsRead) != 1 || res.SkillsRead[0] != "month-end-load" {
		t.Errorf("read %v", res.SkillsRead)
	}
	if len(res.SkillsSaved) != 1 || res.SkillsSaved[0].Name != "backup-window" || res.SkillsSaved[0].MadeBy != domain.SkillByAgent ||
		res.SkillsSaved[0].Scope != domain.SkillDatabase || res.SkillsSaved[0].Database != "Sales" {
		t.Errorf("saved %+v", res.SkillsSaved)
	}

	// The first request lists the skill; the second carries its text back as the tool's result.
	if !strings.Contains(fake.bodies[0], "month-end-load (this database)") || !strings.Contains(fake.bodies[0], `"effort":"medium"`) {
		t.Errorf("first request: %s", fake.bodies[0])
	}
	if !strings.Contains(fake.bodies[1], `"tool_use_id":"tu_1"`) || !strings.Contains(fake.bodies[1], "invoicing batch") {
		t.Errorf("second request: %s", fake.bodies[1])
	}
	if !strings.Contains(fake.bodies[2], "Saved backup-window (this database), version 1.") {
		t.Errorf("third request: %s", fake.bodies[2])
	}
	for i, b := range fake.bodies {
		if strings.Contains(b, "Unique-Client-Name") || strings.Contains(b, "unique-host") || strings.Contains(b, goodKey) {
			t.Errorf("request %d names the server or carries the key", i+1)
		}
	}

	// The skill is on the Skills screen, as the agent's.
	list, _ := svc.Skills(ctx, srv.ID, "Sales")
	found := false
	for _, k := range list {
		found = found || k.Name == "backup-window" && k.MadeBy == domain.SkillByAgent
	}
	if !found {
		t.Errorf("the saved skill is not listed: %+v", list)
	}
	calls := aiCalls(t, st)
	if len(calls) != 1 || calls[0] != "agent|3|month-end-load|backup-window|" {
		t.Errorf("ai_call rows %v", calls)
	}
}

func TestAgentScopeAndFailures(t *testing.T) {
	ctx := context.Background()
	svc, st, _, fake, _ := newAIService(t)
	if _, err := svc.SaveAIKey(ctx, goodKey); err != nil {
		t.Fatal(err)
	}
	// Asked about no server, the agent may not save a database skill; it is told so and goes on.
	fake.replies = []string{
		message("tool_use", toolUse("tu_1", "save_skill", `{"name":"x","description":"y","scope":"database","body":"z","note":"n"}`)),
		message("end_turn", text("Understood.")),
	}
	res, err := svc.AskAgent(ctx, "Remember this.", 0, "", ai.Page{})
	if err != nil || len(res.SkillsSaved) != 0 {
		t.Fatalf("%+v, %v", res, err)
	}
	if !strings.Contains(fake.bodies[1], `You cannot save into scope \"database\"`) || !strings.Contains(fake.bodies[1], `"is_error":true`) {
		t.Errorf("second request: %s", fake.bodies[1])
	}
	if !strings.Contains(fake.bodies[0], `"enum":["global"]`) {
		t.Errorf("the save tool offers more than global: %s", fake.bodies[0])
	}

	// An agent that never stops asking for tools ends after MaxRounds, and the failure is logged.
	fake.replies = nil
	for i := 0; i < 10; i++ {
		fake.replies = append(fake.replies, message("tool_use", toolUse(fmt.Sprintf("tu_%d", i), "read_skill", `{"name":"none"}`)))
	}
	if _, err := svc.AskAgent(ctx, "Loop.", 0, "", ai.Page{}); err == nil || !strings.Contains(err.Error(), "rounds") {
		t.Errorf("loop: got %v", err)
	}
	calls := aiCalls(t, st)
	if len(calls) != 2 || !strings.HasSuffix(calls[1], "ask a narrower question.") && !strings.Contains(calls[1], "rounds") {
		t.Errorf("ai_call rows %v", calls)
	}
}

const sampleUpload = `---
name: month-end-load
description: When the sales database is slow at month end, and what is normal for it then.
---
The invoicing batch runs on the last working day of the month, 18:00 to 23:00. Blocking between 18:00
and 19:00 is expected.
`

func aiCalls(t *testing.T, st *store.Store) []string {
	t.Helper()
	calls, err := st.AICalls(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range calls {
		out = append(out, fmt.Sprintf("%s|%d|%s|%s|%s", c.Purpose, c.Rounds, strings.Join(c.SkillsRead, ","), strings.Join(c.SkillsSaved, ","), c.Error))
	}
	return out
}
