package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"sqlmonitor/internal/ai"
	"sqlmonitor/internal/domain"
)

// A conversation with the SQL agent, kept so the person can go on from an answer (ROADMAP, the AI,
// item 4). kakapo keeps it in memory, here, and nowhere else: the page hands over an id and its next
// question, never what was said before, so nothing the agent is told it said can come from outside.
// It is gone when kakapo closes; the case file keeps each ask in ai_call as it always did.
//
// The rules:
//   - Its place (server and database), its access level, the skills it lists and its tools are fixed
//     when it starts. An ask for another place or at another level is refused.
//   - It only grows. An ask that fails adds nothing (ai.Conversation). At its limit the next ask is
//     refused and the person starts a new one: nothing is cut from the middle.
//   - One ask at a time.
//   - It may carry pages of kakapo, whose text comes partly from a SQL Server, so its agent cannot
//     save a skill: a saved skill is read into every later ask. Only a question on its own, with no
//     page, is offered save_skill. The case file's history (read_history) is such text too, so it is
//     offered exactly where save_skill is not: no request carries both. What a SQL Server returns
//     (query_sql, ai_query.go) is such text as well, and is never offered beside save_skill either.
//   - It holds at most one statement put to the person (pending). Their next ask answers it: Run, by
//     the statement's id, runs it and hands the agent what it returned; any other question drops it.

const (
	// The most questions one conversation takes, and the most it may have grown to before the next.
	maxConversationAsks   = 40
	maxConversationTokens = 200_000
	// The most conversations kept; the one used longest ago makes room for a new one.
	maxConversations = 8
	// What an ask sends to start a conversation instead of an id.
	newConversation = "new"
)

type conversation struct {
	// busy is held for the whole of one ask.
	busy     sync.Mutex
	serverID int64
	database string
	level    ai.Access
	// mayLearn is whether the agent is offered save_skill: never when a page can reach it. It is offered
	// read_history exactly when it is not.
	mayLearn bool
	skills   []domain.Skill
	// context is the second system block, the same for every ask so Anthropic's cache is read.
	context string
	said    ai.Conversation
	// lastPage is the page the conversation was last sent.
	lastPage ai.Page
	// pending is the statement put to the person that they have not answered; nil for none. It is
	// answered by the next ask: run when that ask allows it by its id, dropped when it is anything else.
	pending *pendingStatement
	used    time.Time
}

// tools are the conversation's tools for one ask, noting what they do in use. The same tools every
// time; only use is new.
func (c *conversation) tools(reach AgentReach, use *agentUse) []ai.Tool {
	tools := offeredTools(agentTools(reach, c.serverID, c.database, c.skills, c.level.Allows(ai.AccessReadSchema), use), c.level)
	if c.mayLearn {
		return withoutTool(withoutTool(tools, toolReadHistory), toolQuery)
	}
	return withoutTool(tools, toolSaveSkill)
}

// conversationFor is the conversation an ask belongs to: a kept one by its id, or a new one. A new one
// is not kept yet (keep does that, once its first question has an answer). withPage is whether this
// ask carries a page.
func (a *AI) conversationFor(ctx context.Context, in AgentAsk, level ai.Access, withPage bool) (*conversation, error) {
	if in.Conversation != "" && in.Conversation != newConversation {
		a.mu.Lock()
		conv, ok := a.kept[in.Conversation]
		a.mu.Unlock()
		switch {
		case !ok:
			return nil, newError(KindNotFound, "kakapo no longer has this conversation: it keeps one only while it runs. Start a new one.")
		case conv.serverID != in.Server || conv.database != in.Database:
			return nil, newError(KindInvalid, "This conversation is about another server or database. Start a new one.")
		case conv.level != level:
			return nil, newError(KindConflict, "The AI's access level changed since this conversation started. Start a new one.")
		}
		return conv, nil
	}
	skills, err := a.reach.Skills(ctx, in.Server, in.Database)
	if err != nil {
		return nil, err
	}
	mayLearn := in.Conversation == "" && !withPage
	return &conversation{serverID: in.Server, database: in.Database, level: level, mayLearn: mayLearn, skills: skills,
		context: agentContext(skills, in.Server > 0, in.Database != "", mayLearn, canQuery(level, in.Server, mayLearn), level.Allows(ai.AccessReadSchema))}, nil
}

// schemaRule is what becomes of a statement that reads how the database is built in one ask of the
// conversation: put to the person only at the level that allows it and in a conversation kakapo keeps
// (kept), because the person's answer comes as its next ask.
func (c *conversation) schemaRule(kept bool) SchemaRule {
	switch {
	case !c.level.Allows(ai.AccessReadSchema):
		return SchemaRule{Refusal: querySchemaSystemOnly}
	case !kept:
		return SchemaRule{Refusal: querySchemaNoConversation}
	}
	return SchemaRule{Ask: true}
}

// keep notes that conv was used and returns its id. asked is what the ask named: "" for a question on
// its own, which is not kept; "new" keeps conv under a new id; an id is returned as it is.
func (a *AI) keep(asked string, conv *conversation) string {
	if asked == "" {
		return ""
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	conv.used = time.Now()
	if asked != newConversation {
		return asked
	}
	for len(a.kept) >= maxConversations {
		oldest := ""
		for id, c := range a.kept {
			if oldest == "" || c.used.Before(a.kept[oldest].used) {
				oldest = id
			}
		}
		delete(a.kept, oldest)
	}
	id := newID()
	a.kept[id] = conv
	return id
}

// newID is an id nobody can guess, for a conversation or a statement put to the person.
func newID() string {
	b := make([]byte, 16)
	rand.Read(b) // never fails (crypto/rand)
	return hex.EncodeToString(b)
}
