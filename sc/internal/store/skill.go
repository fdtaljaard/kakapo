package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"sqlmonitor/internal/domain"
)

// The SQL agent's skills (docs/phase5y-contract.md). Kept insert-only: every change is a new row of
// skill_version, the latest row of a skill is the skill, and a removed skill is a last row marked
// removed, so its history stays.

// latestFrom is the latest version of every skill that is not removed.
const latestFrom = ` FROM (SELECT *, row_number() OVER (PARTITION BY skill_id ORDER BY id DESC) AS n,
	         count(*) OVER (PARTITION BY skill_id) AS n_versions FROM skill_version)
	 WHERE n = 1 AND NOT removed`

const latestSkills = `SELECT skill_id, scope, coalesce(server_id, 0), coalesce(db_name, ''), name, description, body,
	  coalesce(extra, ''), made_by, coalesce(note, ''), n_versions, created_at` + latestFrom

func scanSkill(sc interface{ Scan(...any) error }) (domain.Skill, error) {
	var k domain.Skill
	var scope string
	err := sc.Scan(&k.ID, &scope, &k.ServerID, &k.Database, &k.Name, &k.Description, &k.Body, &k.Extra,
		&k.MadeBy, &k.Note, &k.Version, &k.UpdatedAt)
	k.Scope = domain.SkillScope(scope)
	k.UpdatedAt = k.UpdatedAt.UTC()
	return k, err
}

// ListSkills returns every skill, as its latest version, in every scope. Removed skills are left out.
func (s *Store) ListSkills(ctx context.Context) ([]domain.Skill, error) {
	rows, err := s.db.QueryContext(ctx, latestSkills+` ORDER BY skill_id`)
	if err != nil {
		return nil, fmt.Errorf("list skills: %w", err)
	}
	defer rows.Close()
	out := []domain.Skill{}
	for rows.Next() {
		k, err := scanSkill(rows)
		if err != nil {
			return nil, fmt.Errorf("list skills: %w", err)
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// GetSkill returns one skill and its history, newest first; ErrNotFound when it is not there or was
// removed.
func (s *Store) GetSkill(ctx context.Context, id int64) (domain.Skill, []domain.SkillVersion, error) {
	k, err := scanSkill(s.db.QueryRowContext(ctx, latestSkills+` AND skill_id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Skill{}, nil, ErrNotFound
	}
	if err != nil {
		return domain.Skill{}, nil, fmt.Errorf("read skill %d: %w", id, err)
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT row_number() OVER (ORDER BY id), made_by, coalesce(note, ''), removed, created_at
		 FROM skill_version WHERE skill_id = ? ORDER BY id DESC`, id)
	if err != nil {
		return domain.Skill{}, nil, fmt.Errorf("read skill %d: %w", id, err)
	}
	defer rows.Close()
	var versions []domain.SkillVersion
	for rows.Next() {
		var v domain.SkillVersion
		if err := rows.Scan(&v.Version, &v.MadeBy, &v.Note, &v.Removed, &v.CreatedAt); err != nil {
			return domain.Skill{}, nil, fmt.Errorf("read skill %d: %w", id, err)
		}
		v.CreatedAt = v.CreatedAt.UTC()
		versions = append(versions, v)
	}
	return k, versions, rows.Err()
}

// SaveSkill writes a skill: a new version of the skill with the same name in the same scope when
// there is one, a new skill otherwise. Its fields must already be checked (domain.CheckSkill and
// domain.CheckSkillScope).
func (s *Store) SaveSkill(ctx context.Context, k domain.Skill) (domain.Skill, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var id int64
	err := s.db.QueryRowContext(ctx,
		`SELECT skill_id`+latestFrom+`
		 AND scope = ? AND coalesce(server_id, 0) = ? AND lower(coalesce(db_name, '')) = lower(?) AND name = ?`,
		string(k.Scope), k.ServerID, k.Database, k.Name).Scan(&id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if err := s.db.QueryRowContext(ctx, `SELECT nextval('seq_skill')`).Scan(&id); err != nil {
			return domain.Skill{}, fmt.Errorf("save skill %s: %w", k.Name, err)
		}
	case err != nil:
		return domain.Skill{}, fmt.Errorf("save skill %s: %w", k.Name, err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO skill_version (skill_id, scope, server_id, db_name, name, description, body, extra, made_by, note, removed, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, false, ?)`,
		id, string(k.Scope), nullID(k.ServerID), nullIfEmpty(k.Database), k.Name, k.Description, k.Body,
		nullIfEmpty(k.Extra), k.MadeBy, nullIfEmpty(k.Note), now); err != nil {
		return domain.Skill{}, fmt.Errorf("save skill %s: %w", k.Name, err)
	}
	saved, err := scanSkill(s.db.QueryRowContext(ctx, latestSkills+` AND skill_id = ?`, id))
	if err != nil {
		return domain.Skill{}, fmt.Errorf("save skill %s: %w", k.Name, err)
	}
	return saved, nil
}

// RemoveSkill removes a skill as a last version marked removed; ErrNotFound when it is not there.
func (s *Store) RemoveSkill(ctx context.Context, id int64, madeBy string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*)`+latestFrom+` AND skill_id = ?`, id).Scan(&n); err != nil {
		return fmt.Errorf("remove skill %d: %w", id, err)
	}
	if n == 0 {
		return ErrNotFound
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO skill_version (skill_id, scope, server_id, db_name, name, description, body, extra, made_by, note, removed, created_at)
		 SELECT skill_id, scope, server_id, db_name, name, description, body, extra, ?, 'removed', true, ?
		 FROM skill_version WHERE skill_id = ? ORDER BY id DESC LIMIT 1`,
		madeBy, time.Now().UTC().Truncate(time.Second), id); err != nil {
		return fmt.Errorf("remove skill %d: %w", id, err)
	}
	return nil
}

// AICall is one call to the AI, as the case file keeps it. It never holds a key.
type AICall struct {
	Purpose      string // "agent", "test"
	Model        string
	ServerID     int64
	Database     string
	Rounds       int
	InputTokens  int64
	OutputTokens int64
	SkillsRead   []string
	SkillsSaved  []string
	Question     string
	Answer       string
	Error        string
	// Access is the access level the ask ran at; "" for a call that is not an ask.
	Access string
	// ChecksRead are the checks whose records the agent read, each by its title and card.
	ChecksRead []string
	// PageTitle and PageChars are the page the ask was about: its title and the size of the text sent.
	// The text is not kept.
	PageTitle string
	PageChars int
	// HistoryRead is what the agent read of kakapo's stored history of the server, as the answer says it.
	HistoryRead []string
}

// LogAICall writes one row of ai_call.
func (s *Store) LogAICall(ctx context.Context, c AICall) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO ai_call (called_at, purpose, model, server_id, db_name, rounds, input_tokens, output_tokens,
		   skills_read, skills_saved, question, answer, error, access, checks_read, page_title, page_chars, history_read)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		time.Now().UTC().Truncate(time.Second), c.Purpose, c.Model, nullID(c.ServerID), nullIfEmpty(c.Database), c.Rounds,
		c.InputTokens, c.OutputTokens, nullIfEmpty(strings.Join(c.SkillsRead, ",")), nullIfEmpty(strings.Join(c.SkillsSaved, ",")),
		nullIfEmpty(c.Question), nullIfEmpty(c.Answer), nullIfEmpty(c.Error), nullIfEmpty(c.Access),
		nullIfEmpty(strings.Join(c.ChecksRead, "\n")), nullIfEmpty(c.PageTitle), nullID(int64(c.PageChars)),
		nullIfEmpty(strings.Join(c.HistoryRead, "\n"))); err != nil {
		return fmt.Errorf("log AI call: %w", err)
	}
	return nil
}

// AICalls returns the AI calls, oldest first.
func (s *Store) AICalls(ctx context.Context) ([]AICall, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT purpose, model, coalesce(server_id, 0), coalesce(db_name, ''), rounds, input_tokens, output_tokens,
		   coalesce(skills_read, ''), coalesce(skills_saved, ''), coalesce(question, ''), coalesce(answer, ''), coalesce(error, ''),
		   coalesce(access, ''), coalesce(checks_read, ''), coalesce(page_title, ''), coalesce(page_chars, 0),
		   coalesce(history_read, '')
		 FROM ai_call ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("read AI calls: %w", err)
	}
	defer rows.Close()
	var out []AICall
	for rows.Next() {
		var c AICall
		var read, saved, checks, history string
		if err := rows.Scan(&c.Purpose, &c.Model, &c.ServerID, &c.Database, &c.Rounds, &c.InputTokens, &c.OutputTokens,
			&read, &saved, &c.Question, &c.Answer, &c.Error, &c.Access, &checks, &c.PageTitle, &c.PageChars, &history); err != nil {
			return nil, fmt.Errorf("read AI calls: %w", err)
		}
		if checks != "" {
			c.ChecksRead = strings.Split(checks, "\n")
		}
		if history != "" {
			c.HistoryRead = strings.Split(history, "\n")
		}
		if read != "" {
			c.SkillsRead = strings.Split(read, ",")
		}
		if saved != "" {
			c.SkillsSaved = strings.Split(saved, ",")
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}
