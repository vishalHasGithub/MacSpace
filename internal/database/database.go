package database

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/preemynence/macspace/internal/models"
)

const currentSchemaVersion = 1

// Store manages local SQLite persistence with versioned migrations.
// No file contents are stored; only minimal metadata and cleanup audit logs.
type Store struct {
	db   *sql.DB
	path string
}

// Open opens (or creates) a SQLite DB using the specified registered driver name.
func Open(driverName, dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}
	db, err := sql.Open(driverName, dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db, path: dbPath}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying database connection.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// Path returns the filesystem path of the database.
func (s *Store) Path() string { return s.path }

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS schema_migrations (
	version INTEGER PRIMARY KEY,
	applied_at TEXT NOT NULL
);`)
	if err != nil {
		return fmt.Errorf("create migrations table: %w", err)
	}

	var applied int
	_ = s.db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&applied)
	if applied >= currentSchemaVersion {
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if applied < 1 {
		stmts := []string{
			`CREATE TABLE IF NOT EXISTS scan_history (
				id TEXT PRIMARY KEY,
				mode TEXT NOT NULL,
				started_at TEXT NOT NULL,
				duration_ms INTEGER NOT NULL,
				total_files INTEGER NOT NULL,
				logical_bytes INTEGER NOT NULL,
				allocated_bytes INTEGER NOT NULL,
				reclaimable_est INTEGER NOT NULL,
				completeness TEXT NOT NULL,
				permission_errors INTEGER NOT NULL,
				category_totals_json TEXT NOT NULL
			);`,
			`CREATE TABLE IF NOT EXISTS cleanup_history (
				id TEXT PRIMARY KEY,
				plan_id TEXT NOT NULL,
				executed_at TEXT NOT NULL,
				dry_run INTEGER NOT NULL,
				permanent_delete INTEGER NOT NULL,
				succeeded_count INTEGER NOT NULL,
				failed_count INTEGER NOT NULL,
				skipped_count INTEGER NOT NULL,
				estimated_bytes INTEGER NOT NULL,
				outcomes_json TEXT NOT NULL
			);`,
			`INSERT INTO schema_migrations (version, applied_at) VALUES (1, ?)`,
		}
		for i, stmt := range stmts {
			if i == len(stmts)-1 {
				_, err = tx.Exec(stmt, time.Now().UTC().Format(time.RFC3339))
			} else {
				_, err = tx.Exec(stmt)
			}
			if err != nil {
				return fmt.Errorf("migration v1 failed: %w", err)
			}
		}
	}
	return tx.Commit()
}

// SaveScan stores a minimal scan summary record.
func (s *Store) SaveScan(sum models.ScanSummary) error {
	totals := make(map[string]int64, len(sum.Categories))
	for _, c := range sum.Categories {
		totals[string(c.Category)] = c.AllocatedSize
	}
	catJSON, err := json.Marshal(totals)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`INSERT OR REPLACE INTO scan_history
		 (id, mode, started_at, duration_ms, total_files, logical_bytes, allocated_bytes, reclaimable_est, completeness, permission_errors, category_totals_json)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sum.ScanID,
		string(sum.Mode),
		sum.StartedAt.UTC().Format(time.RFC3339),
		sum.DurationMs,
		sum.TotalFiles,
		sum.LogicalBytes,
		sum.AllocatedBytes,
		sum.ReclaimableEst,
		sum.Coverage.Completeness,
		sum.Coverage.PermissionErrors,
		string(catJSON),
	)
	return err
}

// ListScans returns recent scan history records ordered newest first.
func (s *Store) ListScans(limit int) ([]models.ScanHistoryRecord, error) {
	if limit <= 0 {
		limit = 30
	}
	rows, err := s.db.Query(
		`SELECT id, mode, started_at, duration_ms, total_files, logical_bytes, allocated_bytes, reclaimable_est, completeness, permission_errors, category_totals_json
		 FROM scan_history ORDER BY started_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.ScanHistoryRecord
	for rows.Next() {
		var r models.ScanHistoryRecord
		var mode, ts, catRaw string
		if err := rows.Scan(&r.ID, &mode, &ts, &r.DurationMs, &r.TotalFiles, &r.LogicalBytes, &r.AllocatedBytes, &r.ReclaimableEst, &r.Completeness, &r.PermissionErrs, &catRaw); err != nil {
			return nil, err
		}
		r.Mode = models.ScanMode(mode)
		r.StartedAt, _ = time.Parse(time.RFC3339, ts)
		_ = json.Unmarshal([]byte(catRaw), &r.CategoryTotals)
		out = append(out, r)
	}
	return out, rows.Err()
}

// SaveCleanup persists cleanup execution metadata and per-item outcomes.
func (s *Store) SaveCleanup(res models.CleanupResult) error {
	outJSON, err := json.Marshal(res.Outcomes)
	if err != nil {
		return err
	}
	dry := 0
	if res.DryRun {
		dry = 1
	}
	perm := 0
	if res.PermanentDelete {
		perm = 1
	}
	id := fmt.Sprintf("clean-%d", res.CompletedAt.UnixNano())
	_, err = s.db.Exec(
		`INSERT INTO cleanup_history
		 (id, plan_id, executed_at, dry_run, permanent_delete, succeeded_count, failed_count, skipped_count, estimated_bytes, outcomes_json)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, res.PlanID, res.CompletedAt.UTC().Format(time.RFC3339), dry, perm,
		res.SucceededCount, res.FailedCount, res.SkippedCount, res.EstimatedBytes, string(outJSON),
	)
	return err
}

// ListCleanups returns recent cleanup history records ordered newest first.
func (s *Store) ListCleanups(limit int) ([]models.CleanupHistoryRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(
		`SELECT id, plan_id, executed_at, dry_run, permanent_delete, succeeded_count, failed_count, skipped_count, estimated_bytes, outcomes_json
		 FROM cleanup_history ORDER BY executed_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.CleanupHistoryRecord
	for rows.Next() {
		var r models.CleanupHistoryRecord
		var ts, outRaw string
		var dry, perm int
		if err := rows.Scan(&r.ID, &r.PlanID, &ts, &dry, &perm, &r.SucceededCount, &r.FailedCount, &r.SkippedCount, &r.EstimatedBytes, &outRaw); err != nil {
			return nil, err
		}
		r.ExecutedAt, _ = time.Parse(time.RFC3339, ts)
		r.DryRun = dry == 1
		r.PermanentDelete = perm == 1
		_ = json.Unmarshal([]byte(outRaw), &r.Outcomes)
		out = append(out, r)
	}
	return out, rows.Err()
}

// ClearScanHistory removes all stored scan records.
func (s *Store) ClearScanHistory() error {
	_, err := s.db.Exec(`DELETE FROM scan_history`)
	return err
}

// ClearCleanupHistory removes all stored cleanup audit records.
func (s *Store) ClearCleanupHistory() error {
	_, err := s.db.Exec(`DELETE FROM cleanup_history`)
	return err
}

// PruneOlderThan removes records older than retentionDays.
func (s *Store) PruneOlderThan(retentionDays int) error {
	if retentionDays <= 0 {
		return nil
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -retentionDays).Format(time.RFC3339)
	if _, err := s.db.Exec(`DELETE FROM scan_history WHERE started_at < ?`, cutoff); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM cleanup_history WHERE executed_at < ?`, cutoff)
	return err
}

// Reset clears both history tables cleanly.
func (s *Store) Reset() error {
	if err := s.ClearScanHistory(); err != nil {
		return err
	}
	return s.ClearCleanupHistory()
}
