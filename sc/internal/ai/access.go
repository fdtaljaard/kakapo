package ai

// Access is how far the AI may reach, as the owner set it out (ROADMAP.md, "Then the AI, as tools"):
// three levels, each a longer list of tools offered to the model. Whatever the level, the AI never
// holds a connection: everything it gets comes through kakapo.
//
// The zero value is no level at all, never the lowest one: a tool that does not say its level is
// offered at none, and a level that is not known allows nothing.
type Access string

const (
	// AccessStrict: only what kakapo already holds.
	AccessStrict Access = "strict"
	// AccessRead: also reads SQL Server, through kakapo.
	AccessRead Access = "read"
	// AccessFull: also drafts a change, which only a person's Apply runs.
	AccessFull Access = "full"
)

// AccessLevel is one level as the AI screen shows it: what the AI can see at it, and what leaves the
// machine for Anthropic. Built says whether kakapo has anything at this level yet; a level that is not
// built cannot be chosen.
type AccessLevel struct {
	ID     Access `json:"id"`
	Name   string `json:"name"`
	Sees   string `json:"sees"`
	Leaves string `json:"leaves"`
	Built  bool   `json:"built"`
}

// AccessLevels are the levels, the narrowest first. Each allows everything the ones before it allow.
// The words are true of kakapo as built: update a level's words with the tool that widens it.
var AccessLevels = []AccessLevel{
	{
		ID: AccessStrict, Name: "Strict read-only", Built: true,
		Sees:   "Your question, the page of kakapo you ask it about, its skills, kakapo's own record of each of its checks, and, in the assistant's panel or with a page, what kakapo has kept about the server and database you ask about: its earlier reads of a card, what changed and what kakapo applied, and the decisions recorded. It cannot ask SQL Server anything.",
		Leaves: "Your question, the name and description of every skill that applies, and the full text of each skill it reads go to Anthropic, with kakapo's own text about its checks. When you ask about a page, so does that page's text, as kakapo wrote it for the page's Copy buttons: it names the server, the database and its objects, and can hold query text and the names of logins, programs and machines. When it reads what kakapo has kept about the server, that goes too: earlier findings, what changed and who changed it, and the decisions recorded with the reasons people gave, naming the server, the database, its objects, and the logins and machines involved. In the assistant's panel each next question is sent with the questions and answers before it.",
	},
	{
		ID: AccessRead, Name: "Read-only",
		Sees:   "Also reads SQL Server through kakapo, with statements of its own that kakapo checks, limits and logs: SQL Server's own catalog, management views and Query Store, never the tables of a database.",
		Leaves: "Also what those reads return: object names, sizes, counts, query text and plans. Never a row of a table, and never a statistics histogram.",
	},
	{
		ID: AccessFull, Name: "Full access",
		Sees:   "Also drafts a change. kakapo previews it, and only your Apply runs it: the AI never changes a server itself.",
		Leaves: "The same as Read-only.",
	},
}

// rank is the level's place in AccessLevels, from 1; 0 for a level that is not one of them.
func (a Access) rank() int {
	for i, l := range AccessLevels {
		if l.ID == a {
			return i + 1
		}
	}
	return 0
}

// Known reports whether a is one of AccessLevels.
func (a Access) Known() bool { return a.rank() > 0 }

// Built reports whether kakapo has anything at level a yet.
func (a Access) Built() bool {
	for _, l := range AccessLevels {
		if l.ID == a {
			return l.Built
		}
	}
	return false
}

// Name is the level's name on screen, or the value itself when it is not one of AccessLevels.
func (a Access) Name() string {
	for _, l := range AccessLevels {
		if l.ID == a {
			return l.Name
		}
	}
	return string(a)
}

// Allows reports whether an AI at level a may be offered a tool that needs level needs. A tool with
// no level, or with one that is not known, is allowed at no level.
func (a Access) Allows(needs Access) bool {
	return needs.rank() > 0 && needs.rank() <= a.rank()
}
