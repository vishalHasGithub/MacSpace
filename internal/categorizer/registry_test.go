package categorizer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/preemynence/macspace/internal/models"
)

func TestRegistryUserOverrideAndCustomCategory(t *testing.T) {
	dir := t.TempDir()
	ovPath := filepath.Join(dir, "categories.json")
	reg := NewDefaultRegistry()
	if err := reg.LoadUserOverrides(ovPath); err != nil {
		t.Fatalf("missing file should succeed gracefully: %v", err)
	}

	// Add a custom category and map a new extension + override an existing one (.csv).
	if _, err := reg.AddCustomCategory("", "Research Notes", "#22aa88", "Personal research files"); err != nil {
		t.Fatal(err)
	}
	if err := reg.SetExtension("rnote", "research_notes"); err != nil {
		t.Fatal(err)
	}
	if err := reg.SetExtension(".csv", "documents"); err != nil {
		t.Fatal(err)
	}

	if got := reg.Classify("/Users/alex/Work/study.rnote", "/Users/alex", false); got != "research_notes" {
		t.Fatalf("expected custom category research_notes, got %q", got)
	}
	if got := reg.Classify("/Users/alex/Work/sheet.csv", "/Users/alex", false); got != models.CategoryDocuments {
		t.Fatalf("expected overridden .csv -> documents, got %q", got)
	}
	// Safety-critical locations remain protected from category overrides.
	if got := reg.Classify("/Users/alex/Library/Caches/foo.csv", "/Users/alex", false); got != models.CategoryAppCaches {
		t.Fatalf("expected cache location rule to win over override, got %q", got)
	}

	// Reload into a brand-new registry instance to verify persistence.
	reg2 := NewDefaultRegistry()
	if err := reg2.LoadUserOverrides(ovPath); err != nil {
		t.Fatal(err)
	}
	if got := reg2.LabelFor("research_notes"); got != "Research Notes" {
		t.Fatalf("expected persisted label Research Notes, got %q", got)
	}
	if got := reg2.Classify("/Users/alex/Work/study.rnote", "/Users/alex", false); got != "research_notes" {
		t.Fatalf("expected persisted mapping, got %q", got)
	}

	// Resetting a single override restores built-in default (.csv -> databases_data).
	if err := reg2.ResetExtension(".csv"); err != nil {
		t.Fatal(err)
	}
	if got := reg2.Classify("/Users/alex/Work/sheet.csv", "/Users/alex", false); got != models.CategoryDatabasesData {
		t.Fatalf("expected restored default databases_data, got %q", got)
	}
}

func TestRegistryBackwardCompatibility(t *testing.T) {
	dir := t.TempDir()

	// 1. Legacy flat map without schema_version.
	legacyPath := filepath.Join(dir, "legacy.json")
	if err := os.WriteFile(legacyPath, []byte(`{".myraw":"images",".oldcat":"legacy_custom"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	reg := NewDefaultRegistry()
	if err := reg.LoadUserOverrides(legacyPath); err != nil {
		t.Fatalf("legacy flat map should load cleanly: %v", err)
	}
	if got := reg.Classify("/Users/alex/shot.myraw", "/Users/alex", false); got != models.CategoryImages {
		t.Fatalf("expected legacy .myraw -> images, got %q", got)
	}
	// Unknown legacy category ID is preserved with a readable placeholder label instead of failing.
	if got := reg.LabelFor("legacy_custom"); got != "Legacy Custom" {
		t.Fatalf("expected placeholder label 'Legacy Custom', got %q", got)
	}
	// Built-in categories added in newer versions remain intact!
	if got := reg.Classify("/Users/alex/Models/m.gguf", "/Users/alex", false); got != models.CategoryAIModels {
		t.Fatalf("expected built-in .gguf -> ai_models preserved, got %q", got)
	}

	// 2. Corrupt JSON fails safely to defaults with a warning (does not delete/overwrite user file).
	corruptPath := filepath.Join(dir, "corrupt.json")
	if err := os.WriteFile(corruptPath, []byte(`{not valid json`), 0o600); err != nil {
		t.Fatal(err)
	}
	regC := NewDefaultRegistry()
	_ = regC.LoadUserOverrides(corruptPath)
	snap := regC.Snapshot()
	if snap.Warning == "" {
		t.Fatal("expected non-fatal warning on corrupt user categories file")
	}
	if got := regC.Classify("/Users/alex/pic.jpg", "/Users/alex", false); got != models.CategoryImages {
		t.Fatalf("expected built-in fallback to work, got %q", got)
	}
	// Original corrupt file must still exist untouched.
	raw, _ := os.ReadFile(corruptPath)
	if string(raw) != `{not valid json` {
		t.Fatal("corrupt user file must never be silently overwritten")
	}
}

func TestNormalizeExtensionRejectsUnsafeInput(t *testing.T) {
	for _, bad := range []string{"", ".", "a/b", "a\\b", "../x", "a b", "bad\x00ext", ".too*glob"} {
		if got := NormalizeExtension(bad); got != "" {
			t.Errorf("NormalizeExtension(%q) = %q, want empty", bad, got)
		}
	}
}
