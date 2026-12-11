package ai

// Access is how far the AI may reach, as the owner set it out (ROADMAP.md, "Then the AI, as tools"):
// three levels, each a longer list of tools offered to the model, and within the read-only one the
// owner's option of system only or system and schema, kept here as a level of its own. Whatever the level, the AI never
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
	// AccessReadSchema: read-only with the owner's wider option (2026-12-11): also reads how a database
	// is built, each statement only after the person allows it.
	AccessReadSchema Access = "read-schema"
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
		Sees:   "Your question, the page of kakapo you ask it about, its skills, kakapo's own record of each of its checks, and, in the assistant's panel or with a page, what kakapo has kept about the server and database you ask about: its earlier reads of a card, what changed and what kakapo applied, and the decisions recorded.",
		Leaves: "Your question, the name and description of every skill that applies, and the full text of each skill it reads go to Anthropic, with kakapo's own text about its checks. When you ask about a page, so does that page's text, as kakapo wrote it for the page's Copy buttons: it names the server, the database and its objects, and can hold query text and the names of logins, programs and machines. When it reads what kakapo has kept about the server, that goes too: earlier findings, what changed and who changed it, and the decisions recorded with the reasons people gave, naming the server, the database, its objects, and the logins and machines involved. In the assistant's panel each next question is sent with the questions and answers before it.",
	},
	{
		ID: AccessRead, Name: "Read-only, system only", Built: true,
		Sees: "Also asks this SQL Server questions of its own, through kakapo, in the assistant's panel or with a page: one SELECT at a time, which kakapo checks twice before it runs, limits and keeps in the case file, and shows you. " +
			"It reads SQL Server's own views: the state and settings of the instance and of every database on it, what is running and what ran with its query text and plans, Query Store, backup and job history, and objects by name and size. " +
			"It never reads a table of a database, a statistics histogram, a password or a credential. Query text and plans show some of how a database is built: a plan names the tables, columns and indexes it uses, and the text of a statement that ran inside a procedure is that procedure's whole code.",
		Leaves: "Also what those statements return, which is about the whole instance and not only the database you ask about: the name, size and backup history of every database on the server, " +
			"the logins, programs and machines connected to it, query text and plans from any database on it, with the code of a procedure that ran and the table, column and index names a plan holds, and the names and sizes of objects, in other databases too. A value written in a query's text goes with it. Never a row of a table, and never a statistics histogram.",
	},
	{
		ID: AccessReadSchema, Name: "Read-only, system and schema", Built: true,
		Sees: "Also reads how a database is built (the one you ask about, or master, msdb or tempdb): its columns, keys and constraints, and the stored code of its views, procedures, functions and triggers. " +
			"It proposes one such statement at a time in the assistant's panel; you see it first, and it runs only when you press Run, each time. It never reads a row of a table.",
		Leaves: "Also what the statements you allow return: the names and types of columns, keys and constraints, and stored code as it is written, with any name, value or password written in that code.",
	},
	{
		ID: AccessFull, Name: "Full access",
		Sees:   "Also drafts a change. kakapo previews it, and only your Apply runs it: the AI never changes a server itself.",
		Leaves: "The same as the level before it.",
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
