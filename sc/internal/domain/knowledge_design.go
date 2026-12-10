package domain

import "fmt"

// What kakapo knows about the checks of the Design card: one record per check, in catalogue order
// (finding.go, Check). The words here are the one body the cards, Copy and the AI share.
//
// IDX14 is phase 5n's (docs/phase5n-contract.md): raised only when rows were deleted from the referenced
// table. IDX04 is phase 5o's, the triage's duplicate indexes. DES01 is phase 5s's, kakapo's own check. The
// Design card has no builder of its own: each check builds its findings beside its facts (design.go,
// primarykey.go) and takes its title, owner, why and "then check" from its record here. The Microsoft
// pages were opened and read on 2026-12-10.
var designKnowledge = []Check{
	{
		ID: "IDX14", Card: CardDesign, Owner: OwnerUs,
		Title:     "Foreign keys without an index",
		Question:  "Which foreign keys make deletes read a whole table?",
		ThenCheck: "Re-run: IDX14 gone for that key; deletes on the parent table faster (the tuning report, when the deletes are in Query Store).",
		Rule:      fmt.Sprintf("A foreign key whose parent table has rows deleted should have an index on the referencing table. One finding for each foreign key without an index on a referencing table of %s rows or more, when one or more rows were deleted from the parent table since SQL Server began counting: Low, Medium from %s rows.", n0int(idx14MinRows), n0int(idx14Rank3Rows)),
		Why:       "Every delete from the parent table, and every change to its key, checks this foreign key. Without an index the check reads the whole referencing table and holds its locks while it does (Microsoft Learn, 'Primary and foreign key constraints').",
		Sources: []Source{
			learn("Primary and foreign key constraints", "https://learn.microsoft.com/en-us/sql/relational-databases/tables/primary-and-foreign-key-constraints",
				"a foreign key creates no index of its own; an index on it is often useful, because changes to the parent's key are checked against the referencing table"),
			published("sp_BlitzIndex (Brent Ozar Unlimited, First Responder Kit, MIT), check 72",
				"the check the health check scan kakapo grew from names as the model for this one"),
			ours(fmt.Sprintf("Only a key that costs something is raised (docs/phase5n-contract.md): the parent is deleted from, and the referencing table has %s rows or more to read.", n0int(idx14MinRows))),
		},
	},
	{
		ID: "IDX04", Card: CardDesign, Owner: OwnerUs,
		Title:     "Duplicate indexes",
		Question:  "Which indexes copy another one?",
		ThenCheck: "Re-run: IDX04 gone for that table; the keeper's reads went up by what the copy had.",
		Rule:      fmt.Sprintf("No two indexes on a table should do the same job. One finding for each group of indexes with the same keys, when a copy can be disabled because another index holds every one of its columns, or when two or more hold different columns and need merging: Low, Medium when the copies that can go hold %d MB or more.", idx04Rank3MB),
		Why:       "Indexes with the same keys do the same job: SQL Server keeps every copy up to date on each insert, update and delete, and stores, backs up and maintains each one.",
		Sources: []Source{
			learn("Index architecture and design guide", "https://learn.microsoft.com/en-us/sql/relational-databases/sql-server-index-design-guide",
				"every index has to change when the table's data changes, so many indexes slow inserts, updates and deletes; change an existing index before creating a near-duplicate"),
			published("sp_BlitzIndex (Brent Ozar Unlimited, First Responder Kit, MIT), check 1",
				"the check the health check scan kakapo grew from names as the model for this one"),
			ours(fmt.Sprintf("%d MB of copies is kakapo's own line for Medium (docs/phase5o-contract.md): enough space and write cost to be worth a change.", idx04Rank3MB)),
		},
	},
	{
		ID: "DES01", Card: CardDesign, Owner: OwnerVendor,
		Title:     "Tables without a primary key",
		Question:  "Which tables have no primary key?",
		ThenCheck: "Re-run: DES01 gone for that table.",
		Rule:      fmt.Sprintf("Every table should have a primary key. One finding for each table of %s rows or more without one: Low, Medium from %s rows, and for information when its clustered index is unique (a key in all but name). Smaller tables are listed, not raised.", n0int(des01MinRows), n0int(des01Rank3Rows)),
		Why:       "A primary key makes SQL Server refuse a second row with the same key, and replication, change tracking and many tools need one (Microsoft Learn, 'Primary and foreign key constraints').",
		Sources: []Source{
			learn("Primary and foreign key constraints", "https://learn.microsoft.com/en-us/sql/relational-databases/tables/primary-and-foreign-key-constraints",
				"a primary key enforces that no two rows share the key, and SQL Server creates a unique index for it"),
			ours(fmt.Sprintf("%s rows is kakapo's own line (docs/phase5s-contract.md): below it a table without a key is listed for the vendor, not raised.", n0int(des01MinRows))),
		},
	},
}
