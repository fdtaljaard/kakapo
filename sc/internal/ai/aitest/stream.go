// Package aitest is for tests only: it writes a scripted reply the way Anthropic streams one, so the
// stand-in servers of the tests in internal/ai and internal/service can script a whole message and
// have kakapo read it as a stream. Nothing outside a test imports it.
package aitest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// Raw marks a reply that is already a stream: what follows it is written as it is, so a test can
// script a stream that breaks off or carries an error event.
const Raw = "raw-stream:"

// Stream writes reply, one whole message as JSON, as the server-sent events Anthropic streams it as:
// message_start, each content block (a text block in two pieces, a tool call's input as one piece of
// JSON), message_delta with the stop reason and details, message_stop.
func Stream(w http.ResponseWriter, reply string) {
	w.Header().Set("Content-Type", "text/event-stream")
	if rest, ok := strings.CutPrefix(reply, Raw); ok {
		fmt.Fprint(w, rest)
		return
	}
	var msg map[string]any
	if err := json.Unmarshal([]byte(reply), &msg); err != nil {
		panic("aitest: the scripted reply is not JSON: " + err.Error())
	}
	event := func(kind string, fields map[string]any) {
		fields["type"] = kind
		body, _ := json.Marshal(fields)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, body)
	}
	content, _ := msg["content"].([]any)
	usage, _ := msg["usage"].(map[string]any)
	start := map[string]any{}
	for k, v := range msg {
		start[k] = v
	}
	start["content"], start["stop_reason"], start["stop_details"] = []any{}, nil, nil
	start["usage"] = map[string]any{"input_tokens": usage["input_tokens"], "output_tokens": 0}
	event("message_start", map[string]any{"message": start})
	for i, c := range content {
		block := c.(map[string]any)
		switch block["type"] {
		case "text":
			text, _ := block["text"].(string)
			half := len(text) / 2
			for half > 0 && half < len(text) && text[half]&0xC0 == 0x80 {
				half-- // not in the middle of a character
			}
			event("content_block_start", map[string]any{"index": i, "content_block": map[string]any{"type": "text", "text": ""}})
			for _, piece := range []string{text[:half], text[half:]} {
				event("content_block_delta", map[string]any{"index": i, "delta": map[string]any{"type": "text_delta", "text": piece}})
			}
		case "tool_use":
			input, _ := json.Marshal(block["input"])
			event("content_block_start", map[string]any{"index": i, "content_block": map[string]any{
				"type": "tool_use", "id": block["id"], "name": block["name"], "input": map[string]any{}}})
			event("content_block_delta", map[string]any{"index": i, "delta": map[string]any{"type": "input_json_delta", "partial_json": string(input)}})
		default:
			event("content_block_start", map[string]any{"index": i, "content_block": block})
		}
		event("content_block_stop", map[string]any{"index": i})
	}
	event("message_delta", map[string]any{
		"delta": map[string]any{"stop_reason": msg["stop_reason"], "stop_sequence": nil, "stop_details": msg["stop_details"]},
		"usage": map[string]any{"output_tokens": usage["output_tokens"]},
	})
	event("message_stop", map[string]any{})
}
