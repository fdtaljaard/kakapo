package domain

import "fmt"

// What kakapo knows about the checks of the Backups card: one record per check, in catalogue order
// (finding.go, Check). The words here are the one body the cards, Copy and the AI share.
//
// The checks and their texts come from the health check scan kakapo grew from (its quick scan, sections 2
// and 5) and from docs/phase3f-contract.md (BAK06, DBC12). The Microsoft pages were opened and read on
// 2026-12-10.
var backupsKnowledge = []Check{
	{
		ID: "BAK01", Card: CardBackups, Owner: OwnerClientIT,
		Title:     "A full backup exists",
		Question:  "Has this database ever had a full backup?",
		ThenCheck: "Re-run: BAK01 gone and BAK05 shows the data-loss window.",
		Rule:      "A database must have a full backup. The check speaks up when no full backup of the database has ever been recorded, or none since it was last restored: Critical, or Medium for a database created in the last day.",
		Why:       "Without a recent backup, a disk failure, corruption or a mistake can mean permanent data loss.",
		Sources: []Source{
			learn("Back up and restore of SQL Server databases", "https://learn.microsoft.com/en-us/sql/relational-databases/backup-restore/back-up-and-restore-of-sql-server-databases",
				"backing up is the only way to protect the data against media failure, user errors and hardware failure; test backups by restoring them"),
			ours("A database a day old may not have reached its first nightly backup yet, so it is Medium, not Critical."),
		},
	},
	{
		ID: "BAK02", Card: CardBackups, Owner: OwnerClientIT,
		Title:     "Transaction log backups",
		Question:  "Is the log backed up in FULL recovery?",
		ThenCheck: "Re-run: BAK02 gone and the log stops growing (STO07).",
		Rule:      fmt.Sprintf("In FULL or BULK_LOGGED recovery the transaction log must be backed up. The check speaks up when the database is in one of those models and its log was never backed up or not in the last %d hours: High.", logBackupMaxHours),
		Why:       "In FULL recovery the log keeps growing until it is backed up. It can fill the disk and stop the database, and it limits how recent a restore can be.",
		Sources: []Source{
			learn("Recovery models (SQL Server)", "https://learn.microsoft.com/en-us/sql/relational-databases/backup-restore/recovery-models-sql-server",
				"the full recovery model requires log backups, and they are what allows a restore to a point in time"),
			learn("The transaction log", "https://learn.microsoft.com/en-us/sql/relational-databases/logs/the-transaction-log-sql-server",
				"under full or bulk-logged recovery the log is truncated only after a log backup; a log that is never truncated fills the disk"),
			ours(fmt.Sprintf("%d hours is the scan's own line: a log that was not backed up for a whole day is not being backed up on a schedule.", logBackupMaxHours)),
		},
	},
	{
		ID: "BAK03", Card: CardBackups, Owner: OwnerClientIT,
		Title:     "Integrity check (DBCC CHECKDB)",
		Question:  "Has CHECKDB run in the last two weeks?",
		ThenCheck: "Re-run after the job runs: BAK03 gone.",
		Rule:      fmt.Sprintf("DBCC CHECKDB should complete without error regularly. The check speaks up when no successful CHECKDB was ever recorded (High) or the last one is more than %d days old (Medium). It is skipped where SQL Server does not report the date (before 2016 SP2).", checkDbMaxDays),
		Why:       "CHECKDB finds corruption early, while good backups still exist to recover from. Unnoticed corruption ends up in the backups too.",
		Sources: []Source{
			learn("DBCC CHECKDB (Transact-SQL)", "https://learn.microsoft.com/en-us/sql/t-sql/database-console-commands/dbcc-checkdb-transact-sql",
				"CHECKDB checks the logical and physical integrity of every object; PHYSICAL_ONLY is the shorter run for frequent use, with a full check from time to time"),
			published("sp_Blitz (Brent Ozar Unlimited, First Responder Kit, MIT), check 68", "the check the health check scan kakapo grew from names as the model for this one: no recent successful CHECKDB"),
		},
	},
	{
		ID: "BAK04", Card: CardBackups, Owner: OwnerClientIT,
		Title:     "Suspect (damaged) pages recorded",
		Question:  "Are there suspect (damaged) pages?",
		ThenCheck: "CHECKDB clean and the DBA cleared msdb.dbo.suspect_pages.",
		Rule:      "SQL Server should have recorded no damaged pages for the database. The check speaks up when msdb.dbo.suspect_pages holds any row for it: Critical.",
		Why:       "This is a sign of corruption, usually caused by storage. It can spread and lead to data loss.",
		Sources: []Source{
			learn("Manage the suspect_pages table (SQL Server)", "https://learn.microsoft.com/en-us/sql/relational-databases/backup-restore/manage-the-suspect-pages-table-sql-server",
				"the table records pages that failed with error 823 or 824, a bad checksum or a torn page; a database administrator manages it and deletes old rows"),
		},
	},
	{
		ID: "BAK05", Card: CardBackups, Owner: OwnerClientIT,
		Title:     "Worst-case data loss",
		Question:  "How much data could be lost in the worst case?",
		ThenCheck: "Re-run after a week: the window in BAK05 matches what the client agreed.",
		Rule:      fmt.Sprintf("The longest stretch without any restorable backup in the last 7 days is the data that could be lost. It is always shown once a full backup exists: Critical at %d days or more, High at %d days or more, Medium above %d hours, otherwise for information. Full backups written to NUL and the differentials based on them do not count.", gap7Days/1440, gap2Days/1440, gap25Hours/60),
		Why:       "If the disk fails or someone deletes the wrong rows, everything entered since the last backup is gone. This is the number to agree with the client.",
		Sources: []Source{
			published("sp_BlitzBackups (Brent Ozar Unlimited, First Responder Kit, MIT)", "the worst recovery point over the backup history, as the number to hold against what the business accepts"),
			ours(fmt.Sprintf("The lines are the scan's: %d hours is a nightly backup that ran late, %d days a missed weekend, %d days no backup routine at all.", gap25Hours/60, gap2Days/1440, gap7Days/1440)),
		},
	},
	{
		ID: "BAK06", Card: CardBackups, Owner: OwnerClientIT,
		Title:     "Full backups thrown away (NUL)",
		Question:  "Was a full backup written to NUL, breaking the differentials?",
		ThenCheck: "Re-run after a real full backup: BAK06 gone.",
		Rule:      "A full backup must be written somewhere it can be restored from. The check speaks up when a full backup that was not copy-only went to NUL in the last 30 days: High, because every differential based on it cannot be restored.",
		Why:       "A full backup written to NUL is thrown away, but SQL Server still counts it as the base for the next differential backups. Those differentials look fine in the backup history, yet a restore needs the full backup they were based on, and that file does not exist.",
		Sources: []Source{
			learn("Differential backups (SQL Server)", "https://learn.microsoft.com/en-us/sql/relational-databases/backup-restore/differential-backups-sql-server",
				"a differential is based on the most recent full backup, and that base must be restored before it"),
			learn("Copy-only backups", "https://learn.microsoft.com/en-us/sql/relational-databases/backup-restore/copy-only-backups-sql-server",
				"a copy-only full backup does not change the differential base"),
			published("DarlingData TestBackupPerformance (Erik Darling, MIT)", "backup speed tests write full backups to NUL; without COPY_ONLY each one becomes the differential base"),
		},
	},
	{
		ID: "DBC12", Card: CardBackups, Owner: OwnerUs,
		Title:     "Delayed durability",
		Question:  "Can a committed transaction be lost in a crash?",
		ThenCheck: "Re-run: DBC12 gone.",
		Rule:      "A committed transaction should be on disk before the application is told it is saved. The check speaks up when the database's delayed durability is FORCED (Medium) or ALLOWED (Low).",
		Why:       "With delayed durability SQL Server tells the application a transaction is saved before it is written to disk. If SQL Server crashes or the server loses power at that moment, the last orders, picks or receipts are gone although the users were told they were saved.",
		Sources: []Source{
			learn("Control transaction durability", "https://learn.microsoft.com/en-us/sql/relational-databases/logs/control-transaction-durability",
				"a delayed durable commit returns before its log records reach disk, so committed work can be lost in a crash or shutdown; the database option is DISABLED, ALLOWED or FORCED"),
			published("DarlingData sp_PerfCheck (Erik Darling, MIT)", "delayed durability reported per database from sys.databases"),
		},
	},
	{
		ID: "DBC08", Card: CardBackups, Owner: OwnerClientIT,
		Title:     "Recovery model matches data-loss tolerance",
		Question:  "Does the recovery model match what the business can afford to lose?",
		ThenCheck: "BAK05 shows the agreed data-loss window.",
		Rule:      "The recovery model should match how much data the business can afford to lose. The check notes, for information, a database in the SIMPLE recovery model, where a restore reaches only the last full or differential backup.",
		Why:       "A restore can only go back to the last full or differential backup; everything since then is lost. Point-in-time restore is not possible.",
		Sources: []Source{
			learn("Recovery models (SQL Server)", "https://learn.microsoft.com/en-us/sql/relational-databases/backup-restore/recovery-models-sql-server",
				"the simple recovery model has no log backups: changes since the most recent backup are unprotected and a point-in-time restore is not possible"),
		},
	},
}
