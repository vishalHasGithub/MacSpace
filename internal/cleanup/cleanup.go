package cleanup

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/preemynence/macspace/internal/models"
	"github.com/preemynence/macspace/internal/platform/darwin"
	"github.com/preemynence/macspace/internal/security"
)

// TrashFunc moves a validated path to Trash and returns the resulting Trash path.
// Overridable strictly in unit tests to prevent mutating the real Trash.
type TrashFunc func(validatedPath string) (string, error)

// PermanentDeleteFunc removes a validated path permanently when explicitly approved.
type PermanentDeleteFunc func(validatedPath string) error

// Executor manages immutable cleanup plans and executes approved operations safely.
type Executor struct {
	Validator   *security.Validator
	TrashFn     TrashFunc
	PermanentFn PermanentDeleteFunc

	mu    sync.Mutex
	plans map[string]*models.CleanupPlan
}

// NewExecutor creates an Executor using native macOS Trash by default.
func NewExecutor(validator *security.Validator) *Executor {
	return &Executor{
		Validator: validator,
		TrashFn:   darwin.MoveToTrash,
		PermanentFn: func(p string) error {
			return os.RemoveAll(p)
		},
		plans: make(map[string]*models.CleanupPlan),
	}
}

// CreatePlan builds an immutable server-side plan from verified candidate snapshots.
func (e *Executor) CreatePlan(items []models.CleanupCandidate, dryRun, permanentDelete bool) (*models.CleanupPlan, error) {
	if len(items) == 0 {
		return nil, errors.New("no items selected for cleanup plan")
	}
	if permanentDelete && dryRun {
		permanentDelete = false
	}

	copied := make([]models.CleanupCandidate, 0, len(items))
	var est int64
	seen := map[string]bool{}
	for _, it := range items {
		if seen[it.ID] {
			continue
		}
		if it.Risk == models.RiskProtected {
			return nil, fmt.Errorf("cannot include protected item %q in cleanup plan", it.DisplayName)
		}
		seen[it.ID] = true
		copied = append(copied, it)
		est += it.AllocatedSize
	}

	planID := newPlanID()
	notice := "Moving items to macOS Trash does not immediately free disk space until Trash is emptied."
	if dryRun {
		notice = "Dry run mode: no files were moved or deleted."
	} else if permanentDelete {
		notice = "Permanent deletion bypasses Trash and cannot be undone."
	}

	plan := &models.CleanupPlan{
		PlanID:            planID,
		CreatedAt:         time.Now(),
		DryRun:            dryRun,
		PermanentDelete:   permanentDelete,
		Items:             copied,
		EstimatedBytes:    est,
		ReclaimableNotice: notice,
		ExecutedIDs:       make(map[string]bool),
	}

	e.mu.Lock()
	e.plans[planID] = plan
	e.mu.Unlock()
	return clonePlan(plan), nil
}

// Execute runs an approved immutable CleanupPlan with full per-item security revalidation.
func (e *Executor) Execute(ctx context.Context, planID string, confirmed bool, permanentConfirmed bool, runningBundles map[string]bool) (models.CleanupResult, error) {
	if !confirmed {
		return models.CleanupResult{}, errors.New("explicit user confirmation is required")
	}

	e.mu.Lock()
	plan, ok := e.plans[planID]
	if !ok {
		e.mu.Unlock()
		return models.CleanupResult{}, errors.New("cleanup plan not found or expired")
	}
	if plan.Executed {
		e.mu.Unlock()
		return models.CleanupResult{}, errors.New("cleanup plan has already been executed")
	}
	if plan.PermanentDelete && !permanentConfirmed {
		e.mu.Unlock()
		return models.CleanupResult{}, errors.New("permanent deletion requires separate explicit confirmation")
	}
	plan.Executed = true
	items := append([]models.CleanupCandidate(nil), plan.Items...)
	dryRun := plan.DryRun
	perm := plan.PermanentDelete
	e.mu.Unlock()

	res := models.CleanupResult{
		PlanID:          planID,
		DryRun:          dryRun,
		PermanentDelete: perm,
		StartedAt:       time.Now(),
		Notice:          plan.ReclaimableNotice,
	}

	for _, it := range items {
		if ctx.Err() != nil {
			res.Cancelled = true
			res.SkippedCount++
			res.Outcomes = append(res.Outcomes, models.CleanupItemOutcome{
				CandidateID: it.ID,
				DisplayName: it.DisplayName,
				Path:        it.Path,
				Status:      "skipped",
				Method:      methodLabel(dryRun, perm),
				Message:     "Cancelled before executing item.",
				Timestamp:   time.Now(),
			})
			continue
		}

		if err := security.ValidatePlanMembership(plan, it.ID); err != nil {
			res.SkippedCount++
			res.Outcomes = append(res.Outcomes, models.CleanupItemOutcome{
				CandidateID: it.ID,
				DisplayName: it.DisplayName,
				Path:        it.Path,
				Status:      "skipped",
				Method:      methodLabel(dryRun, perm),
				Message:     err.Error(),
				Timestamp:   time.Now(),
			})
			continue
		}

		if it.AppRunning && it.Source == "rule" {
			res.SkippedCount++
			res.Outcomes = append(res.Outcomes, models.CleanupItemOutcome{
				CandidateID: it.ID,
				DisplayName: it.DisplayName,
				Path:        it.Path,
				Status:      "skipped",
				Method:      methodLabel(dryRun, perm),
				Message:     "Target application is running. Quit the app and retry.",
				Timestamp:   time.Now(),
			})
			continue
		}
		if it.ApplicationName != "" && it.Source == "rule" && runningBundles != nil {
			if isAppRunningByName(it.ApplicationName, runningBundles) {
				res.SkippedCount++
				res.Outcomes = append(res.Outcomes, models.CleanupItemOutcome{
					CandidateID: it.ID,
					DisplayName: it.DisplayName,
					Path:        it.Path,
					Status:      "skipped",
					Method:      methodLabel(dryRun, perm),
					Message:     fmt.Sprintf("%s is currently running.", it.ApplicationName),
					Timestamp:   time.Now(),
				})
				continue
			}
		}

		canonPath, err := e.Validator.ValidateCleanupCandidate(it)
		if err != nil {
			res.FailedCount++
			res.Outcomes = append(res.Outcomes, models.CleanupItemOutcome{
				CandidateID: it.ID,
				DisplayName: it.DisplayName,
				Path:        it.Path,
				Status:      "failed",
				Method:      methodLabel(dryRun, perm),
				Message:     "Security validation failed: " + err.Error(),
				Timestamp:   time.Now(),
			})
			continue
		}

		e.mu.Lock()
		plan.ExecutedIDs[it.ID] = true
		e.mu.Unlock()

		if dryRun {
			res.SucceededCount++
			res.EstimatedBytes += it.AllocatedSize
			res.Outcomes = append(res.Outcomes, models.CleanupItemOutcome{
				CandidateID:   it.ID,
				DisplayName:   it.DisplayName,
				Path:          canonPath,
				Status:        "dry_run_ok",
				BytesAffected: it.AllocatedSize,
				Method:        "dry_run",
				Message:       "Validated successfully (dry run; no file modified).",
				Timestamp:     time.Now(),
			})
			continue
		}

		if perm {
			if err := e.PermanentFn(canonPath); err != nil {
				res.FailedCount++
				res.Outcomes = append(res.Outcomes, models.CleanupItemOutcome{
					CandidateID: it.ID,
					DisplayName: it.DisplayName,
					Path:        canonPath,
					Status:      "failed",
					Method:      "permanent_delete",
					Message:     err.Error(),
					Timestamp:   time.Now(),
				})
				continue
			}
			res.SucceededCount++
			res.EstimatedBytes += it.AllocatedSize
			res.Outcomes = append(res.Outcomes, models.CleanupItemOutcome{
				CandidateID:   it.ID,
				DisplayName:   it.DisplayName,
				Path:          canonPath,
				Status:        "succeeded",
				BytesAffected: it.AllocatedSize,
				Method:        "permanent_delete",
				Message:       "Permanently deleted.",
				Timestamp:     time.Now(),
			})
			continue
		}

		trashed, err := e.TrashFn(canonPath)
		if err != nil {
			res.FailedCount++
			res.Outcomes = append(res.Outcomes, models.CleanupItemOutcome{
				CandidateID: it.ID,
				DisplayName: it.DisplayName,
				Path:        canonPath,
				Status:      "failed",
				Method:      "trash",
				Message:     err.Error(),
				Timestamp:   time.Now(),
			})
			continue
		}
		res.SucceededCount++
		res.EstimatedBytes += it.AllocatedSize
		res.Outcomes = append(res.Outcomes, models.CleanupItemOutcome{
			CandidateID:   it.ID,
			DisplayName:   it.DisplayName,
			Path:          canonPath,
			Status:        "succeeded",
			BytesAffected: it.AllocatedSize,
			Method:        "trash",
			TrashedPath:   trashed,
			Message:       "Moved to macOS Trash.",
			Timestamp:     time.Now(),
		})
	}

	res.CompletedAt = time.Now()
	if vi, err := darwin.PrimaryVolumeInfo(); err == nil {
		res.VolumeAfter = &vi
	}
	return res, nil
}

func methodLabel(dryRun, perm bool) string {
	if dryRun {
		return "dry_run"
	}
	if perm {
		return "permanent_delete"
	}
	return "trash"
}

func isAppRunningByName(appName string, running map[string]bool) bool {
	lower := strings.ToLower(appName)
	for bid := range running {
		if strings.Contains(bid, strings.ReplaceAll(lower, " ", "")) {
			return true
		}
	}
	return false
}

func newPlanID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return "plan-" + hex.EncodeToString(b[:])
}

func clonePlan(p *models.CleanupPlan) *models.CleanupPlan {
	cp := *p
	cp.Items = append([]models.CleanupCandidate(nil), p.Items...)
	cp.ExecutedIDs = nil
	return &cp
}
