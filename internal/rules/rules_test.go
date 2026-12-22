package rules

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/preemynence/macspace/internal/security"
)

func TestEmbeddedRulesAllValid(t *testing.T) {
	home := t.TempDir()
	eng := NewEngine(home, "27.3", security.NewValidator(home))
	ruleFS := os.DirFS(filepath.Join("..", ".."))
	if err := eng.LoadFromFS(ruleFS, "resources/rules"); err != nil {
		t.Fatalf("load embedded rules: %v", err)
	}
	if len(eng.Rejected) > 0 {
		t.Fatalf("unexpected rejected rules: %+v", eng.Rejected)
	}
	if len(eng.Rules) < 10 {
		t.Fatalf("expected >= 10 rules, got %d", len(eng.Rules))
	}
}

func TestInvalidRulesFailClosed(t *testing.T) {
	home := t.TempDir()
	eng := NewEngine(home, "27.3", security.NewValidator(home))

	cases := []struct {
		name string
		json string
	}{
		{
			name: "shell_command_field_rejected",
			json: `{"schema_version":1,"id":"bad.shell","version":"1.0.0","display_name":"x","description":"x","category":"application_caches","application":{"name":"x","bundle_ids":[],"running_check":"none"},"supported_macos":{"min":"13.0","max":""},"allowed_roots":["$HOME/Library/Caches/Foo"],"excluded_paths":[],"match":{"relative_globs":["*"],"min_age_hours":0,"entry_types":["file"],"exclude_symlinks":true,"exclude_cloud_placeholders":true},"risk":"LOW_RISK","dependencies":{"check_id":"none"},"cleanup":{"handler_id":"trash_validated_path","strategy":"move_to_trash","reversible":true,"requires_confirmation":true,"auto_selectable":false},"regeneration":"x","user_explanation":"x","shell":"rm -rf /"}`,
		},
		{
			name: "untrusted_handler_rejected",
			json: `{"schema_version":1,"id":"bad.handler","version":"1.0.0","display_name":"x","description":"x","category":"application_caches","application":{"name":"x","bundle_ids":[],"running_check":"none"},"supported_macos":{"min":"13.0","max":""},"allowed_roots":["$HOME/Library/Caches/Foo"],"excluded_paths":[],"match":{"relative_globs":["*"],"min_age_hours":0,"entry_types":["file"],"exclude_symlinks":true,"exclude_cloud_placeholders":true},"risk":"LOW_RISK","dependencies":{"check_id":"none"},"cleanup":{"handler_id":"exec_bash","strategy":"move_to_trash","reversible":true,"requires_confirmation":true,"auto_selectable":false},"regeneration":"x","user_explanation":"x"}`,
		},
		{
			name: "auto_select_review_required_rejected",
			json: `{"schema_version":1,"id":"bad.auto","version":"1.0.0","display_name":"x","description":"x","category":"downloads","application":{"name":"x","bundle_ids":[],"running_check":"none"},"supported_macos":{"min":"13.0","max":""},"allowed_roots":["$HOME/Library/Caches/Foo"],"excluded_paths":[],"match":{"relative_globs":["*"],"min_age_hours":0,"entry_types":["file"],"exclude_symlinks":true,"exclude_cloud_placeholders":true},"risk":"REVIEW_REQUIRED","dependencies":{"check_id":"none"},"cleanup":{"handler_id":"trash_validated_path","strategy":"move_to_trash","reversible":true,"requires_confirmation":true,"auto_selectable":true},"regeneration":"x","user_explanation":"x"}`,
		},
		{
			name: "protected_root_rejected",
			json: `{"schema_version":1,"id":"bad.root","version":"1.0.0","display_name":"x","description":"x","category":"system_files","application":{"name":"x","bundle_ids":[],"running_check":"none"},"supported_macos":{"min":"13.0","max":""},"allowed_roots":["/System/Library"],"excluded_paths":[],"match":{"relative_globs":["*"],"min_age_hours":0,"entry_types":["file"],"exclude_symlinks":true,"exclude_cloud_placeholders":true},"risk":"LOW_RISK","dependencies":{"check_id":"none"},"cleanup":{"handler_id":"trash_validated_path","strategy":"move_to_trash","reversible":true,"requires_confirmation":true,"auto_selectable":false},"regeneration":"x","user_explanation":"x"}`,
		},
		{
			name: "disable_symlink_exclusion_rejected",
			json: `{"schema_version":1,"id":"bad.sym","version":"1.0.0","display_name":"x","description":"x","category":"application_caches","application":{"name":"x","bundle_ids":[],"running_check":"none"},"supported_macos":{"min":"13.0","max":""},"allowed_roots":["$HOME/Library/Caches/Foo"],"excluded_paths":[],"match":{"relative_globs":["*"],"min_age_hours":0,"entry_types":["file"],"exclude_symlinks":false,"exclude_cloud_placeholders":true},"risk":"LOW_RISK","dependencies":{"check_id":"none"},"cleanup":{"handler_id":"trash_validated_path","strategy":"move_to_trash","reversible":true,"requires_confirmation":true,"auto_selectable":false},"regeneration":"x","user_explanation":"x"}`,
		},
	}

	for _, tc := range cases {
		if _, err := eng.ParseAndValidate([]byte(tc.json), tc.name+".json"); err == nil {
			t.Errorf("case %s: expected validation error, got nil", tc.name)
		}
	}
}
