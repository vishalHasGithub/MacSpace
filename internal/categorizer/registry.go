package categorizer

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/preemynence/macspace/internal/models"
)

//go:embed default_categories.json
var embeddedDefaultJSON []byte

const CategorySchemaVersion = 1

var (
	catIDRe  = regexp.MustCompile(`^[a-z0-9_]+$`)
	hexColRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

	defaultRegistry = mustInitDefaultRegistry()
)

type defaultFile struct {
	SchemaVersion int                  `json:"schema_version"`
	Categories    []models.CategoryDef `json:"categories"`
	Extensions    map[string]string    `json:"extensions"`
}

func mustInitDefaultRegistry() *Registry {
	r, err := NewRegistry(embeddedDefaultJSON)
	if err != nil {
		panic("invalid embedded default_categories.json: " + err.Error())
	}
	return r
}

// DefaultRegistry returns the built-in read-only fallback registry.
func DefaultRegistry() *Registry {
	return defaultRegistry
}

// NewDefaultRegistry returns a fresh mutable Registry initialized with built-in defaults.
func NewDefaultRegistry() *Registry {
	return mustInitDefaultRegistry()
}

// Registry merges built-in categories/extensions with backward-compatible user overrides.
// Thread-safe for concurrent scanner reads and UI updates.
type Registry struct {
	mu sync.RWMutex

	defaultCats []models.CategoryDef
	defaultExt  map[string]string

	overrides  models.CategoryOverrides
	configPath string
	warning    string

	// Merged lookup tables rebuilt atomically whenever overrides change.
	cats    []models.CategoryDef
	catByID map[string]models.CategoryDef
	extMap  map[string]string
}

// NewRegistry constructs a Registry from a JSON defaults payload.
func NewRegistry(defaultsJSON []byte) (*Registry, error) {
	var df defaultFile
	if err := json.Unmarshal(defaultsJSON, &df); err != nil {
		return nil, fmt.Errorf("parse default categories: %w", err)
	}
	ext := make(map[string]string, len(df.Extensions))
	for k, v := range df.Extensions {
		nk := NormalizeExtension(k)
		if nk != "" {
			ext[nk] = strings.ToLower(strings.TrimSpace(v))
		}
	}
	r := &Registry{
		defaultCats: df.Categories,
		defaultExt:  ext,
		overrides: models.CategoryOverrides{
			SchemaVersion: CategorySchemaVersion,
			ExtensionMap:  make(map[string]string),
		},
	}
	r.rebuildLocked()
	return r, nil
}

// LoadUserOverrides merges a separate user JSON file on top of built-in defaults.
// Backward compatible: missing files, missing schema_version, partial maps, or
// unknown legacy fields never erase defaults or crash startup.
func (r *Registry) LoadUserOverrides(path string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.configPath = path
	r.warning = ""

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			r.overrides = models.CategoryOverrides{
				SchemaVersion: CategorySchemaVersion,
				ExtensionMap:  make(map[string]string),
			}
			r.rebuildLocked()
			return nil
		}
		r.warning = fmt.Sprintf("Could not read custom categories (%v); using built-in defaults.", err)
		r.rebuildLocked()
		return err
	}

	ov, err := ParseOverridesBackwardCompatible(data)
	if err != nil {
		r.warning = fmt.Sprintf("Custom categories file had an error (%v); preserving file and using built-in defaults.", err)
		r.rebuildLocked()
		return err
	}
	r.overrides = ov
	r.rebuildLocked()
	return nil
}

// ParseOverridesBackwardCompatible accepts both v1 CategoryOverrides JSON and simple
// legacy {".ext": "category_id"} maps so older user configs always keep working.
func ParseOverridesBackwardCompatible(data []byte) (models.CategoryOverrides, error) {
	ov := models.CategoryOverrides{
		SchemaVersion: CategorySchemaVersion,
		ExtensionMap:  make(map[string]string),
	}

	var probe map[string]json.RawMessage
	if err := json.Unmarshal(data, &probe); err != nil {
		return ov, err
	}

	_, hasSchema := probe["schema_version"]
	_, hasExtMap := probe["extension_map"]
	_, hasCustom := probe["custom_categories"]
	_, hasRemoved := probe["removed_defaults"]

	// Legacy flat map fallback: {".myraw": "images"}
	if !hasSchema && !hasExtMap && !hasCustom && !hasRemoved {
		var flat map[string]string
		if err := json.Unmarshal(data, &flat); err == nil {
			for k, v := range flat {
				if nk := NormalizeExtension(k); nk != "" && catIDRe.MatchString(strings.ToLower(strings.TrimSpace(v))) {
					ov.ExtensionMap[nk] = strings.ToLower(strings.TrimSpace(v))
				}
			}
			return ov, nil
		}
	}

	if err := json.Unmarshal(data, &ov); err != nil {
		return ov, err
	}
	if ov.SchemaVersion <= 0 {
		ov.SchemaVersion = CategorySchemaVersion
	}
	cleanExt := make(map[string]string, len(ov.ExtensionMap))
	for k, v := range ov.ExtensionMap {
		nk := NormalizeExtension(k)
		vid := strings.ToLower(strings.TrimSpace(v))
		if nk != "" && catIDRe.MatchString(vid) {
			cleanExt[nk] = vid
		}
	}
	ov.ExtensionMap = cleanExt

	cleanCats := make([]models.CategoryDef, 0, len(ov.CustomCategories))
	for _, c := range ov.CustomCategories {
		id := strings.ToLower(strings.TrimSpace(c.ID))
		if !catIDRe.MatchString(id) || strings.TrimSpace(c.Label) == "" {
			continue
		}
		color := strings.TrimSpace(c.Color)
		if !hexColRe.MatchString(color) {
			color = "#0071e3"
		}
		cleanCats = append(cleanCats, models.CategoryDef{
			ID:          id,
			Label:       strings.TrimSpace(c.Label),
			Color:       color,
			Description: strings.TrimSpace(c.Description),
			Custom:      true,
		})
	}
	ov.CustomCategories = cleanCats
	return ov, nil
}

func (r *Registry) rebuildLocked() {
	cats := make([]models.CategoryDef, 0, len(r.defaultCats)+len(r.overrides.CustomCategories))
	catByID := make(map[string]models.CategoryDef, len(r.defaultCats)+len(r.overrides.CustomCategories))

	for _, c := range r.defaultCats {
		cats = append(cats, c)
		catByID[c.ID] = c
	}
	for _, c := range r.overrides.CustomCategories {
		if existing, ok := catByID[c.ID]; ok {
			// Allow user custom label/color update without removing built-in entry.
			existing.Label = c.Label
			existing.Color = c.Color
			if c.Description != "" {
				existing.Description = c.Description
			}
			existing.Custom = true
			catByID[c.ID] = existing
			for i := range cats {
				if cats[i].ID == c.ID {
					cats[i] = existing
					break
				}
			}
		} else {
			c.Custom = true
			cats = append(cats, c)
			catByID[c.ID] = c
		}
	}

	extMap := make(map[string]string, len(r.defaultExt)+len(r.overrides.ExtensionMap))
	for k, v := range r.defaultExt {
		extMap[k] = v
	}
	for _, rem := range r.overrides.RemovedDefaults {
		delete(extMap, NormalizeExtension(rem))
	}
	for k, v := range r.overrides.ExtensionMap {
		nk := NormalizeExtension(k)
		if nk == "" {
			continue
		}
		// Backward compatibility: if an override references an unknown future/old ID, keep it cleanly
		// as a placeholder category instead of failing or dropping user data.
		if _, ok := catByID[v]; !ok {
			placeholder := models.CategoryDef{
				ID:     v,
				Label:  prettyID(v),
				Color:  "#aeaeb2",
				Custom: true,
			}
			cats = append(cats, placeholder)
			catByID[v] = placeholder
		}
		extMap[nk] = v
	}

	r.cats = cats
	r.catByID = catByID
	r.extMap = extMap
}

// SaveOverrides writes user overrides atomically without touching built-in defaults.
func (r *Registry) saveLocked() error {
	if r.configPath == "" {
		return errors.New("category config path not configured")
	}
	if err := os.MkdirAll(filepath.Dir(r.configPath), 0o700); err != nil {
		return err
	}
	r.overrides.SchemaVersion = CategorySchemaVersion
	data, err := json.MarshalIndent(r.overrides, "", "  ")
	if err != nil {
		return err
	}
	tmp := r.configPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, r.configPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// SetExtension maps a single extension (e.g. ".myraw" or "myraw") to a category ID.
func (r *Registry) SetExtension(ext, categoryID string) error {
	nk := NormalizeExtension(ext)
	if nk == "" {
		return errors.New("invalid file extension (use letters/numbers, e.g. .raw)")
	}
	cid := strings.ToLower(strings.TrimSpace(categoryID))
	if !catIDRe.MatchString(cid) {
		return errors.New("invalid category ID")
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.catByID[cid]; !ok {
		return fmt.Errorf("unknown category %q", cid)
	}
	if r.overrides.ExtensionMap == nil {
		r.overrides.ExtensionMap = make(map[string]string)
	}
	r.overrides.ExtensionMap[nk] = cid
	// Remove from RemovedDefaults if previously suppressed.
	r.overrides.RemovedDefaults = removeString(r.overrides.RemovedDefaults, nk)
	r.rebuildLocked()
	if r.configPath != "" {
		return r.saveLocked()
	}
	return nil
}

// ResetExtension removes a user override for ext, restoring the built-in default if any.
func (r *Registry) ResetExtension(ext string) error {
	nk := NormalizeExtension(ext)
	if nk == "" {
		return errors.New("invalid extension")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.overrides.ExtensionMap, nk)
	r.overrides.RemovedDefaults = removeString(r.overrides.RemovedDefaults, nk)
	r.rebuildLocked()
	if r.configPath != "" {
		return r.saveLocked()
	}
	return nil
}

// AddCustomCategory creates (or updates) a user-defined category.
func (r *Registry) AddCustomCategory(id, label, color, desc string) (models.CategoryDef, error) {
	cid := strings.ToLower(strings.TrimSpace(id))
	if cid == "" {
		cid = slugify(label)
	}
	if !catIDRe.MatchString(cid) {
		return models.CategoryDef{}, errors.New("category ID must use lowercase letters, digits, or underscores")
	}
	lbl := strings.TrimSpace(label)
	if lbl == "" {
		return models.CategoryDef{}, errors.New("category name is required")
	}
	col := strings.TrimSpace(color)
	if !hexColRe.MatchString(col) {
		col = "#0071e3"
	}
	def := models.CategoryDef{
		ID:          cid,
		Label:       lbl,
		Color:       col,
		Description: strings.TrimSpace(desc),
		Custom:      true,
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	updated := false
	for i := range r.overrides.CustomCategories {
		if r.overrides.CustomCategories[i].ID == cid {
			r.overrides.CustomCategories[i] = def
			updated = true
			break
		}
	}
	if !updated {
		r.overrides.CustomCategories = append(r.overrides.CustomCategories, def)
	}
	r.rebuildLocked()
	if r.configPath != "" {
		if err := r.saveLocked(); err != nil {
			return def, err
		}
	}
	return def, nil
}

// ResetAll clears all user overrides and restores pure built-in defaults.
func (r *Registry) ResetAll() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.overrides = models.CategoryOverrides{
		SchemaVersion: CategorySchemaVersion,
		ExtensionMap:  make(map[string]string),
	}
	r.warning = ""
	r.rebuildLocked()
	if r.configPath != "" {
		if err := os.Remove(r.configPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Snapshot returns a thread-safe copy of categories, effective extension map, and user overrides.
func (r *Registry) Snapshot() models.CategoryConfigSnapshot {
	r.mu.RLock()
	defer r.mu.RUnlock()

	cats := make([]models.CategoryDef, len(r.cats))
	copy(cats, r.cats)

	exts := make(map[string]string, len(r.extMap))
	for k, v := range r.extMap {
		exts[k] = v
	}

	ovExt := make(map[string]string, len(r.overrides.ExtensionMap))
	for k, v := range r.overrides.ExtensionMap {
		ovExt[k] = v
	}
	ovCats := make([]models.CategoryDef, len(r.overrides.CustomCategories))
	copy(ovCats, r.overrides.CustomCategories)

	return models.CategoryConfigSnapshot{
		ConfigPath: r.configPath,
		Categories: cats,
		Extensions: exts,
		Overrides: models.CategoryOverrides{
			SchemaVersion:    r.overrides.SchemaVersion,
			CustomCategories: ovCats,
			ExtensionMap:     ovExt,
			RemovedDefaults:  append([]string(nil), r.overrides.RemovedDefaults...),
		},
		Warning: r.warning,
	}
}

// LabelFor returns the friendly display label for any built-in or custom category ID.
func (r *Registry) LabelFor(c models.Category) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if def, ok := r.catByID[string(c)]; ok {
		return def.Label
	}
	return models.CategoryLabel(c)
}

// IsValidCategory reports whether id exists in the merged registry.
func (r *Registry) IsValidCategory(c models.Category) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.catByID[string(c)]
	return ok
}

// LookupExtension resolves a file extension against merged default + user overrides.
func (r *Registry) LookupExtension(ext string) (models.Category, bool) {
	nk := NormalizeExtension(ext)
	if nk == "" {
		return "", false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if cid, ok := r.extMap[nk]; ok {
		return models.Category(cid), true
	}
	return "", false
}

// NormalizeExtension ensures lowercase leading-dot extension without path separators/control chars.
func NormalizeExtension(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || strings.ContainsAny(s, "/\\ \t\r\n\x00") {
		return ""
	}
	if !strings.HasPrefix(s, ".") {
		s = "." + s
	}
	if len(s) < 2 || len(s) > 32 {
		return ""
	}
	for _, ch := range s[1:] {
		if !((ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' || ch == '+') {
			return ""
		}
	}
	return s
}

func slugify(label string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(label)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if r == ' ' || r == '-' || r == '_' {
			if b.Len() > 0 && b.String()[b.Len()-1] != '_' {
				b.WriteByte('_')
			}
		}
	}
	return strings.Trim(b.String(), "_")
}

func prettyID(id string) string {
	parts := strings.Split(id, "_")
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

func removeString(slice []string, target string) []string {
	out := make([]string, 0, len(slice))
	for _, s := range slice {
		if s != target {
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}
