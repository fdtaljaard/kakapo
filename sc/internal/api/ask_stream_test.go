package api

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"sqlmonitor/internal/ai"
	"sqlmonitor/internal/ai/aitest"
	"sqlmonitor/internal/cred"
	"sqlmonitor/internal/service"
	"sqlmonitor/internal/store"
)

type oneKey string

func (k oneKey) SetKey(string, string) error { return nil }
func (k oneKey) DeleteKey(string) error      { return nil }
func (k oneKey) Key(string) (string, error) {
	if k == "" {
		return "", cred.ErrNoKey
	}
	return string(k), nil
}

// askApp is the app over an empty case file, with its AI calling a stand-in for Anthropic that plays
// the scripted replies in order as streams. No test here reaches Anthropic.
func askApp(t *testing.T, replies *[]string) http.Handler {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "test.duckdb"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	anthropic := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(*replies) == 0 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			io.WriteString(w, `{"type":"error","error":{"type":"api_error","message":"no reply scripted"}}`)
			return
		}
		aitest.Stream(w, (*replies)[0])
		*replies = (*replies)[1:]
	}))
	t.Cleanup(anthropic.Close)
	svc := service.New(st, noCreds{}, "test")
	assistant := service.NewAI(st, oneKey("a-test-key"), svc, svc, ai.Endpoint{BaseURL: anthropic.URL, NoRetries: true})
	return App(svc, assistant, fstest.MapFS{"index.html": {Data: []byte("<html></html>")}}, &Presence{})
}

type askEvent struct {
	Type   string `json:"type"`
	Text   string `json:"text"`
	Error  string `json:"error"`
	Answer struct {
		Answer       string   `json:"answer"`
		Conversation string   `json:"conversation"`
		Page         string   `json:"page"`
		ChecksRead   []string `json:"checksRead"`
		Rounds       int      `json:"rounds"`
	} `json:"answer"`
}

func askStream(t *testing.T, h http.Handler, body string) (*httptest.ResponseRecorder, []askEvent) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/agent/ask/stream", strings.NewReader(body))
	req.Host = "127.0.0.1:7331"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	events := []askEvent{}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/event-stream") {
		return rec, events
	}
	lines := bufio.NewScanner(strings.NewReader(rec.Body.String()))
	lines.Buffer(make([]byte, 1<<20), 1<<20)
	for lines.Scan() {
		data, ok := strings.CutPrefix(lines.Text(), "data: ")
		if !ok {
			continue
		}
		var e askEvent
		if err := json.Unmarshal([]byte(data), &e); err != nil {
			t.Fatalf("an event that is not JSON: %s", data)
		}
		events = append(events, e)
	}
	return rec, events
}

func message(stop string, content ...string) string {
	return fmt.Sprintf(`{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5","stop_reason":%q,
	  "content":[%s],"usage":{"input_tokens":100,"output_tokens":20}}`, stop, strings.Join(content, ","))
}

// The ask as a stream, through the route: the note before a tool call, the drop of it, what the agent
// is doing, the answer in pieces, and then the whole answer with the conversation's id.
func TestAskStream(t *testing.T) {
	replies := []string{}
	h := askApp(t, &replies)

	// Refused before anything was written: its status and words, and no stream.
	rec, events := askStream(t, h, `{"explain":true,"conversation":"new"}`)
	if rec.Code != http.StatusBadRequest || len(events) != 0 || !strings.Contains(rec.Body.String(), "no page to explain") {
		t.Errorf("explain with no page: %d %s", rec.Code, rec.Body.String())
	}

	replies = []string{
		message("tool_use", `{"type":"text","text":"Let me read that check."}`, `{"type":"tool_use","id":"tu_1","name":"read_check","input":{"id":"INS02"}}`),
		message("end_turn", `{"type":"text","text":"Session 64 holds the others up."}`),
	}
	rec, events = askStream(t, h, `{"explain":true,"conversation":"new","page":{"title":"Blocking","text":"Session 64 blocks session 70."}}`)
	if rec.Code != http.StatusOK || len(events) < 6 {
		t.Fatalf("the stream: %d, %d events: %s", rec.Code, len(events), rec.Body.String())
	}
	shape, note, answer := []string{}, "", ""
	for _, e := range events {
		if len(shape) == 0 || shape[len(shape)-1] != e.Type {
			shape = append(shape, e.Type)
		}
		switch e.Type {
		case "text":
			answer += e.Text
		case "reset":
			note, answer = answer, ""
		case "step":
			if !strings.HasPrefix(e.Text, "Reading kakapo's record of the check ") {
				t.Errorf("the step: %q", e.Text)
			}
		}
	}
	if strings.Join(shape, " ") != "text reset step text done" || note != "Let me read that check." || answer != "Session 64 holds the others up." {
		t.Errorf("events %v, note %q, answer %q", shape, note, answer)
	}
	done := events[len(events)-1].Answer
	if done.Answer != answer || len(done.Conversation) != 32 || done.Page != "Blocking" || len(done.ChecksRead) != 1 || done.Rounds != 2 {
		t.Errorf("the last event: %+v", done)
	}

	// It fails after the stream began (Anthropic has no second reply): an error event, with what was
	// done before it. The conversation is as it was, so the next question goes through.
	replies = []string{message("tool_use", `{"type":"text","text":"One moment."}`, `{"type":"tool_use","id":"tu_2","name":"read_check","input":{"id":"INS02"}}`)}
	rec, events = askStream(t, h, fmt.Sprintf(`{"question":"And then?","conversation":%q}`, done.Conversation))
	last := events[len(events)-1]
	if rec.Code != http.StatusOK || last.Type != "error" || !strings.Contains(last.Error, "Anthropic") || len(last.Answer.ChecksRead) != 1 {
		t.Errorf("a failure part-way: %d, last event %+v", rec.Code, last)
	}
	replies = []string{message("end_turn", `{"type":"text","text":"Ask who runs it."}`)}
	_, events = askStream(t, h, fmt.Sprintf(`{"question":"And then?","conversation":%q}`, done.Conversation))
	if last := events[len(events)-1]; last.Type != "done" || last.Answer.Answer != "Ask who runs it." || last.Answer.Conversation != done.Conversation {
		t.Errorf("the next question: %+v", last)
	}
}
