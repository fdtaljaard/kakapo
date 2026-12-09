package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"sqlmonitor/internal/domain"
)

// The SQL agent (docs/phase5y-contract.md, "The SQL agent"): one question in, one answer out, with
// the agent free to read and save skills in between. It has no access to SQL Server in this phase.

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

// SkillDraft is a skill as the agent writes it.
type SkillDraft struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Scope       domain.SkillScope `json:"scope"`
	Body        string            `json:"body"`
	Note        string            `json:"note"`
}

// AskInput is one question to the agent.
type AskInput struct {
	Question string
	// Skills are the skills this question's scope sees (domain.SkillsInScope).
	Skills []domain.Skill
	// OnServer and OnDatabase say whether the question was asked about a server and a database, and so
	// which scopes the agent may save into.
	OnServer, OnDatabase bool
	// Save writes a skill the agent saves; it checks the draft and returns the saved skill.
	Save func(ctx context.Context, d SkillDraft) (domain.Skill, error)
}

// AskResult is the agent's answer with what it used.
type AskResult struct {
	Answer       string         `json:"answer"`
	Model        string         `json:"model"`
	Rounds       int            `json:"rounds"`
	InputTokens  int64          `json:"inputTokens"`
	OutputTokens int64          `json:"outputTokens"`
	SkillsRead   []string       `json:"skillsRead"`
	SkillsSaved  []domain.Skill `json:"skillsSaved"`
}

// Agent runs one ask. The result carries what was done even when err is set, so a skill saved
// before a failure is still reported.
func (c *Client) Agent(ctx context.Context, in AskInput) (AskResult, error) {
	res := AskResult{Model: c.model, SkillsRead: []string{}, SkillsSaved: []domain.Skill{}}
	system := []anthropic.BetaTextBlockParam{
		{Text: agentPrompt},
		{Text: catalogue(in), CacheControl: anthropic.NewBetaCacheControlEphemeralParam()},
	}
	tools := agentTools(in)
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
			out, isErr := runTool(ctx, in, &res, block.Name, block.Input)
			results = append(results, anthropic.NewBetaToolResultBlock(block.ID, out, isErr))
		}
		messages = append(messages, anthropic.NewBetaUserMessage(results...))
	}
	return res, &Error{fmt.Sprintf("The agent used its %d rounds without finishing an answer. Ask a narrower question.", MaxRounds)}
}

// catalogue is the list of skills the agent may read: name, scope and when it applies. The bodies
// stay out until read_skill asks for one, so the prompt stays small however many skills there are.
func catalogue(in AskInput) string {
	var b strings.Builder
	b.WriteString("The question is about ")
	switch {
	case in.OnDatabase:
		b.WriteString("one database on one SQL Server instance (\"this database\", \"this server\").")
	case in.OnServer:
		b.WriteString("one SQL Server instance (\"this server\"), no particular database.")
	default:
		b.WriteString("no particular server: only global skills apply, and you may save only global skills.")
	}
	b.WriteString("\n\nSkills you can read:\n")
	if len(in.Skills) == 0 {
		b.WriteString("(none yet)\n")
	}
	for _, k := range in.Skills {
		fmt.Fprintf(&b, "- %s (%s): %s\n", k.Name, scopeWords(k.Scope), k.Description)
	}
	return b.String()
}

func scopeWords(s domain.SkillScope) string {
	switch s {
	case domain.SkillServer:
		return "this server"
	case domain.SkillDatabase:
		return "this database"
	}
	return "global"
}

// allowedScopes are the scopes this ask may save into.
func allowedScopes(in AskInput) []string {
	scopes := []string{string(domain.SkillGlobal)}
	if in.OnServer {
		scopes = append(scopes, string(domain.SkillServer))
	}
	if in.OnDatabase {
		scopes = append(scopes, string(domain.SkillDatabase))
	}
	return scopes
}

func agentTools(in AskInput) []anthropic.BetaToolUnionParam {
	str := func(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
	read := anthropic.BetaToolParam{
		Name:        "read_skill",
		Description: anthropic.String("Read the full text of one of your skills, by its name from the list. Read a skill before you answer whenever it applies to the question."),
		Strict:      anthropic.Bool(true),
		InputSchema: anthropic.BetaToolInputSchemaParam{
			Properties:  map[string]any{"name": str("The skill's name, exactly as listed.")},
			Required:    []string{"name"},
			ExtraFields: map[string]any{"additionalProperties": false},
		},
	}
	save := anthropic.BetaToolParam{
		Name: "save_skill",
		Description: anthropic.String("Save something you learned that will still be true next time, as a skill. " +
			"Saving with the name and scope of an existing skill makes a new version of it: include what still holds."),
		Strict: anthropic.Bool(true),
		InputSchema: anthropic.BetaToolInputSchemaParam{
			Properties: map[string]any{
				"name":        str("Lowercase words joined by hyphens, at most 64 characters, such as month-end-load."),
				"description": str("One sentence saying when this skill applies. This is what you will see before deciding to read it."),
				"scope": map[string]any{"type": "string", "enum": allowedScopes(in),
					"description": "database: true of this database; server: true of this SQL Server instance; global: how the person works anywhere."},
				"body": str("What to know or do, in plain Markdown. Short and specific."),
				"note": str("Why you are saving or changing it, in a few words, for the history."),
			},
			Required:    []string{"name", "description", "scope", "body", "note"},
			ExtraFields: map[string]any{"additionalProperties": false},
		},
	}
	return []anthropic.BetaToolUnionParam{{OfTool: &read}, {OfTool: &save}}
}

// runTool runs one tool call and returns its result text, and whether it is an error the agent sees.
func runTool(ctx context.Context, in AskInput, res *AskResult, name string, input json.RawMessage) (string, bool) {
	switch name {
	case "read_skill":
		var args struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(input, &args); err != nil {
			return "The input was not valid: " + err.Error(), true
		}
		for _, k := range in.Skills {
			if k.Name == args.Name {
				res.SkillsRead = appendOnce(res.SkillsRead, k.Name)
				return domain.SkillText(k), false
			}
		}
		return fmt.Sprintf("There is no skill named %q. Use a name from the list.", args.Name), true

	case "save_skill":
		var d SkillDraft
		if err := json.Unmarshal(input, &d); err != nil {
			return "The input was not valid: " + err.Error(), true
		}
		allowed := false
		for _, s := range allowedScopes(in) {
			allowed = allowed || s == string(d.Scope)
		}
		if !allowed {
			return fmt.Sprintf("You cannot save into scope %q for this question. Use one of: %s.", d.Scope, strings.Join(allowedScopes(in), ", ")), true
		}
		if in.Save == nil {
			return "Saving skills is not available here.", true
		}
		k, err := in.Save(ctx, d)
		if err != nil {
			return "Not saved: " + err.Error(), true
		}
		res.SkillsSaved = append(res.SkillsSaved, k)
		return fmt.Sprintf("Saved %s (%s), version %d.", k.Name, scopeWords(k.Scope), k.Version), false
	}
	return fmt.Sprintf("There is no tool named %q.", name), true
}

func appendOnce(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}
