package analyzer

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAnalyzeAndroidProjectsDetectsNDKAndCompileSDK(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "sample_app")
	gradleDir := filepath.Join(proj, "android", "app")
	if err := os.MkdirAll(gradleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, "pubspec.yaml"), []byte("name: sample_app\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gradle := `android {
    compileSdk = 35
    ndkVersion = "26.3.11579264"
}`
	if err := os.WriteFile(filepath.Join(gradleDir, "build.gradle.kts"), []byte(gradle), 0o644); err != nil {
		t.Fatal(err)
	}

	refs := NewDevToolsAnalyzer(t.TempDir()).AnalyzeAndroidProjects([]string{root})
	if len(refs) != 1 {
		t.Fatalf("expected 1 project ref, got %d", len(refs))
	}
	if refs[0].ProjectType != "flutter" {
		t.Fatalf("expected flutter project, got %q", refs[0].ProjectType)
	}
	if refs[0].CompileSDK != "35" {
		t.Fatalf("expected compileSdk 35, got %q", refs[0].CompileSDK)
	}
	if len(refs[0].NDKVersions) != 1 || refs[0].NDKVersions[0] != "26.3.11579264" {
		t.Fatalf("unexpected NDK versions: %+v", refs[0].NDKVersions)
	}
	if refs[0].ResolutionStatus != "confirmed" {
		t.Fatalf("expected confirmed status, got %q", refs[0].ResolutionStatus)
	}
}
