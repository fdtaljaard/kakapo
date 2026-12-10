// Package ai is kakapo's AI (docs/phase5y-contract.md): the Anthropic client (client.go) and the SQL
// agent's loop (agent.go) over a list of tools (tool.go). It keeps no state and stores nothing: the key,
// the model, the skills and the tools come from the service, which owns them. Anthropic's SDK is
// imported here and nowhere else in kakapo. The approach is Cockatoo's.
package ai

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// Provider is the only AI provider today.
const Provider = "anthropic"

// DefaultModel is the model a new setup starts with.
const DefaultModel = "claude-opus-5-5"

// Model is one model the user may pick.
type Model struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	When string `json:"when"`
}

// Models are the models offered, the default first (docs/phase5y-contract.md, "Models").
var Models = []Model{
	{ID: "claude-opus-5-5", Name: "Claude Opus 5.5", When: "The default."},
	{ID: "claude-sonnet-5-5", Name: "Claude Sonnet 5.5", When: "Faster, about half the price."},
	{ID: "claude-haiku-5-5", Name: "Claude Haiku 5.5", When: "Cheapest, for simple work."},
	{ID: "claude-fable-5-2", Name: "Claude Fable 5.2", When: "Most capable, twice Opus's price."},
}

// KnownModel reports whether id is one of Models.
func KnownModel(id string) bool {
	for _, m := range Models {
		if m.ID == id {
			return true
		}
	}
	return false
}

// ModelName is a model's display name, or its id when it is not one of Models.
func ModelName(id string) string {
	for _, m := range Models {
		if m.ID == id {
			return m.Name
		}
	}
	return id
}

// maxTokens is the most one reply may use, thinking included. The model thinks before it answers, so
// a tight cap can leave no room for the answer itself.
const maxTokens = 16000

// Client calls Anthropic with the user's own key. It reads nothing from the environment: an
// ANTHROPIC_API_KEY or ANTHROPIC_BASE_URL set on the machine is never used.
type Client struct {
	c     anthropic.Client
	model string
}

// Endpoint is where a client calls. The zero value is Anthropic itself, which is what the app always
// uses: the address is never read from the environment, a setting or a request. Only tests set it, to
// a stand-in server on this machine, with no retries so a scripted failure fails at once.
type Endpoint struct {
	BaseURL   string
	NoRetries bool
}

// NewClient returns a client for key and model, calling at.
func NewClient(key, model string, at Endpoint) *Client {
	opts := []option.RequestOption{
		option.WithoutEnvironmentDefaults(),
		option.WithAPIKey(key),
	}
	if at.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(at.BaseURL))
	}
	if at.NoRetries {
		opts = append(opts, option.WithMaxRetries(0))
	}
	return &Client{c: anthropic.NewClient(opts...), model: model}
}

// Model is the model this client asks.
func (c *Client) Model() string { return c.model }

// Check asks Anthropic about the model. It proves the key is accepted and the model is open to it,
// and costs nothing: no message is sent.
func (c *Client) Check(ctx context.Context) error {
	if _, err := c.c.Models.Get(ctx, c.model, anthropic.ModelGetParams{}); err != nil {
		return explain(err, c.model)
	}
	return nil
}

// Reply is Claude's answer to one message.
type Reply struct {
	Text         string `json:"text"`
	Model        string `json:"model"` // the model that answered; another one when a fallback served it
	InputTokens  int64  `json:"inputTokens"`
	OutputTokens int64  `json:"outputTokens"`
}

// Ask sends one message, with no tools, and returns the text of the reply.
func (c *Client) Ask(ctx context.Context, system, prompt, effort string) (Reply, error) {
	msg, err := c.send(ctx, request{
		system:   []anthropic.BetaTextBlockParam{{Text: system}},
		messages: []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(prompt))},
		effort:   effort,
	})
	if err != nil {
		return Reply{}, err
	}
	reply := Reply{Text: textOf(msg), Model: string(msg.Model), InputTokens: msg.Usage.InputTokens, OutputTokens: msg.Usage.OutputTokens}
	if reply.Text == "" {
		return Reply{}, &Error{fmt.Sprintf("Claude's reply had no text (stop reason %q)", msg.StopReason)}
	}
	return reply, nil
}

// request is one call to the Messages API.
type request struct {
	system   []anthropic.BetaTextBlockParam
	messages []anthropic.BetaMessageParam
	tools    []anthropic.BetaToolUnionParam
	effort   string
	// cacheTail asks Anthropic to cache the request up to its last block as well, so the next round of
	// an ask, and the next question of a conversation, reads what this one sent instead of paying for
	// it again. The system blocks carry their own mark.
	cacheTail bool
	// progress is told the reply's text as it is written.
	progress Progress
}

// Progress is how whoever asked is told what Claude writes while it writes it. The zero value tells
// nothing.
type Progress struct {
	// Text is given each piece of text as it arrives.
	Text func(piece string)
	// Reset says that the text given so far is not part of the answer after all: it was a note
	// written before a tool call.
	Reset func()
}

func (p Progress) text(piece string) {
	if p.Text != nil && piece != "" {
		p.Text(piece)
	}
}

func (p Progress) reset() {
	if p.Reset != nil {
		p.Reset()
	}
}

// send makes one call and reads the reply as a stream, so a long answer is never one silent wait.
// When Anthropic's safety checks decline it on the chosen model, the server retries it on the model
// Anthropic recommends for that case (fallbacks "default"), in the same call: when that happens after
// some text was written, the text stays and the other model goes on from it (lastFallback). A
// refusal, a reply cut off at maxTokens or a stream that ends early is an error: nothing from it is
// kept.
func (c *Client) send(ctx context.Context, r request) (*anthropic.BetaMessage, error) {
	params := anthropic.BetaMessageNewParams{
		Model:     c.model,
		MaxTokens: maxTokens,
		System:    r.system,
		Messages:  r.messages,
		Tools:     r.tools,
	}
	// Claude Haiku 5.5 has no server-side fallback: a declined request stays declined, so it is not asked.
	if !strings.HasPrefix(c.model, "claude-haiku") {
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
		params.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
	}
	if r.effort != "" {
		params.OutputConfig.Effort = anthropic.BetaOutputConfigEffort(r.effort)
	}
	if r.cacheTail {
		params.CacheControl = anthropic.NewBetaCacheControlEphemeralParam()
	}
	stream := c.c.Beta.Messages.NewStreaming(ctx, params)
	defer stream.Close()
	msg := &anthropic.BetaMessage{}
	for stream.Next() {
		event := stream.Current()
		if err := msg.Accumulate(event); err != nil {
			return nil, &Error{fmt.Sprintf("Anthropic's reply could not be read: %v", err)}
		}
		if event.Type == "content_block_delta" && event.Delta.Type == "text_delta" {
			r.progress.text(event.Delta.Text)
		}
	}
	if err := stream.Err(); err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return nil, explain(err, c.model)
	}
	switch msg.StopReason {
	case "":
		return nil, &Error{"Anthropic's reply stopped before it was finished. Nothing was kept."}
	case anthropic.BetaStopReasonRefusal:
		why := strings.TrimRight(strings.TrimSpace(msg.StopDetails.Explanation), ".")
		if why == "" {
			why = "no reason was given"
		}
		return nil, &Error{fmt.Sprintf("Claude declined this request: %s.", why)}
	case anthropic.BetaStopReasonMaxTokens:
		return nil, &Error{"Claude ran out of room before it finished. Nothing was kept."}
	}
	return msg, nil
}

// lastFallback is where in a reply the last model took over from one whose safety checks declined
// part-way: the index of the last "fallback" block, or -1 when the reply is one model's. What comes
// before it is the declined model's: its text stands, and its thinking and its tool calls do not.
func lastFallback(msg *anthropic.BetaMessage) int {
	at := -1
	for i, block := range msg.Content {
		if block.Type == "fallback" {
			at = i
		}
	}
	return at
}

// turnOf is a reply as the turn it is sent back as. Anthropic's rule for a reply with a fallback in
// it: the fallback block stays where it was, and the thinking and tool calls before it are left out.
func turnOf(msg *anthropic.BetaMessage) anthropic.BetaMessageParam {
	turn := msg.ToParam()
	boundary := lastFallback(msg)
	if boundary < 0 || turn.OfAssistant == nil {
		return turn
	}
	kept := turn.OfAssistant.Content[:0:0]
	for i, block := range turn.OfAssistant.Content {
		switch kind := msg.Content[i].Type; {
		case i < boundary && (kind == "thinking" || kind == "redacted_thinking" || kind == "tool_use"):
		default:
			kept = append(kept, block)
		}
	}
	turn.OfAssistant.Content = kept
	return turn
}

// textOf joins the text blocks of a reply.
func textOf(msg *anthropic.BetaMessage) string {
	var b strings.Builder
	for _, block := range msg.Content {
		if block.Type == "text" {
			b.WriteString(block.Text)
		}
	}
	return strings.TrimSpace(b.String())
}

// Error is a failure on Anthropic's side, said in words for the user: the key, the model, the
// account, the connection, or Claude's own answer.
type Error struct{ Msg string }

func (e *Error) Error() string { return e.Msg }

// explain turns what the SDK returned into words for the user. The SDK has already retried what can
// be retried (rate limits, overload, lost connections) before this sees it.
func explain(err error, model string) error {
	if errors.Is(err, context.Canceled) {
		return &Error{"The question was stopped before it was answered."}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &Error{fmt.Sprintf("Anthropic did not answer in time: %v", err)}
	}
	var apierr *anthropic.Error
	if !errors.As(err, &apierr) {
		return &Error{fmt.Sprintf("could not reach Anthropic: %v", err)}
	}
	switch code := apierr.StatusCode; {
	case code == http.StatusUnauthorized:
		return &Error{"Anthropic did not accept this API key. Check that it was copied in full and has not been deleted."}
	case code == http.StatusPaymentRequired:
		return &Error{"The Anthropic account behind this key has no credit left. Add credit in the Claude Console."}
	case code == http.StatusForbidden:
		return &Error{fmt.Sprintf("This API key is not allowed to use %s.", ModelName(model))}
	case code == http.StatusNotFound:
		return &Error{fmt.Sprintf("Anthropic does not offer %s to this key.", ModelName(model))}
	case code == http.StatusTooManyRequests:
		return &Error{"Anthropic is limiting requests on this key right now. Try again in a minute."}
	case code >= 500:
		return &Error{fmt.Sprintf("Anthropic is busy or down right now (%d). Try again shortly.", code)}
	default:
		msg := strings.TrimSpace(apierr.Message)
		if msg == "" {
			msg = http.StatusText(code)
		}
		return &Error{fmt.Sprintf("Anthropic refused the request (%d): %s", code, msg)}
	}
}
