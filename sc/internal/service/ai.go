package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"sqlmonitor/internal/ai"
	"sqlmonitor/internal/cred"
	"sqlmonitor/internal/domain"
	"sqlmonitor/internal/store"
)

// The AI (docs/phase5y-contract.md): the provider key, the model and the SQL agent. The key lives in
// Credential Manager and goes no further than the client this file makes: it is never written to the
// data file, the log, or an answer to the browser. The data file keeps the model and the key's hint.
//
// The AI is its own type beside the Service, built in main (docs/architecture-review-2026-12-09.md,
// sections 5.7 and 10). It reaches the rest of kakapo only through AgentReach (ai_tools.go), which the
// Service satisfies. Skills are case-file data like any other and stay on the Service (below).

const (
	settingAIModel   = "ai.anthropic.model"
	settingAIKeyHint = "ai.anthropic.key_hint"

	aiCheckTimeout = 30 * time.Second
	aiAskTimeout   = 5 * time.Minute
)

// AI is kakapo's AI: its key, its model and the SQL agent.
type AI struct {
	store  *store.Store
	keys   cred.KeyStore
	reach  AgentReach
	runner StatementRunner
	// at is where the client calls: Anthropic, always (NewAI). It is never read from the environment,
	// a setting or a request.
	at ai.Endpoint
	// kept are the conversations in memory, by id (conversation.go), under mu.
	mu   sync.Mutex
	kept map[string]*conversation
}

// NewAI builds the AI on the case file st, with its key in keys (main passes Credential Manager) and
// reach as everything of kakapo its tools can get to (main passes the Service). at is where it calls:
// main passes the zero Endpoint, which is Anthropic, and only a test passes a stand-in server.
//
// runner runs a statement the person allowed (main passes the Service). It is apart from reach on
// purpose: the tools get reach, and nothing they are handed can run such a statement.
func NewAI(st *store.Store, keys cred.KeyStore, reach AgentReach, runner StatementRunner, at ai.Endpoint) *AI {
	return &AI{store: st, keys: keys, reach: reach, runner: runner, at: at, kept: map[string]*conversation{}}
}

// StatementRunner runs a statement about how a database is built that the person allowed in the
// assistant's panel (Service.RunAllowedStatement).
type StatementRunner interface {
	RunAllowedStatement(ctx context.Context, serverID int64, database, statement string) (domain.AgentRows, domain.AgentStatementRun)
}

// AISettings is what the AI screen shows. It never carries the key.
type AISettings struct {
	Provider  string     `json:"provider"`
	HasKey    bool       `json:"hasKey"`
	KeyHint   string     `json:"keyHint,omitempty"`
	Model     string     `json:"model"`
	ModelName string     `json:"modelName"`
	Models    []ai.Model `json:"models"`
	// Access is how far the AI may reach when a question is about no server, which is always the
	// strict level; ServerAccess is each registered server's own level; AccessLevels are the levels
	// there are (ai/access.go).
	Access       ai.Access        `json:"access"`
	ServerAccess []ServerAccess   `json:"serverAccess"`
	AccessLevels []ai.AccessLevel `json:"accessLevels"`
}

// ServerAccess is how far the AI may reach on one registered server.
type ServerAccess struct {
	ID     int64     `json:"id"`
	Name   string    `json:"name"`
	Access ai.Access `json:"access"`
}

var errNoAIKey = newError(KindConflict, "No Anthropic API key is saved. Add one on the AI screen.")

// AISettings returns the AI settings. Before any setup there is no key and the model is the default.
func (a *AI) AISettings(ctx context.Context) (AISettings, error) {
	model, err := a.aiModel(ctx)
	if err != nil {
		return AISettings{}, err
	}
	level, err := a.access(ctx, 0)
	if err != nil {
		return AISettings{}, err
	}
	out := AISettings{Provider: ai.Provider, Model: model, ModelName: ai.ModelName(model), Models: ai.Models,
		Access: level, ServerAccess: []ServerAccess{}, AccessLevels: ai.AccessLevels}
	servers, err := a.store.ListServers(ctx)
	if err != nil {
		return AISettings{}, err
	}
	for _, srv := range servers {
		own, err := a.access(ctx, srv.ID)
		if err != nil {
			return AISettings{}, err
		}
		out.ServerAccess = append(out.ServerAccess, ServerAccess{ID: srv.ID, Name: srv.Name, Access: own})
	}
	if _, err := a.aiKey(); err == nil {
		out.HasKey = true
		if out.KeyHint, err = a.store.Setting(ctx, settingAIKeyHint); err != nil {
			return AISettings{}, err
		}
	}
	return out, nil
}

func (a *AI) aiModel(ctx context.Context) (string, error) {
	model, err := a.store.Setting(ctx, settingAIModel)
	if err != nil {
		return "", err
	}
	if model == "" {
		model = ai.DefaultModel
	}
	return model, nil
}

// access is how far the AI may reach when it is asked about serverID (0 for no server). The level is
// each server's own (the owner, 2026-12-11): raising it on one client's server raises it nowhere else,
// and a server starts at the strict level. A question about no server is at the strict level. Nothing
// saved, or a saved value that is not a level kakapo has built, is the strict level; a level that could
// not be read fails the ask.
func (a *AI) access(ctx context.Context, serverID int64) (ai.Access, error) {
	if serverID <= 0 {
		return ai.AccessStrict, nil
	}
	v, err := a.store.ServerAIAccess(ctx, serverID)
	if errors.Is(err, store.ErrNotFound) {
		return "", newError(KindNotFound, "server %d is not registered", serverID)
	}
	if err != nil {
		return "", err
	}
	if level := ai.Access(v); level.Built() {
		return level, nil
	}
	return ai.AccessStrict, nil
}

// SetAIAccess sets how far the AI may reach on one server. A level kakapo has not built is refused, so
// that a server never holds a level whose tools arrive later without anyone choosing them.
func (a *AI) SetAIAccess(ctx context.Context, serverID int64, level string) (AISettings, error) {
	want := ai.Access(strings.TrimSpace(level))
	if !want.Known() {
		return AISettings{}, newError(KindInvalid, "unknown access level %q", level)
	}
	if !want.Built() {
		return AISettings{}, newError(KindConflict, "%s is not built yet: the AI has nothing to do at that level. It stays at %s.", want.Name(), ai.AccessStrict.Name())
	}
	// The strict level is kept as nothing saved, which is what a server starts with.
	saved := string(want)
	if want == ai.AccessStrict {
		saved = ""
	}
	err := a.store.SetServerAIAccess(ctx, serverID, saved)
	if errors.Is(err, store.ErrNotFound) {
		return AISettings{}, newError(KindNotFound, "server %d is not registered", serverID)
	}
	if err != nil {
		return AISettings{}, err
	}
	return a.AISettings(ctx)
}

// aiKey reads the saved key; errNoAIKey when there is none.
func (a *AI) aiKey() (string, error) {
	if a.keys == nil {
		return "", errNoAIKey
	}
	key, err := a.keys.Key(ai.Provider)
	if err != nil || key == "" {
		return "", errNoAIKey
	}
	return key, nil
}

// SaveAIKey checks the key with Anthropic (free) and, only when it is accepted, stores it in
// Credential Manager and keeps its hint. A key that is not accepted changes nothing.
func (a *AI) SaveAIKey(ctx context.Context, key string) (AISettings, error) {
	key = strings.Join(strings.Fields(key), "") // a pasted key often brings a space or a line break
	if key == "" {
		return AISettings{}, newError(KindInvalid, "Paste your Anthropic API key.")
	}
	if a.keys == nil {
		return AISettings{}, newError(KindConflict, "This build cannot store an API key.")
	}
	model, err := a.aiModel(ctx)
	if err != nil {
		return AISettings{}, err
	}
	checkCtx, cancel := context.WithTimeout(ctx, aiCheckTimeout)
	defer cancel()
	if err := ai.NewClient(key, model, a.at).Check(checkCtx); err != nil {
		return AISettings{}, aiErr(err)
	}
	if err := a.keys.SetKey(ai.Provider, key); err != nil {
		return AISettings{}, newError(KindConflict, "Credential Manager did not store the key: %v", err)
	}
	if err := a.store.SetSetting(ctx, settingAIKeyHint, keyHint(key)); err != nil {
		return AISettings{}, err
	}
	return a.AISettings(ctx)
}

// RemoveAIKey deletes the key from Credential Manager, and its hint. AI is then off.
func (a *AI) RemoveAIKey(ctx context.Context) (AISettings, error) {
	if a.keys != nil {
		if err := a.keys.DeleteKey(ai.Provider); err != nil {
			return AISettings{}, newError(KindConflict, "Credential Manager did not delete the key: %v", err)
		}
	}
	if err := a.store.SetSetting(ctx, settingAIKeyHint, ""); err != nil {
		return AISettings{}, err
	}
	return a.AISettings(ctx)
}

// SetAIModel picks the model. With a key saved, the model is checked with it first (free), so a model
// the key cannot use is never saved.
func (a *AI) SetAIModel(ctx context.Context, model string) (AISettings, error) {
	if !ai.KnownModel(model) {
		return AISettings{}, newError(KindInvalid, "unknown model %q", model)
	}
	if key, err := a.aiKey(); err == nil {
		checkCtx, cancel := context.WithTimeout(ctx, aiCheckTimeout)
		defer cancel()
		if err := ai.NewClient(key, model, a.at).Check(checkCtx); err != nil {
			return AISettings{}, aiErr(err)
		}
	}
	if err := a.store.SetSetting(ctx, settingAIModel, model); err != nil {
		return AISettings{}, err
	}
	return a.AISettings(ctx)
}

// aiClient is the one way in for everything that calls the AI: a client only when a key is saved.
func (a *AI) aiClient(ctx context.Context) (*ai.Client, error) {
	key, err := a.aiKey()
	if err != nil {
		return nil, err
	}
	model, err := a.aiModel(ctx)
	if err != nil {
		return nil, err
	}
	return ai.NewClient(key, model, a.at), nil
}

// AITestMessage sends one short message with the saved key: the proof that a real request works end
// to end, which the free check does not give. It costs a little on the user's key.
func (a *AI) AITestMessage(ctx context.Context) (ai.Reply, error) {
	c, err := a.aiClient(ctx)
	if err != nil {
		return ai.Reply{}, err
	}
	ctx2, cancel := context.WithTimeout(ctx, aiAskTimeout)
	defer cancel()
	reply, err := c.Ask(ctx2, "You are the SQL agent inside kakapo, a portable SQL Server monitor.",
		"Reply with one short sentence confirming that kakapo can talk to you.", "low")
	call := store.AICall{Purpose: "test", Model: c.Model(), Rounds: 1, Answer: reply.Text,
		InputTokens: reply.InputTokens, OutputTokens: reply.OutputTokens}
	if reply.Model != "" {
		call.Model = reply.Model
	}
	if err != nil {
		call.Error = err.Error()
	}
	if logErr := a.store.LogAICall(ctx, call); logErr != nil && err == nil {
		return ai.Reply{}, logErr
	}
	if err != nil {
		return ai.Reply{}, aiErr(err)
	}
	return reply, nil
}

// --- Skills ---

// checkSkillPlace checks a scope's server and database: the server must be registered.
func (s *Service) checkSkillPlace(ctx context.Context, serverID int64, database string) error {
	if database != "" && serverID <= 0 {
		return newError(KindInvalid, "a database needs its server")
	}
	if database != "" {
		if err := checkSkillDatabase(database); err != nil {
			return err
		}
	}
	if serverID > 0 {
		if _, err := s.GetServer(ctx, serverID); err != nil {
			return err
		}
	}
	return nil
}

func checkSkillDatabase(name string) error {
	if strings.TrimSpace(name) == "" || len(name) > 128 {
		return newError(KindInvalid, "database name must be 1 to 128 characters")
	}
	return nil
}

// Skills returns the skills an ask about serverID and database would see (0 and "" for global only).
func (s *Service) Skills(ctx context.Context, serverID int64, database string) ([]domain.Skill, error) {
	if err := s.checkSkillPlace(ctx, serverID, database); err != nil {
		return nil, err
	}
	all, err := s.store.ListSkills(ctx)
	if err != nil {
		return nil, err
	}
	return domain.SkillsInScope(all, serverID, database), nil
}

// UploadSkill saves one SKILL.md document the user uploaded or pasted, into scope. A skill with the
// same name in that scope gets a new version.
func (s *Service) UploadSkill(ctx context.Context, text string, scope domain.SkillScope, serverID int64, database string) (domain.Skill, error) {
	k, err := domain.ParseSkill(text)
	if err != nil {
		return domain.Skill{}, newError(KindInvalid, "%v", err)
	}
	k.Scope, k.ServerID, k.Database, k.MadeBy, k.Note = scope, serverID, database, domain.SkillByYou, "uploaded"
	return s.saveSkill(ctx, k)
}

func (s *Service) saveSkill(ctx context.Context, k domain.Skill) (domain.Skill, error) {
	if err := domain.CheckSkillScope(k.Scope, k.ServerID, k.Database); err != nil {
		return domain.Skill{}, newError(KindInvalid, "%v", err)
	}
	if err := s.checkSkillPlace(ctx, k.ServerID, k.Database); err != nil {
		return domain.Skill{}, err
	}
	if err := domain.CheckSkill(k); err != nil {
		return domain.Skill{}, newError(KindInvalid, "%v", err)
	}
	return s.store.SaveSkill(ctx, k)
}

// Skill returns one skill with its SKILL.md text and history.
func (s *Service) Skill(ctx context.Context, id int64) (domain.SkillDetail, error) {
	k, versions, err := s.store.GetSkill(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return domain.SkillDetail{}, newError(KindNotFound, "there is no skill %d", id)
	}
	if err != nil {
		return domain.SkillDetail{}, err
	}
	return domain.SkillDetail{Skill: k, Text: domain.SkillText(k), Versions: versions}, nil
}

// RemoveSkill removes a skill; its history stays.
func (s *Service) RemoveSkill(ctx context.Context, id int64) error {
	err := s.store.RemoveSkill(ctx, id, domain.SkillByYou)
	if errors.Is(err, store.ErrNotFound) {
		return newError(KindNotFound, "there is no skill %d", id)
	}
	return err
}

// --- The SQL agent ---

// AgentAnswer is the agent's answer with what it used.
type AgentAnswer struct {
	ai.AskResult
	SkillsRead  []string       `json:"skillsRead"`
	SkillsSaved []domain.Skill `json:"skillsSaved"`
	// ChecksRead are the checks whose records the agent read, each by its title and card.
	ChecksRead []string `json:"checksRead"`
	// HistoryRead is what the agent read of kakapo's stored history of the server, in words for the person.
	HistoryRead []string `json:"historyRead"`
	// Statements are the statements the agent asked of the SQL Server, in order, each with what became
	// of it: the person is shown every one.
	Statements []domain.AgentStatementRun `json:"statements"`
	// Page is the title of the page the question was asked about; "" for none.
	Page string `json:"page"`
	// Conversation is the id of the kept conversation this answer belongs to; "" for a question on its own.
	Conversation string `json:"conversation"`
}

// The most of a page an ask may carry. A longer text is refused, never cut: half a page reads as the
// whole of it.
const (
	maxPageText  = 60000
	maxPageTitle = 200
)

// agentPage checks the page an ask came with and tidies it: no text is no page, a page has a title,
// and a title is one line. The title is kakapo's own name for the page ("Blocking", "Upkeep"), never an
// object's name: it is sent outside the marks the text is sent between.
func agentPage(p ai.Page) (ai.Page, error) {
	p.Title, p.Text = strings.Join(strings.Fields(p.Title), " "), strings.TrimSpace(p.Text)
	if p.Text == "" {
		return ai.Page{}, nil
	}
	if n := utf8.RuneCountInString(p.Text); n > maxPageText {
		return ai.Page{}, newError(KindInvalid, "This page's text is too long to send with a question: %d characters, and the most is %d. Ask about one part of it.", n, maxPageText)
	}
	if p.Title == "" {
		return ai.Page{}, newError(KindInvalid, "A page sent with a question needs its title.")
	}
	if utf8.RuneCountInString(p.Title) > maxPageTitle {
		return ai.Page{}, newError(KindInvalid, "The page's title is too long: the most is %d characters.", maxPageTitle)
	}
	return p, nil
}

// The question kakapo asks for the person who presses "Explain this page".
const explainQuestion = "Explain this page in plain words: what it shows, what matters most on it, and what to do next."

// AgentAsk is one question to the SQL agent.
type AgentAsk struct {
	Question string `json:"question"`
	// Server and Database are what the question is about (0 and "" for no server): they pick the
	// skills the agent may read and what "this server" and "this database" mean.
	Server   int64  `json:"server"`
	Database string `json:"database"`
	// Page is the page of kakapo the person asks about, as the text kakapo wrote for it (a Copy text)
	// and the screen hands back; left out for none. Nothing is read for it: the agent sees what the
	// person sees. A page's text names the server, the database and what is on them, and it leaves the
	// machine.
	Page ai.Page `json:"page"`
	// Explain asks explainQuestion about Page instead of a question the person typed.
	Explain bool `json:"explain"`
	// Conversation is "" for a question on its own, "new" to start a conversation kakapo keeps, or
	// the id of a kept one to go on with it.
	Conversation string `json:"conversation"`
	// Run is the id of the statement the agent proposed in this conversation and the person now
	// allows, instead of a question: kakapo runs it and hands the agent what it returned. Only the id
	// comes from the page; the statement is the one kakapo kept.
	Run string `json:"run"`
}

// AskAgent asks the SQL agent one question on its own and waits for the whole answer: what the
// Skills screen does.
func (a *AI) AskAgent(ctx context.Context, question string, serverID int64, database string, page ai.Page) (AgentAnswer, error) {
	return a.Ask(ctx, AgentAsk{Question: question, Server: serverID, Database: database, Page: page}, nil)
}

// AgentEvent is one thing whoever asked is told while the agent answers.
type AgentEvent struct {
	// Type is "text" (Text is the next piece of the answer), "reset" (the text so far was a note
	// before a tool call, not the answer: drop it) or "step" (Text says what the agent is doing).
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// Ask asks the SQL agent a question: on its own, or as the next one of a conversation (conversation.go).
// The agent has the skills of in.Server and in.Database and kakapo's own record of its checks, and,
// where it cannot save a skill, the case file's history of that place (ai_history.go). Without a page
// it is told only "this server" and "this database", though the history it reads can name them. Each ask writes one ai_call row, which
// keeps a page's title and size and never its text. The answer carries what was done even when err is
// set, so a skill saved before a failure is still reported. tell, when it is not nil, is told the
// answer as it is written and what the agent does on the way; the answer returned is the whole of it
// either way.
func (a *AI) Ask(ctx context.Context, in AgentAsk, tell func(AgentEvent)) (AgentAnswer, error) {
	out := AgentAnswer{SkillsRead: []string{}, SkillsSaved: []domain.Skill{}, ChecksRead: []string{}, HistoryRead: []string{},
		Statements: []domain.AgentStatementRun{}}
	question := strings.TrimSpace(in.Question)
	if in.Explain {
		question = explainQuestion
	}
	allowing := strings.TrimSpace(in.Run)
	if allowing != "" {
		if in.Conversation == "" || in.Conversation == newConversation {
			return out, newError(KindInvalid, "A statement is allowed in the conversation that proposed it.")
		}
		// Nothing rides along with the person's yes: kakapo's own words, and no page.
		question, in.Explain, in.Page = allowedQuestion, false, ai.Page{}
	}
	if question == "" {
		return out, newError(KindInvalid, "Type a question for the agent.")
	}
	if len(question) > 8000 {
		return out, newError(KindInvalid, "Keep the question under 8,000 characters.")
	}
	page, err := agentPage(in.Page)
	if err != nil {
		return out, err
	}
	if in.Explain && page.Text == "" {
		return out, newError(KindInvalid, "There is no page to explain.")
	}
	out.Page = page.Title
	level, err := a.access(ctx, in.Server)
	if err != nil {
		return out, err
	}
	c, err := a.aiClient(ctx)
	if err != nil {
		return out, err
	}
	conv, err := a.conversationFor(ctx, in, level, page.Text != "")
	if err != nil {
		return out, err
	}
	if !conv.busy.TryLock() {
		return out, newError(KindConflict, "The agent is still answering the last question of this conversation.")
	}
	defer conv.busy.Unlock()
	if conv.said.Asks() >= maxConversationAsks || conv.said.Tokens() > maxConversationTokens {
		return out, newError(KindConflict, "This conversation is as long as kakapo keeps one. Start a new one.")
	}
	// A page the conversation was last sent is not sent again: it is in what was said already.
	sent := page
	if page == conv.lastPage {
		sent = ai.Page{}
	}
	// The statement put to the person is answered by this ask: run when this ask allows it, dropped
	// when it is anything else. Everything that can refuse the ask has done so before anything runs.
	var read ai.Read
	waiting := conv.pending
	switch {
	case allowing != "":
		if waiting == nil || waiting.id != allowing {
			return out, newError(KindConflict, "That statement is no longer waiting: a later question took its place. Ask again if you still want it read.")
		}
		rows, run := a.runner.RunAllowedStatement(ctx, conv.serverID, conv.database, waiting.sql)
		out.Statements = append(out.Statements, run)
		if run.Outcome != domain.AgentRan {
			conv.pending = nil
			return out, newError(KindConflict, "The statement did not run: %s", run.Reason)
		}
		read = ai.Read{Statement: run.SQL, Text: domain.AgentRowsText(rows)}
	case waiting != nil:
		conv.pending = nil
		a.noteStatement(ctx, conv, waiting.sql, domain.AgentLapsed)
	}
	use := &agentUse{schema: conv.schemaRule(in.Conversation != "")}
	progress := ai.Progress{}
	if tell != nil {
		use.tell = func(doing string) { tell(AgentEvent{Type: "step", Text: doing}) }
		progress.Text = func(piece string) { tell(AgentEvent{Type: "text", Text: piece}) }
		progress.Reset = func() { tell(AgentEvent{Type: "reset"}) }
	}
	askCtx, cancel := context.WithTimeout(ctx, aiAskTimeout)
	defer cancel()
	res, err := c.Agent(askCtx, ai.AskInput{
		Question:     question,
		Context:      conv.context,
		Tools:        conv.tools(a.reach, use),
		Page:         sent,
		Read:         read,
		Conversation: &conv.said,
		Progress:     progress,
	})
	out.AskResult = res
	out.SkillsRead = append(out.SkillsRead, use.skillsRead...)
	out.SkillsSaved = append(out.SkillsSaved, use.skillsSaved...)
	out.ChecksRead = append(out.ChecksRead, use.checksRead...)
	out.HistoryRead = append(out.HistoryRead, use.historyRead...)
	out.Statements = append(out.Statements, use.statements...)
	if err == nil {
		if sent.Text != "" {
			conv.lastPage = page
		}
		out.Conversation = a.keep(in.Conversation, conv)
		// What the agent put to the person in this ask now waits; a statement that was run is done. When
		// the ask failed nothing changes: a statement that ran stays allowed for another Run.
		conv.pending = use.asked
	}

	call := store.AICall{Purpose: "agent", Model: res.Model, ServerID: in.Server, Database: in.Database, Rounds: res.Rounds,
		InputTokens: res.InputTokens, OutputTokens: res.OutputTokens, SkillsRead: out.SkillsRead,
		Question: question, Answer: res.Answer, Access: string(level), ChecksRead: out.ChecksRead,
		PageTitle: page.Title, PageChars: utf8.RuneCountInString(sent.Text), HistoryRead: out.HistoryRead}
	for _, k := range out.SkillsSaved {
		call.SkillsSaved = append(call.SkillsSaved, k.Name)
	}
	if err != nil {
		call.Error = err.Error()
	}
	if logErr := a.store.LogAICall(ctx, call); logErr != nil && err == nil {
		return out, logErr
	}
	if err != nil {
		return out, aiErr(err)
	}
	return out, nil
}

// DeclineStatement is the person's no to the statement the agent proposed in a conversation: it is
// dropped and the case file notes it. A statement that is no longer waiting is nothing to decline.
func (a *AI) DeclineStatement(ctx context.Context, conversationID, statementID string) error {
	a.mu.Lock()
	conv, ok := a.kept[conversationID]
	a.mu.Unlock()
	if !ok {
		return newError(KindNotFound, "kakapo no longer has this conversation: it keeps one only while it runs. Start a new one.")
	}
	if !conv.busy.TryLock() {
		return newError(KindConflict, "The agent is still answering the last question of this conversation.")
	}
	defer conv.busy.Unlock()
	if waiting := conv.pending; waiting != nil && waiting.id == statementID {
		conv.pending = nil
		a.noteStatement(ctx, conv, waiting.sql, domain.AgentDeclined)
	}
	return nil
}

// noteStatement keeps in the case file what became of a statement that was put to the person and did
// not run. Best effort: nothing ran and nothing is passed on, so a note that fails stops nothing.
func (a *AI) noteStatement(ctx context.Context, conv *conversation, statement, outcome string) {
	logCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	_ = a.store.LogAIStatement(logCtx, store.AIStatement{ServerID: conv.serverID, Database: conv.database, Statement: statement, Outcome: outcome})
}

// aiErr turns the AI's own failures (Anthropic refused, could not be reached, Claude declined) into
// KindUnreachable; anything else passes as it is.
func aiErr(err error) error {
	var ae *ai.Error
	if errors.As(err, &ae) {
		return newError(KindUnreachable, "%s", ae.Msg)
	}
	return err
}

// keyHint is enough of the key to recognise it: its start and its last four characters.
func keyHint(key string) string {
	if len(key) < 16 {
		return "…" + key[max(0, len(key)-2):]
	}
	return key[:7] + "…" + key[len(key)-4:]
}
