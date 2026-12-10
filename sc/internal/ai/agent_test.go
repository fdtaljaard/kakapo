package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// The loop against a stand-in for Anthropic: each call takes the next scripted reply, and every
// request body is kept. No test here reaches Anthropic.
type standIn struct {
	mu      sync.Mutex
	replies []string
	bodies  []string
}

func (s *standIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost || r.URL.Path != "/v1/messages" {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"type":"error","error":{"type":"not_found_error","message":"no such route"}}`)
		return
	}
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bodies = append(s.bodies, string(body))
	if len(s.replies) == 0 {
		w.WriteHeader(http.StatusInternalServerError)
		io.WriteString(w, `{"type":"error","error":{"type":"api_error","message":"no reply scripted"}}`)
		return
	}
	io.WriteString(w, s.replies[0])
	s.replies = s.replies[1:]
}

func reply(stop string, content ...string) string {
	return fmt.Sprintf(`{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5","stop_reason":%q,
	  "content":[%s],"usage":{"input_tokens":100,"output_tokens":20}}`, stop, strings.Join(content, ","))
}

func toolUse(id, name, input string) string {
	return fmt.Sprintf(`{"type":"tool_use","id":%q,"name":%q,"input":%s}`, id, name, input)
}

func say(t string) string {
	b, _ := json.Marshal(t)
	return `{"type":"text","text":` + string(b) + `}`
}

func newTestClient(t *testing.T) (*Client, *standIn) {
	t.Helper()
	fake := &standIn{}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	return NewClient("a-test-key", DefaultModel, Endpoint{BaseURL: srv.URL, NoRetries: true}), fake
}

// echo is a tool that answers with what it was sent and counts its runs.
func echo(runs *int) Tool {
	return Tool{
		Name: "echo", Description: "Say it back.",
		Fields: map[string]any{"word": Text("The word.")}, Required: []string{"word"},
		Run: func(_ context.Context, input json.RawMessage) (string, error) {
			*runs++
			return "echo " + string(input), nil
		},
	}
}

func TestAgentRunsToolsFromTheList(t *testing.T) {
	c, fake := newTestClient(t)
	runs := 0
	fake.replies = []string{
		reply("tool_use", toolUse("tu_1", "echo", `{"word":"one"}`), toolUse("tu_2", "echo", `{"word":"two"}`)),
		reply("end_turn", say("Done.")),
	}
	res, err := c.Agent(context.Background(), AskInput{Question: "Say it.", Context: "About nothing.", Tools: []Tool{echo(&runs)}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Answer != "Done." || res.Rounds != 2 || runs != 2 || res.InputTokens != 200 || res.OutputTokens != 40 {
		t.Errorf("result %+v, %d runs", res, runs)
	}
	// The tool is sent as a strict tool whose input takes no other field, and the context is the cached
	// part of the system prompt.
	var first struct {
		Tools []struct {
			Name        string `json:"name"`
			Strict      bool   `json:"strict"`
			InputSchema struct {
				Additional *bool    `json:"additionalProperties"`
				Required   []string `json:"required"`
			} `json:"input_schema"`
		} `json:"tools"`
		System []struct {
			Text  string          `json:"text"`
			Cache json.RawMessage `json:"cache_control"`
		} `json:"system"`
	}
	if err := json.Unmarshal([]byte(fake.bodies[0]), &first); err != nil {
		t.Fatal(err)
	}
	if len(first.Tools) != 1 || first.Tools[0].Name != "echo" || !first.Tools[0].Strict ||
		first.Tools[0].InputSchema.Additional == nil || *first.Tools[0].InputSchema.Additional ||
		len(first.Tools[0].InputSchema.Required) != 1 {
		t.Errorf("tools as sent: %s", fake.bodies[0])
	}
	if len(first.System) != 2 || first.System[1].Text != "About nothing." || len(first.System[1].Cache) == 0 || len(first.System[0].Cache) != 0 {
		t.Errorf("system as sent: %+v", first.System)
	}
	// Both calls of the turn are answered in one message, each under its own id.
	for _, want := range []string{`"tool_use_id":"tu_1"`, `"tool_use_id":"tu_2"`, `echo {\"word\":\"one\"}`, `echo {\"word\":\"two\"}`} {
		if !strings.Contains(fake.bodies[1], want) {
			t.Errorf("the second request lacks %s: %s", want, fake.bodies[1])
		}
	}
}

// A tool that fails, and a tool the agent made up, are told to the model as errors and the ask goes on.
func TestAgentToolErrorsGoBackToTheModel(t *testing.T) {
	c, fake := newTestClient(t)
	failing := Tool{Name: "fails", Description: "Fails.", Fields: map[string]any{}, Required: []string{},
		Run: func(context.Context, json.RawMessage) (string, error) {
			return "", errors.New("Not like that: the table is missing.")
		}}
	fake.replies = []string{
		reply("tool_use", toolUse("tu_1", "fails", `{}`)),
		reply("tool_use", toolUse("tu_2", "apply_fix", `{"fix":"kill-session"}`)),
		reply("end_turn", say("I could not do that.")),
	}
	res, err := c.Agent(context.Background(), AskInput{Question: "Try.", Tools: []Tool{failing}})
	if err != nil || res.Answer != "I could not do that." || res.Rounds != 3 {
		t.Fatalf("%+v, %v", res, err)
	}
	if !strings.Contains(fake.bodies[1], "Not like that: the table is missing.") || !strings.Contains(fake.bodies[1], `"is_error":true`) {
		t.Errorf("a failing tool: %s", fake.bodies[1])
	}
	if !strings.Contains(fake.bodies[2], `There is no tool named \"apply_fix\".`) || strings.Count(fake.bodies[2], `"is_error":true`) != 2 {
		t.Errorf("a tool that is not on the list: %s", fake.bodies[2])
	}
}

// An agent that never stops asking for tools ends after MaxRounds, with the rounds and tokens it used.
func TestAgentStopsAfterMaxRounds(t *testing.T) {
	c, fake := newTestClient(t)
	runs := 0
	for i := 0; i < MaxRounds+3; i++ {
		fake.replies = append(fake.replies, reply("tool_use", toolUse(fmt.Sprintf("tu_%d", i), "echo", `{"word":"again"}`)))
	}
	res, err := c.Agent(context.Background(), AskInput{Question: "Loop.", Tools: []Tool{echo(&runs)}})
	var ae *Error
	if !errors.As(err, &ae) || !strings.Contains(ae.Msg, "rounds") {
		t.Fatalf("got %v", err)
	}
	if res.Rounds != MaxRounds || runs != MaxRounds || len(fake.bodies) != MaxRounds || res.InputTokens != int64(100*MaxRounds) {
		t.Errorf("result %+v, %d runs, %d requests", res, runs, len(fake.bodies))
	}
}

// A reply cut off for room, a declined request and a reply with no text each end the ask with words
// for the user, and no tool is run for them.
func TestAgentRepliesThatEndTheAsk(t *testing.T) {
	for _, c := range []struct {
		name, reply, want string
	}{
		{"cut off", reply("max_tokens", say("The answer is"), toolUse("tu_1", "echo", `{"word":"x"}`)), "ran out of room"},
		{"declined", `{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5","stop_reason":"refusal",
			"stop_details":{"type":"refusal","explanation":"It is not something I can help with."},"content":[],"usage":{"input_tokens":1,"output_tokens":1}}`, "Claude declined this request: It is not something I can help with."},
		{"no text", reply("end_turn"), "had no text"},
	} {
		client, fake := newTestClient(t)
		runs := 0
		fake.replies = []string{c.reply}
		res, err := client.Agent(context.Background(), AskInput{Question: "Go.", Tools: []Tool{echo(&runs)}})
		var ae *Error
		if !errors.As(err, &ae) || !strings.Contains(ae.Msg, c.want) {
			t.Errorf("%s: got %v, want %q", c.name, err, c.want)
		}
		if runs != 0 || res.Answer != "" || res.Rounds != 1 {
			t.Errorf("%s: %+v, %d runs", c.name, res, runs)
		}
	}
}

// With no tools the request carries none, and the question is answered in one round.
func TestAgentWithoutTools(t *testing.T) {
	c, fake := newTestClient(t)
	fake.replies = []string{reply("end_turn", say("Yes."))}
	res, err := c.Agent(context.Background(), AskInput{Question: "Well?"})
	if err != nil || res.Answer != "Yes." || res.Rounds != 1 {
		t.Fatalf("%+v, %v", res, err)
	}
	var first map[string]json.RawMessage
	if err := json.Unmarshal([]byte(fake.bodies[0]), &first); err != nil {
		t.Fatal(err)
	}
	if tools, ok := first["tools"]; ok && string(tools) != "[]" && string(tools) != "null" {
		t.Errorf("tools sent: %s", tools)
	}
}
