package db

import (
	"database/sql"
	"fmt"
	"strings"
)

type migration struct {
	version int
	name    string
	up      func(tx *sql.Tx) error
}

func Migrate(database *sql.DB) error {
	if _, err := database.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		name TEXT NOT NULL,
		applied_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);`); err != nil {
		return err
	}

	migrations := []migration{
		{
			version: 1,
			name:    "init_core_tables",
			up: func(tx *sql.Tx) error {
				stmts := []string{
					`CREATE TABLE IF NOT EXISTS documents (
						id TEXT PRIMARY KEY,
						title TEXT NOT NULL,
						file_path TEXT NOT NULL,
						file_type TEXT,
						status TEXT DEFAULT 'uploaded',
						created_at DATETIME DEFAULT CURRENT_TIMESTAMP
					);`,
					`CREATE TABLE IF NOT EXISTS chunks (
						id TEXT PRIMARY KEY,
						document_id TEXT NOT NULL,
						content TEXT NOT NULL,
						page INTEGER DEFAULT 0,
						chunk_index INTEGER,
						metadata TEXT,
						created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
						FOREIGN KEY(document_id) REFERENCES documents(id)
					);`,
					`CREATE TABLE IF NOT EXISTS conversations (
						id TEXT PRIMARY KEY,
						title TEXT,
						created_at DATETIME DEFAULT CURRENT_TIMESTAMP
					);`,
					`CREATE TABLE IF NOT EXISTS messages (
						id TEXT PRIMARY KEY,
						conversation_id TEXT NOT NULL,
						role TEXT NOT NULL,
						content TEXT NOT NULL,
						citations TEXT,
						created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
						FOREIGN KEY(conversation_id) REFERENCES conversations(id)
					);`,
				}
				for _, stmt := range stmts {
					if _, err := tx.Exec(stmt); err != nil {
						return err
					}
				}
				return nil
			},
		},
		{
			version: 2,
			name:    "add_rag_v2_metadata_and_verification",
			up: func(tx *sql.Tx) error {
				cols := []struct {
					table string
					col   string
					def   string
				}{
					{"documents", "doc_code", "TEXT DEFAULT ''"},
					{"documents", "effective_date", "TEXT DEFAULT ''"},
					{"documents", "law_status", "TEXT DEFAULT 'active'"},
					{"chunks", "clause_id", "TEXT DEFAULT ''"},
					{"chunks", "breadcrumb", "TEXT DEFAULT ''"},
					{"messages", "analysis_json", "TEXT DEFAULT ''"},
					{"messages", "verification_json", "TEXT DEFAULT ''"},
				}
				for _, c := range cols {
					if err := ensureColumn(tx, c.table, c.col, c.def); err != nil {
						return err
					}
				}
				indexes := []string{
					`CREATE INDEX IF NOT EXISTS idx_chunks_document_id ON chunks(document_id);`,
					`CREATE INDEX IF NOT EXISTS idx_chunks_clause_id ON chunks(clause_id);`,
					`CREATE INDEX IF NOT EXISTS idx_documents_law_status ON documents(law_status);`,
				}
				for _, stmt := range indexes {
					if _, err := tx.Exec(stmt); err != nil {
						return err
					}
				}
				_, err := tx.Exec(`UPDATE documents SET law_status='active' WHERE law_status IS NULL OR TRIM(law_status)=''`)
				return err
			},
		},
		{
			version: 3,
			name:    "add_sop_audit_tables",
			up: func(tx *sql.Tx) error {
				stmts := []string{
					`CREATE TABLE IF NOT EXISTS audit_checklists (
						rule_id TEXT PRIMARY KEY,
						checklist_version TEXT NOT NULL,
						standard_code TEXT NOT NULL,
						category TEXT NOT NULL,
						clause_id TEXT NOT NULL,
						title TEXT NOT NULL,
						official_text TEXT NOT NULL,
						check_points TEXT NOT NULL,
						legacy_traps TEXT NOT NULL,
						default_severity TEXT NOT NULL DEFAULT 'high',
						sort_order INTEGER DEFAULT 0
					);`,
					`CREATE TABLE IF NOT EXISTS audit_jobs (
						id TEXT PRIMARY KEY,
						filename TEXT NOT NULL,
						file_path TEXT NOT NULL,
						file_type TEXT NOT NULL,
						standard_code TEXT NOT NULL,
						category TEXT NOT NULL,
						checklist_version TEXT NOT NULL,
						status TEXT NOT NULL DEFAULT 'queued',
						paragraphs_json TEXT NOT NULL,
						total_rules INTEGER DEFAULT 0,
						completed_rules INTEGER DEFAULT 0,
						compliant_count INTEGER DEFAULT 0,
						partial_count INTEGER DEFAULT 0,
						gap_count INTEGER DEFAULT 0,
						not_applicable_count INTEGER DEFAULT 0,
						needs_review_count INTEGER DEFAULT 0,
						compliance_rate REAL DEFAULT 0,
						duration_ms INTEGER DEFAULT 0,
						prompt_tokens INTEGER DEFAULT 0,
						completion_tokens INTEGER DEFAULT 0,
						error_message TEXT DEFAULT '',
						created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
						updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
					);`,
					`CREATE TABLE IF NOT EXISTS audit_findings (
						id TEXT PRIMARY KEY,
						job_id TEXT NOT NULL,
						rule_id TEXT NOT NULL,
						sort_order INTEGER DEFAULT 0,
						standard_code TEXT NOT NULL,
						clause_id TEXT NOT NULL,
						rule_title TEXT NOT NULL,
						official_text TEXT NOT NULL,
						verdict TEXT NOT NULL,
						severity TEXT NOT NULL,
						sop_anchor TEXT DEFAULT '',
						sop_quote TEXT DEFAULT '',
						quote_status TEXT NOT NULL DEFAULT 'not_applicable',
						quote_note TEXT DEFAULT '',
						gap_analysis TEXT DEFAULT '',
						suggestion TEXT DEFAULT '',
						raw_model_json TEXT DEFAULT '',
						review_status TEXT NOT NULL DEFAULT 'pending',
						review_note TEXT DEFAULT '',
						created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
						UNIQUE(job_id, rule_id),
						FOREIGN KEY(job_id) REFERENCES audit_jobs(id) ON DELETE CASCADE
					);`,
					`CREATE INDEX IF NOT EXISTS idx_audit_findings_job_id ON audit_findings(job_id);`,
					`CREATE INDEX IF NOT EXISTS idx_audit_checklists_std_cat ON audit_checklists(standard_code, category);`,
				}
				for _, stmt := range stmts {
					if _, err := tx.Exec(stmt); err != nil {
						return err
					}
				}
				return nil
			},
		},
		{
			version: 4,
			name:    "add_knowledge_graph_tables",
			up: func(tx *sql.Tx) error {
				stmts := []string{
					`CREATE TABLE IF NOT EXISTS kg_document_graphs (
						document_id TEXT PRIMARY KEY,
						mode TEXT NOT NULL DEFAULT 'ai',
						nodes_json TEXT NOT NULL,
						edges_json TEXT NOT NULL,
						updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
						FOREIGN KEY(document_id) REFERENCES documents(id) ON DELETE CASCADE
					);`,
				}
				for _, stmt := range stmts {
					if _, err := tx.Exec(stmt); err != nil {
						return err
					}
				}
				return nil
			},
		},
	}

	for _, m := range migrations {
		if err := applyMigration(database, m); err != nil {
			return fmt.Errorf("migration %d (%s) failed: %w", m.version, m.name, err)
		}
	}
	return nil
}

func applyMigration(database *sql.DB, m migration) error {
	var existing int
	err := database.QueryRow(`SELECT version FROM schema_migrations WHERE version=?`, m.version).Scan(&existing)
	if err == nil {
		return nil
	}
	if err != sql.ErrNoRows {
		return err
	}

	tx, err := database.Begin()
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if err := m.up(tx); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO schema_migrations(version, name) VALUES(?, ?)`, m.version, m.name); err != nil {
		return err
	}
	return tx.Commit()
}

// ensureColumn adds a column to an existing SQLite table only when it does not already exist.
func ensureColumn(tx *sql.Tx, table, column, definition string) error {
	rows, err := tx.Query(fmt.Sprintf(`PRAGMA table_info(%s)`, table))
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, colType string
		var notNull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			return err
		}
		if strings.EqualFold(name, column) {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	_, err = tx.Exec(fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s`, table, column, definition))
	return err
}
