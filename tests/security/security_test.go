package security_test

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/preemynence/macspace/internal/cleanup"
	"github.com/preemynence/macspace/internal/models"
	"github.com/preemynence/macspace/internal/platform/darwin"
	"github.com/preemynence/macspace/internal/security"
)

func TestProtectedLocationsBlocked(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	v := security.NewValidator(home)

	blockedPaths := []string{
		"/System/Library/CoreServices",
		"/usr/bin/ls",
		"/bin/sh",
		"/private/etc/hosts",
		"/Library/Keychains/System.keychain",
		filepath.Join(home, ".ssh", "id_rsa"),
		filepath.Join(home, ".gnupg", "secring.gpg"),
		filepath.Join(home, "Library", "Keychains", "login.keychain-db"),
		filepath.Join(home, "Library", "Mail", "V10"),
		filepath.Join(home, "Library", "Messages", "chat.db"),
		filepath.Join(home, "Library", "Mobile Documents", "com~apple~CloudDocs", "tax.pdf"),
		filepath.Join(home, "Library", "CloudStorage", "GoogleDrive", "file"),
		filepath.Join(home, "Pictures", "Photos Library.photoslibrary", "originals", "1.jpg"),
		filepath.Join(home, "Library", "Application Support", "Google", "Chrome", "Default", "Login Data"),
		filepath.Join(home, "Library", "Application Support", "Google", "Chrome", "Default", "Cookies"),
		filepath.Join(home, "Library", "Application Support", "Google", "Chrome", "Default", "Bookmarks"),
		filepath.Join(home, "Library", "Application Support"),
		filepath.Join(home, "Library", "Caches"),
		filepath.Join(home, "Documents", "important.pdf"),
	}
	for _, p := range blockedPaths {
		if blocked, _ := v.IsProtectedPath(p, false); !blocked {
			t.Errorf("expected protected path to be blocked: %q", p)
		}
	}
}

func TestSymlinkEscapeRejected(t *testing.T) {
	root := t.TempDir()
	secretDir := t.TempDir()
	secretFile := filepath.Join(secretDir, "secret.txt")
	if err := os.WriteFile(secretFile, []byte("TOP SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}
	escapeLink := filepath.Join(root, "cache_entry")
	if err := os.Symlink(secretFile, escapeLink); err != nil {
		t.Fatal(err)
	}

	v := security.NewValidator(filepath.Join(t.TempDir(), "home"))
	v.AllowTempRoots = []string{root}

	cand := models.CleanupCandidate{
		ID:          "c-sym",
		DisplayName: "symlink escape",
		Path:        escapeLink,
		AllowedRoot: root,
		Source:      "rule",
		Risk:        models.RiskLow,
	}
	if _, err := v.ValidateCleanupCandidate(cand); err == nil {
		t.Fatal("expected symlink escape to be rejected")
	}
}

func TestTOCTOURaceFileReplacedRejected(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "cache.tmp")
	if err := os.WriteFile(target, []byte("original-cache"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := darwin.LstatFile(target)
	if err != nil {
		t.Fatal(err)
	}

	// Simulate file replacement (new inode & content) after scanning.
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("replaced-precious-data"), 0o644); err != nil {
		t.Fatal(err)
	}

	v := security.NewValidator(filepath.Join(t.TempDir(), "home"))
	v.AllowTempRoots = []string{root}

	cand := models.CleanupCandidate{
		ID:          "c-toctou",
		DisplayName: "replaced file",
		Path:        target,
		AllowedRoot: root,
		Source:      "rule",
		Risk:        models.RiskLow,
		Identity:    st.ToIdentity(),
	}
	if _, err := v.ValidateCleanupCandidate(cand); err == nil {
		t.Fatal("expected TOCTOU replaced file to be rejected")
	}
}

func TestImmutablePlanDryRunAndDoubleConfirmation(t *testing.T) {
	root := t.TempDir()
	f := filepath.Join(root, "safe_cache.tmp")
	if err := os.WriteFile(f, []byte("cache-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := darwin.LstatFile(f)
	if err != nil {
		t.Fatal(err)
	}

	v := security.NewValidator(filepath.Join(t.TempDir(), "home"))
	v.AllowTempRoots = []string{root}
	exec := cleanup.NewExecutor(v)
	trashed := []string{}
	exec.TrashFn = func(p string) (string, error) {
		trashed = append(trashed, p)
		return filepath.Join(root, ".fake_trash", filepath.Base(p)), nil
	}

	cand := models.CleanupCandidate{
		ID:            "cand-1",
		DisplayName:   "safe_cache.tmp",
		Path:          f,
		AllowedRoot:   root,
		Source:        "rule",
		Risk:          models.RiskLow,
		AllocatedSize: st.AllocatedSize,
		Identity:      st.ToIdentity(),
	}

	// 1. Dry run leaves file intact and calls TrashFn 0 times.
	dryPlan, err := exec.CreatePlan([]models.CleanupCandidate{cand}, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exec.Execute(context.Background(), dryPlan.PlanID, false, false, nil); err == nil {
		t.Fatal("expected unconfirmed execution to fail")
	}
	res, err := exec.Execute(context.Background(), dryPlan.PlanID, true, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.SucceededCount != 1 || len(trashed) != 0 {
		t.Fatalf("unexpected dry run result: %+v trashed=%d", res, len(trashed))
	}
	// Re-executing same plan must fail.
	if _, err := exec.Execute(context.Background(), dryPlan.PlanID, true, false, nil); err == nil {
		t.Fatal("expected re-execution of completed plan to fail")
	}

	// 2. Permanent delete requires separate confirmation flag.
	permPlan, err := exec.CreatePlan([]models.CleanupCandidate{cand}, false, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exec.Execute(context.Background(), permPlan.PlanID, true, false, nil); err == nil {
		t.Fatal("expected permanent delete without permanentConfirmed=true to fail")
	}

	// 3. Trash-first plan invokes TrashFn only.
	trashPlan, err := exec.CreatePlan([]models.CleanupCandidate{cand}, false, false)
	if err != nil {
		t.Fatal(err)
	}
	res, err = exec.Execute(context.Background(), trashPlan.PlanID, true, false, nil)
	if err != nil || res.SucceededCount != 1 || len(trashed) != 1 {
		t.Fatalf("expected trash execution success, got res=%+v err=%v trashed=%d", res, err, len(trashed))
	}
}

func TestConcurrentValidatorRaceSafety(t *testing.T) {
	root := t.TempDir()
	f := filepath.Join(root, "race.tmp")
	if err := os.WriteFile(f, []byte("initial"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := darwin.LstatFile(f)
	if err != nil {
		t.Fatal(err)
	}
	v := security.NewValidator(filepath.Join(t.TempDir(), "home"))
	v.AllowTempRoots = []string{root}

	cand := models.CleanupCandidate{
		ID:          "c-race",
		DisplayName: "race.tmp",
		Path:        f,
		AllowedRoot: root,
		Source:      "rule",
		Risk:        models.RiskLow,
		Identity:    st.ToIdentity(),
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				_, _ = v.ValidateCleanupCandidate(cand)
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for j := 0; j < 20; j++ {
			_ = os.Chtimes(f, time.Now(), time.Now().Add(time.Duration(j)*time.Second))
		}
	}()
	wg.Wait()
}
