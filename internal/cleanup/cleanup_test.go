package cleanup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/preemynence/macspace/internal/models"
	"github.com/preemynence/macspace/internal/platform/darwin"
	"github.com/preemynence/macspace/internal/security"
)

func TestExecuteCancellationAndFailureReporting(t *testing.T) {
	root := t.TempDir()
	f1 := filepath.Join(root, "a.tmp")
	if err := os.WriteFile(f1, []byte("aaaa"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := darwin.LstatFile(f1)
	if err != nil {
		t.Fatal(err)
	}

	v := security.NewValidator(filepath.Join(t.TempDir(), "home"))
	v.AllowTempRoots = []string{root}
	ex := NewExecutor(v)
	ex.TrashFn = func(p string) (string, error) {
		return "", errors.New("simulated trash failure")
	}

	cand := models.CleanupCandidate{
		ID:          "c1",
		DisplayName: "a.tmp",
		Path:        f1,
		AllowedRoot: root,
		Source:      "rule",
		Risk:        models.RiskLow,
		Identity:    st.ToIdentity(),
	}

	// 1. Failed Trash reports FailedCount=1 honestly.
	plan, err := ex.CreatePlan([]models.CleanupCandidate{cand}, false, false)
	if err != nil {
		t.Fatal(err)
	}
	res, err := ex.Execute(context.Background(), plan.PlanID, true, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.FailedCount != 1 || res.SucceededCount != 0 {
		t.Fatalf("expected honest failure reporting, got %+v", res)
	}

	// 2. Cancelled context skips items cleanly.
	plan2, err := ex.CreatePlan([]models.CleanupCandidate{cand}, true, false)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res2, err := ex.Execute(ctx, plan2.PlanID, true, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res2.Cancelled || res2.SkippedCount != 1 {
		t.Fatalf("expected cancelled skip, got %+v", res2)
	}

	// 3. Running app skips rule candidate.
	runningCand := cand
	runningCand.ID = "c2"
	runningCand.AppRunning = true
	plan3, err := ex.CreatePlan([]models.CleanupCandidate{runningCand}, false, false)
	if err != nil {
		t.Fatal(err)
	}
	res3, err := ex.Execute(context.Background(), plan3.PlanID, true, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res3.SkippedCount != 1 || res3.SucceededCount != 0 {
		t.Fatalf("expected running app skip, got %+v", res3)
	}
}
