package domain

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Skills (docs/phase5y-contract.md): what the SQL agent knows that kakapo's checks cannot, kept as
// SKILL.md-style documents (a short YAML header with name and description, then Markdown) in one of
// three scopes. This file is the pure part: reading and writing the format, checking it, and choosing
// the skills one scope sees.

// SkillScope is where a skill applies.
type SkillScope string

const (
	SkillGlobal   SkillScope = "global"   // any server: how the user works, what they know
	SkillServer   SkillScope = "server"   // one SQL Server instance
	SkillDatabase SkillScope = "database" // one database on one instance
)

// Who made a version of a skill.
const (
	SkillByYou   = "you"   // uploaded or pasted by the user
	SkillByAgent = "agent" // written by the SQL agent as it learned
)

// Limits of a skill, from the SKILL.md convention.
const (
	SkillNameMax        = 64
	SkillDescriptionMax = 1024
	SkillBodyMax        = 32 * 1024
)

// Skill is the latest version of a skill.
type Skill struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Body        string     `json:"body"`
	Extra       string     `json:"extra,omitempty"` // header lines other than name and description, kept as they came
	Scope       SkillScope `json:"scope"`
	ServerID    int64      `json:"serverId,omitempty"`
	Database    string     `json:"database,omitempty"`
	MadeBy      string     `json:"madeBy"`
	Note        string     `json:"note,omitempty"`
	Version     int        `json:"version"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// SkillVersion is one entry of a skill's history.
type SkillVersion struct {
	Version   int       `json:"version"`
	MadeBy    string    `json:"madeBy"`
	Note      string    `json:"note,omitempty"`
	Removed   bool      `json:"removed"`
	CreatedAt time.Time `json:"createdAt"`
}

// SkillDetail is a skill with its SKILL.md text and its history, newest first.
type SkillDetail struct {
	Skill
	Text     string         `json:"text"`
	Versions []SkillVersion `json:"versions"`
}

var skillNameRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// CheckSkillName says what is wrong with a skill's name, or nil.
func CheckSkillName(name string) error {
	switch {
	case name == "":
		return errors.New("the skill has no name: add a line such as \"name: month-end-load\" to its header")
	case len(name) > SkillNameMax:
		return fmt.Errorf("the skill's name is longer than %d characters", SkillNameMax)
	case !skillNameRe.MatchString(name):
		return fmt.Errorf("the skill's name %q must be lowercase letters and digits joined by hyphens, such as month-end-load", name)
	}
	return nil
}

// CheckSkill checks a skill's name, description and body.
func CheckSkill(k Skill) error {
	if err := CheckSkillName(k.Name); err != nil {
		return err
	}
	switch {
	case strings.TrimSpace(k.Description) == "":
		return errors.New("the skill has no description: say in one sentence when it applies")
	case utf8.RuneCountInString(k.Description) > SkillDescriptionMax:
		return fmt.Errorf("the skill's description is longer than %d characters", SkillDescriptionMax)
	case strings.TrimSpace(k.Body) == "":
		return errors.New("the skill has no text below its header")
	case len(k.Body) > SkillBodyMax:
		return fmt.Errorf("the skill's text is longer than %d KB: split it into two skills", SkillBodyMax/1024)
	}
	return nil
}

// CheckSkillScope checks a scope with its server and database.
func CheckSkillScope(scope SkillScope, serverID int64, database string) error {
	switch scope {
	case SkillGlobal:
		if serverID != 0 || database != "" {
			return errors.New("a global skill belongs to no server or database")
		}
	case SkillServer:
		if serverID <= 0 || database != "" {
			return errors.New("a server skill needs a server and no database")
		}
	case SkillDatabase:
		if serverID <= 0 || database == "" {
			return errors.New("a database skill needs a server and a database")
		}
	default:
		return fmt.Errorf("unknown skill scope %q: use global, server or database", scope)
	}
	return nil
}

// ParseSkill reads a SKILL.md document: a header between two "---" lines with name and description,
// then the body. Header values may be quoted, or folded onto indented lines after ">" or "|".
func ParseSkill(text string) (Skill, error) {
	text = strings.TrimPrefix(strings.ReplaceAll(text, "\r\n", "\n"), "\ufeff")
	lines := strings.Split(text, "\n")
	start := 0
	for start < len(lines) && strings.TrimSpace(lines[start]) == "" {
		start++
	}
	if start == len(lines) || strings.TrimSpace(lines[start]) != "---" {
		return Skill{}, errors.New("a skill starts with a header between two \"---\" lines, holding its name and description")
	}
	end := -1
	for i := start + 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return Skill{}, errors.New("the skill's header has no closing \"---\" line")
	}

	var k Skill
	var extra []string
	header := lines[start+1 : end]
	for i := 0; i < len(header); i++ {
		line := header[i]
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			extra = append(extra, line)
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		// A folded or literal block: the indented lines that follow.
		block := value == ">" || value == "|" || value == ">-" || value == "|-"
		var cont, raw []string
		for i+1 < len(header) && (strings.HasPrefix(header[i+1], " ") || strings.HasPrefix(header[i+1], "\t") || strings.TrimSpace(header[i+1]) == "") {
			i++
			raw = append(raw, header[i])
			cont = append(cont, strings.TrimSpace(header[i]))
		}
		if block {
			sep := " "
			if strings.HasPrefix(value, "|") {
				sep = "\n"
			}
			value = strings.TrimSpace(strings.Join(cont, sep))
		} else if len(cont) > 0 {
			value = strings.TrimSpace(value + " " + strings.Join(cont, " "))
		}
		value = unquote(value)
		switch key {
		case "name":
			k.Name = value
		case "description":
			k.Description = value
		default:
			// kept whole, as it came, multi-line values included
			extra = append(append(extra, line), raw...)
		}
	}
	k.Extra = strings.Join(extra, "\n")
	k.Body = strings.TrimSpace(strings.Join(lines[end+1:], "\n"))
	k.Name = strings.TrimSpace(k.Name)
	k.Description = strings.Join(strings.Fields(k.Description), " ")
	if err := CheckSkill(k); err != nil {
		return Skill{}, err
	}
	return k, nil
}

func unquote(v string) string {
	if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
		inner := v[1 : len(v)-1]
		if v[0] == '"' {
			inner = strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(inner)
		} else {
			inner = strings.ReplaceAll(inner, "''", "'")
		}
		return inner
	}
	return v
}

// SkillText writes a skill as a SKILL.md document.
func SkillText(k Skill) string {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("name: " + k.Name + "\n")
	b.WriteString("description: " + quoteIfNeeded(k.Description) + "\n")
	if k.Extra != "" {
		b.WriteString(k.Extra + "\n")
	}
	b.WriteString("---\n")
	b.WriteString(k.Body)
	b.WriteString("\n")
	return b.String()
}

// quoteIfNeeded quotes a header value that YAML would otherwise misread.
func quoteIfNeeded(v string) string {
	if v == "" || strings.ContainsAny(v[:1], `"'>|&*!%@#[]{},?-`+"`") || strings.Contains(v, ": ") || strings.Contains(v, " #") {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(v) + `"`
	}
	return v
}

// SkillsInScope returns the skills an ask about serverID and database sees: the global ones, that
// server's and that database's (serverID 0 means global only; an empty database means no database
// skills). When two share a name, the narrower one wins. Sorted by scope, then name.
func SkillsInScope(all []Skill, serverID int64, database string) []Skill {
	rank := map[SkillScope]int{SkillGlobal: 0, SkillServer: 1, SkillDatabase: 2}
	byName := map[string]Skill{}
	for _, k := range all {
		switch k.Scope {
		case SkillGlobal:
		case SkillServer:
			if serverID == 0 || k.ServerID != serverID {
				continue
			}
		case SkillDatabase:
			if serverID == 0 || database == "" || k.ServerID != serverID || !strings.EqualFold(k.Database, database) {
				continue
			}
		default:
			continue
		}
		if prev, ok := byName[k.Name]; !ok || rank[k.Scope] > rank[prev.Scope] {
			byName[k.Name] = k
		}
	}
	out := make([]Skill, 0, len(byName))
	for _, k := range byName {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if rank[out[i].Scope] != rank[out[j].Scope] {
			return rank[out[i].Scope] < rank[out[j].Scope]
		}
		return out[i].Name < out[j].Name
	})
	return out
}
