package service

import (
	"context"
	"errors"
	"strings"
	"time"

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
	store *store.Store
	keys  cred.KeyStore
	reach AgentReach
	// at is where the client calls: Anthropic, always. Only the tests set it, to a stand-in server.
	at ai.Endpoint
}

// NewAI builds the AI on the case file st, with its key in keys (main passes Credential Manager) and
// reach as everything of kakapo its tools can get to (main passes the Service).
func NewAI(st *store.Store, keys cred.KeyStore, reach AgentReach) *AI {
	return &AI{store: st, keys: keys, reach: reach}
}

// AISettings is what the AI screen shows. It never carries the key.
type AISettings struct {
	Provider  string     `json:"provider"`
	HasKey    bool       `json:"hasKey"`
	KeyHint   string     `json:"keyHint,omitempty"`
	Model     string     `json:"model"`
	ModelName string     `json:"modelName"`
	Models    []ai.Model `json:"models"`
}

var errNoAIKey = newError(KindConflict, "No Anthropic API key is saved. Add one on the AI screen.")

// AISettings returns the AI settings. Before any setup there is no key and the model is the default.
func (a *AI) AISettings(ctx context.Context) (AISettings, error) {
	model, err := a.aiModel(ctx)
	if err != nil {
		return AISettings{}, err
	}
	out := AISettings{Provider: ai.Provider, Model: model, ModelName: ai.ModelName(model), Models: ai.Models}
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
}

// AskAgent asks the SQL agent one question, with the skills of serverID and database (0 and "" for
// global only). The agent may save skills; each ask writes one ai_call row. Nothing that names the
// server leaves the machine: the agent is told "this server" and "this database". The answer carries
// what was done even when err is set, so a skill saved before a failure is still reported.
func (a *AI) AskAgent(ctx context.Context, question string, serverID int64, database string) (AgentAnswer, error) {
	out := AgentAnswer{SkillsRead: []string{}, SkillsSaved: []domain.Skill{}}
	question = strings.TrimSpace(question)
	if question == "" {
		return out, newError(KindInvalid, "Type a question for the agent.")
	}
	if len(question) > 8000 {
		return out, newError(KindInvalid, "Keep the question under 8,000 characters.")
	}
	skills, err := a.reach.Skills(ctx, serverID, database)
	if err != nil {
		return out, err
	}
	c, err := a.aiClient(ctx)
	if err != nil {
		return out, err
	}
	use := &agentUse{}
	in := ai.AskInput{
		Question: question,
		Context:  domain.SkillCatalogue(skills, serverID > 0, database != ""),
		Tools:    agentTools(a.reach, serverID, database, skills, use),
	}
	askCtx, cancel := context.WithTimeout(ctx, aiAskTimeout)
	defer cancel()
	res, err := c.Agent(askCtx, in)
	out.AskResult = res
	out.SkillsRead = append(out.SkillsRead, use.skillsRead...)
	out.SkillsSaved = append(out.SkillsSaved, use.skillsSaved...)

	call := store.AICall{Purpose: "agent", Model: res.Model, ServerID: serverID, Database: database, Rounds: res.Rounds,
		InputTokens: res.InputTokens, OutputTokens: res.OutputTokens, SkillsRead: out.SkillsRead,
		Question: question, Answer: res.Answer}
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
