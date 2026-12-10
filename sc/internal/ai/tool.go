package ai

import (
	"context"
	"encoding/json"
)

// Tool is one thing the agent may do: a name, when to use it, the shape of its input and the function
// that does it. The agent's loop takes a list of these and knows nothing about any one of them, so a
// new tool is a new record where kakapo's own code for it lives, never a change to the loop
// (docs/architecture-review-2026-12-09.md, section 10). The type is plain on purpose, with nothing of
// Anthropic's in it: another face, an MCP server for one, can offer the same records.
//
// The rule every tool keeps (SCOPE.md, rule 3): a tool reads, or drafts a change for a person to
// preview. No tool applies a fix.
type Tool struct {
	Name        string
	Description string
	// Access is the lowest level at which the model is offered this tool (access.go). It must be said:
	// a tool with none is offered at no level.
	Access Access
	// Fields is the JSON Schema of each input field, by name; Required lists the ones that must be
	// given. The input is always an object with no other fields.
	Fields   map[string]any
	Required []string
	// Run does the tool's work with the input the model sent and returns the text the model reads. An
	// error is told to the model in its own words and the ask goes on: it is how a tool says "not
	// like that", never how an ask fails.
	Run func(ctx context.Context, input json.RawMessage) (string, error)
}

// Text is the schema of an input field that holds text.
func Text(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

// OneOf is the schema of an input field that holds one of values.
func OneOf(description string, values []string) map[string]any {
	return map[string]any{"type": "string", "enum": values, "description": description}
}
