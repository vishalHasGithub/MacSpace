package database

import (
	"path/filepath"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"github.com/preemynence/macspace/internal/models"
)

func TestMigrationsAndHistoryRoundTrip(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "macspace_test.db")
	st, err := Open("sqlite3", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	err = st.SaveScan(models.ScanSummary{
		ScanID:         "scan-1",
		Mode:           models.ScanModeQuick,
		StartedAt:      time.Now().UTC(),
		DurationMs:     120,
		TotalFiles:     42,
		LogicalBytes:   10000,
		AllocatedBytes: 12288,
		ReclaimableEst: 4096,
		Categories: []models.CategorySummary{
			{Category: models.CategoryAppCaches, AllocatedSize: 4096},
		},
		Coverage: models.ScanCoverage{Completeness: "complete"},
	})
	if err != nil {
		t.Fatal(err)
	}

	scans, err := st.ListScans(10)
	if err != nil || len(scans) != 1 {
		t.Fatalf("expected 1 scan, got %d (err=%v)", len(scans), err)
	}
	if scans[0].CategoryTotals["application_caches"] != 4096 {
		t.Fatalf("unexpected category total: %+v", scans[0].CategoryTotals)
	}

	err = st.SaveCleanup(models.CleanupResult{
		PlanID:         "plan-1",
		DryRun:         true,
		CompletedAt:    time.Now().UTC(),
		SucceededCount: 1,
		EstimatedBytes: 4096,
		Outcomes: []models.CleanupItemOutcome{
			{CandidateID: "c1", Status: "dry_run_ok", Method: "dry_run"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	cleanups, err := st.ListCleanups(10)
	if err != nil || len(cleanups) != 1 || !cleanups[0].DryRun {
		t.Fatalf("unexpected cleanups: %+v err=%v", cleanups, err)
	}

	if err := st.Reset(); err != nil {
		t.Fatal(err)
	}
	scans, _ = st.ListScans(10)
	cleanups, _ = st.ListCleanups(10)
	if len(scans) != 0 || len(cleanups) != 0 {
		t.Fatalf("expected empty history after reset")
	}
}
