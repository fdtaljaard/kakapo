package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"sqlmonitor/internal/ai"
	"sqlmonitor/internal/cred"
	"sqlmonitor/internal/domain"
	"sqlmonitor/internal/store"
)

// The AI (docs/phase5y-contract.md): the provider key, the model, the SQL agent and its skills. The
// key lives in Credential Manager and goes no further than the client this file makes: it is never
// written to the data file, the log, or an answer to the browser. The data file keeps the model and
// the key's hint.

const (
	settingAIModel   = "ai.anthropic.model"
	settingAIKeyHint = "ai.anthropic.key_hint"

	aiCheckTimeout = 30 * time.Second
	aiAskTimeout   = 5 * time.Minute
)

// aiConfig is the AI's key store and, for the tests, options for every client (a stand-in server).
type aiConfig struct {
	keys  cred.KeyStore
	extra []option.RequestOption
}

// SetAI gives the service its key store; main passes Credential Manager, the tests a map and a
// stand-in Anthropic server.
func (s *Service) SetAI(keys cred.KeyStore, extra ...option.RequestOption) {
	s.ai = aiConfig{keys: keys, extra: extra}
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
func (s *Service) AISettings(ctx context.Context) (AISettings, error) {
	model, err := s.aiModel(ctx)
	if err != nil {
		return AISettings{}, err
	}
	out := AISettings{Provider: ai.Provider, Model: model, ModelName: ai.ModelName(model), Models: ai.Models}
	if _, err := s.aiKey(); err == nil {
		out.HasKey = true
		if out.KeyHint, err = s.store.Setting(ctx, settingAIKeyHint); err != nil {
			return AISettings{}, err
		}
	}
	return out, nil
}

func (s *Service) aiModel(ctx context.Context) (string, error) {
	model, err := s.store.Setting(ctx, settingAIModel)
	if err != nil {
		return "", err
	}
	if model == "" {
		model = ai.DefaultModel
	}
	return model, nil
}

// aiKey reads the saved key; errNoAIKey when there is none.
func (s *Service) aiKey() (string, error) {
	if s.ai.keys == nil {
		return "", errNoAIKey
	}
	key, err := s.ai.keys.Key(ai.Provider)
	if err != nil || key == "" {
		return "", errNoAIKey
	}
	return key, nil
}

// SaveAIKey checks the key with Anthropic (free) and, only when it is accepted, stores it in
// Credential Manager and keeps its hint. A key that is not accepted changes nothing.
func (s *Service) SaveAIKey(ctx context.Context, key string) (AISettings, error) {
	key = strings.Join(strings.Fields(key), "") // a pasted key often brings a space or a line break
	if key == "" {
		return AISettings{}, newError(KindInvalid, "Paste your Anthropic API key.")
	}
	if s.ai.keys == nil {
		return AISettings{}, newError(KindConflict, "This build cannot store an API key.")
	}
	model, err := s.aiModel(ctx)
	if err != nil {
		return AISettings{}, err
	}
	checkCtx, cancel := context.WithTimeout(ctx, aiCheckTimeout)
	defer cancel()
	if err := ai.NewClient(key, model, s.ai.extra...).Check(checkCtx); err != nil {
		return AISettings{}, aiErr(err)
	}
	if err := s.ai.keys.SetKey(ai.Provider, key); err != nil {
		return AISettings{}, newError(KindConflict, "Credential Manager did not store the key: %v", err)
	}
	if err := s.store.SetSetting(ctx, settingAIKeyHint, keyHint(key)); err != nil {
		return AISettings{}, err
	}
	return s.AISettings(ctx)
}

// RemoveAIKey deletes the key from Credential Manager, and its hint. AI is then off.
func (s *Service) RemoveAIKey(ctx context.Context) (AISettings, error) {
	if s.ai.keys != nil {
		if err := s.ai.keys.DeleteKey(ai.Provider); err != nil {
			return AISettings{}, newError(KindConflict, "Credential Manager did not delete the key: %v", err)
		}
	}
	if err := s.store.SetSetting(ctx, settingAIKeyHint, ""); err != nil {
		return AISettings{}, err
	}
	return s.AISettings(ctx)
}

// SetAIModel picks the model. With a key saved, the model is checked with it first (free), so a model
// the key cannot use is never saved.
func (s *Service) SetAIModel(ctx context.Context, model string) (AISettings, error) {
	if !ai.KnownModel(model) {
		return AISettings{}, newError(KindInvalid, "unknown model %q", model)
	}
	if key, err := s.aiKey(); err == nil {
		checkCtx, cancel := context.WithTimeout(ctx, aiCheckTimeout)
		defer cancel()
		if err := ai.NewClient(key, model, s.ai.extra...).Check(checkCtx); err != nil {
			return AISettings{}, aiErr(err)
		}
	}
	if err := s.store.SetSetting(ctx, settingAIModel, model); err != nil {
		return AISettings{}, err
	}
	return s.AISettings(ctx)
}

// aiClient is the one way in for everything that calls the AI: a client only when a key is saved.
func (s *Service) aiClient(ctx context.Context) (*ai.Client, error) {
	key, err := s.aiKey()
	if err != nil {
		return nil, err
	}
	model, err := s.aiModel(ctx)
	if err != nil {
		return nil, err
	}
	return ai.NewClient(key, model, s.ai.extra...), nil
}

// AITestMessage sends one short message with the saved key: the proof that a real request works end
// to end, which the free check does not give. It costs a little on the user's key.
func (s *Service) AITestMessage(ctx context.Context) (ai.Reply, error) {
	c, err := s.aiClient(ctx)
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
	if logErr := s.store.LogAICall(ctx, call); logErr != nil && err == nil {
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

// AskAgent asks the SQL agent one question, with the skills of serverID and database (0 and "" for
// global only). The agent may save skills; each ask writes one ai_call row. Nothing that names the
// server leaves the machine: the agent is told "this server" and "this database".
func (s *Service) AskAgent(ctx context.Context, question string, serverID int64, database string) (ai.AskResult, error) {
	question = strings.TrimSpace(question)
	if question == "" {
		return ai.AskResult{}, newError(KindInvalid, "Type a question for the agent.")
	}
	if len(question) > 8000 {
		return ai.AskResult{}, newError(KindInvalid, "Keep the question under 8,000 characters.")
	}
	skills, err := s.Skills(ctx, serverID, database)
	if err != nil {
		return ai.AskResult{}, err
	}
	c, err := s.aiClient(ctx)
	if err != nil {
		return ai.AskResult{}, err
	}
	in := ai.AskInput{
		Question: question, Skills: skills, OnServer: serverID > 0, OnDatabase: database != "",
		Save: func(ctx context.Context, d ai.SkillDraft) (domain.Skill, error) {
			k := domain.Skill{
				Name: strings.TrimSpace(d.Name), Description: strings.Join(strings.Fields(d.Description), " "),
				Body: strings.TrimSpace(d.Body), Scope: d.Scope, MadeBy: domain.SkillByAgent, Note: strings.TrimSpace(d.Note),
			}
			switch d.Scope {
			case domain.SkillServer:
				k.ServerID = serverID
			case domain.SkillDatabase:
				k.ServerID, k.Database = serverID, database
			}
			return s.saveSkill(ctx, k)
		},
	}
	askCtx, cancel := context.WithTimeout(ctx, aiAskTimeout)
	defer cancel()
	res, err := c.Agent(askCtx, in)

	call := store.AICall{Purpose: "agent", Model: res.Model, ServerID: serverID, Database: database, Rounds: res.Rounds,
		InputTokens: res.InputTokens, OutputTokens: res.OutputTokens, SkillsRead: res.SkillsRead,
		Question: question, Answer: res.Answer}
	for _, k := range res.SkillsSaved {
		call.SkillsSaved = append(call.SkillsSaved, k.Name)
	}
	if err != nil {
		call.Error = err.Error()
	}
	if logErr := s.store.LogAICall(ctx, call); logErr != nil && err == nil {
		return res, logErr
	}
	if err != nil {
		return res, aiErr(err)
	}
	return res, nil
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
