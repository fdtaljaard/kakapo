package ai

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// The SQL agent's loop (docs/phase5y-contract.md, "The SQL agent"): one question in, one answer out,
// with the agent free to use its tools in between. The loop knows no tool by name: it is handed a
// list (tool.go). Which tools the agent has is decided where they are defined, in the service.

// MaxRounds is the most calls one ask may make to Anthropic.
const MaxRounds = 8

// agentEffort is how hard the agent thinks. Set explicitly: Claude Opus 5.5 defaults to medium,
// other models to high.
const agentEffort = "medium"

const agentPrompt = `You are kakapo's SQL agent. kakapo is a portable desktop app that a consultant uses to understand and look after Microsoft SQL Server: it runs read-only checks, explains what it finds in plain words, and changes a server only through a fix the person previews and confirms.

You help that consultant. Answer in plain words, short and direct, the answer first.

What you can and cannot do:
- In this version you cannot see the server or the database. You know only what the person tells you and what your skills say. When an answer depends on what is on the server, say so and say what to look at; never invent a number, a setting or a name.
- You never change a server. You only advise.

Your skills:
- A skill is something you or the person wrote down so it is known next time: how this site works, what a database is for, its busy hours, a decision the person made, how the person likes things done.
- The skills you can use are listed below with when each applies. When one applies to the question, read it with read_skill before you answer, and follow it.
- When you learn something in this conversation that will still be true next time, save it with save_skill: a new skill, or a new version of one you have (same name and scope) that keeps what still holds. Do not save what was asked once, what changes from day to day, or what kakapo's checks already know.
- Pick the narrowest scope that fits: "database" for what is true of this database, "server" for this SQL Server instance, "global" for how the person works on any server.
- A skill never holds a password, an API key, a connection string, or a person's contact details.
- When you saved a skill, say so in one short sentence at the end of your answer.`

// AskInput is one question to the agent.
type AskInput struct {
	Question string
	// Context is what this ask is about and what the agent can draw on, said to the model after the
	// prompt: which server and database the question is about, the skills it may read. It is the part
	// of the system prompt that is cached.
	Context string
	// Tools are what the agent may do in this ask.
	Tools []Tool
}

// AskResult is the agent's answer and what the ask used.
type AskResult struct {
	Answer       string `json:"answer"`
	Model        string `json:"model"`
	Rounds       int    `json:"rounds"`
	InputTokens  int64  `json:"inputTokens"`
	OutputTokens int64  `json:"outputTokens"`
}

// Agent runs one ask. The result carries the rounds and tokens used even when err is set.
func (c *Client) Agent(ctx context.Context, in AskInput) (AskResult, error) {
	res := AskResult{Model: c.model}
	system := []anthropic.BetaTextBlockParam{
		{Text: agentPrompt},
		{Text: in.Context, CacheControl: anthropic.NewBetaCacheControlEphemeralParam()},
	}
	tools := toolParams(in.Tools)
	messages := []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(in.Question))}

	for res.Rounds < MaxRounds {
		res.Rounds++
		msg, err := c.send(ctx, request{system: system, messages: messages, tools: tools, effort: agentEffort})
		if err != nil {
			return res, err
		}
		res.Model = string(msg.Model)
		res.InputTokens += msg.Usage.InputTokens + msg.Usage.CacheReadInputTokens + msg.Usage.CacheCreationInputTokens
		res.OutputTokens += msg.Usage.OutputTokens
		messages = append(messages, msg.ToParam())

		if msg.StopReason != anthropic.BetaStopReasonToolUse {
			res.Answer = textOf(msg)
			if res.Answer == "" {
				return res, &Error{fmt.Sprintf("Claude's reply had no text (stop reason %q)", msg.StopReason)}
			}
			return res, nil
		}
		// Every tool call of this turn is answered in one message.
		var results []anthropic.BetaContentBlockParamUnion
		for _, block := range msg.Content {
			if block.Type != "tool_use" {
				continue
			}
			out, isErr := runTool(ctx, in.Tools, block.Name, block.Input)
			results = append(results, anthropic.NewBetaToolResultBlock(block.ID, out, isErr))
		}
		messages = append(messages, anthropic.NewBetaUserMessage(results...))
	}
	return res, &Error{fmt.Sprintf("The agent used its %d rounds without finishing an answer. Ask a narrower question.", MaxRounds)}
}

// toolParams turns the tools into what Anthropic is sent. Every tool is strict: the model's input
// matches the schema, with no field the tool did not name.
func toolParams(tools []Tool) []anthropic.BetaToolUnionParam {
	out := make([]anthropic.BetaToolUnionParam, 0, len(tools))
	for _, t := range tools {
		out = append(out, anthropic.BetaToolUnionParam{OfTool: &anthropic.BetaToolParam{
			Name:        t.Name,
			Description: anthropic.String(t.Description),
			Strict:      anthropic.Bool(true),
			InputSchema: anthropic.BetaToolInputSchemaParam{
				Properties:  t.Fields,
				Required:    t.Required,
				ExtraFields: map[string]any{"additionalProperties": false},
			},
		}})
	}
	return out
}

// runTool runs one tool call and returns its result text, and whether it is an error the agent sees.
func runTool(ctx context.Context, tools []Tool, name string, input json.RawMessage) (string, bool) {
	for _, t := range tools {
		if t.Name != name {
			continue
		}
		out, err := t.Run(ctx, input)
		if err != nil {
			return err.Error(), true
		}
		return out, false
	}
	return fmt.Sprintf("There is no tool named %q.", name), true
}
