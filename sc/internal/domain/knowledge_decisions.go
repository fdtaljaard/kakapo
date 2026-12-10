package domain

// What kakapo knows about the checks of the Decisions card: one record per check, in catalogue order
// (finding.go, Check). The words here are the one body the cards, Copy and the AI share.
//
// Phase 5m (docs/phase5m-contract.md): a decision is not a finding and no card lists it. Its record keeps
// its rule and its sources the one way: the row shows the sources by their titles (decision_rcsi.go). The
// Microsoft pages were first read on 2026-11-06 and opened again on 2026-12-10 (the third source is two pages,
// both opened; its address is the first).
var decisionsKnowledge = []Check{
	{
		ID: "DEC01", Card: CardDecisions, Owner: OwnerUs,
		Title:     "Row versioning (READ COMMITTED SNAPSHOT)",
		Question:  "Should this database let readers use row versions instead of waiting for writers?",
		ThenCheck: "After a few working days: the row says On and TMP03 is not raised; the tuning report's lock threads waiting went down.",
		Rule:      "Row versioning (READ COMMITTED SNAPSHOT) is a decision for one database, not a finding. It is worth considering when the blocking of the last 7 days between readers and writers reaches BLK01's Medium, or deadlocks that involve a reader reach DLK01's Medium. Fix first when a transaction has been open 30 minutes or more or TempDB cannot hold more. Without a blocking history of the last 7 days there is not enough evidence.",
		Why:       "With row versioning a reader no longer waits for a writer, nor a writer for a reader, which removes the commonest blocking and many deadlocks. It costs space in TempDB (or in the database) and up to 14 bytes a row, and a long transaction holds the versions back, so it is decided for each database from its own evidence.",
		Sources: []Source{
			learn("Transaction locking and row versioning guide", "https://learn.microsoft.com/en-us/sql/relational-databases/sql-server-transaction-locking-and-row-versioning-guide",
				"with READ_COMMITTED_SNAPSHOT a reader takes no row or page locks and sees the data as it was when its statement began; each changed row gains up to 14 bytes, and the versions are kept in TempDB"),
			learn("Accelerated database recovery", "https://learn.microsoft.com/en-us/sql/relational-databases/accelerated-database-recovery-concepts",
				"with accelerated database recovery (SQL Server 2019 and later) the row versions are kept in the database itself, not in TempDB"),
			learn("sys.dm_tran_version_store_space_usage, sys.dm_tran_persistent_version_store_stats", "https://learn.microsoft.com/en-us/sql/relational-databases/system-dynamic-management-views/sys-dm-tran-version-store-space-usage",
				"the space each database's row versions use in TempDB and, with accelerated database recovery, the size of the version store kept in the database"),
			published("DarlingData sp_HumanEventsBlockViewer (MIT): You Might Need RCSI",
				"readers blocked while asking for a shared lock are the blocking that row versioning removes"),
		},
	},
}
