package categorizer

import (
	"testing"

	"github.com/preemynence/macspace/internal/models"
)

func TestClassifyAcrossUserPersonas(t *testing.T) {
	home := "/Users/alex"
	cases := []struct {
		name  string
		path  string
		cloud bool
		want  models.Category
	}{
		{"photographer RAW", "/Users/alex/Shoots/IMG_1024.CR3", false, models.CategoryImages},
		{"Lightroom catalog", "/Users/alex/Pictures/Lightroom Library.lrlibrary/previews/p1.bin", false, models.CategoryImages},
		{"video editor BRAW", "/Users/alex/Projects/clip.braw", false, models.CategoryVideos},
		{"Final Cut bundle", "/Users/alex/Movies/Vlog.fcpbundle/Render Files/abc", false, models.CategoryVideos},
		{"Adobe Media Cache", "/Users/alex/Library/Application Support/Adobe/Common/Media Cache Files/foo.cfa", false, models.CategoryAppCaches},
		{"musician Kontakt lib", "/Users/alex/Samples/GrandPiano.nki", false, models.CategoryAudio},
		{"Logic Pro library", "/Users/alex/Library/Audio/Apple Loops/drum.caf", false, models.CategoryAudio},
		{"graphic designer PSD", "/Users/alex/Brand/poster.psb", false, models.CategoryDesignCreative},
		{"UI designer Figma", "/Users/alex/Design/app.fig", false, models.CategoryDesignCreative},
		{"3D Blender file", "/Users/alex/3D/scene.blend", false, models.CategoryModels3D},
		{"CAD STEP file", "/Users/alex/Engineering/part.step", false, models.CategoryModels3D},
		{"student ebook", "/Users/alex/Books/biology.epub", false, models.CategoryEbooks},
		{"font file", "/Users/alex/Library/Fonts/Inter.otf", false, models.CategoryFonts},
		{"Steam game", "/Users/alex/Library/Application Support/Steam/steamapps/common/Game/data.bin", false, models.CategoryGames},
		{"iPhone backup", "/Users/alex/Library/Application Support/MobileSync/Backup/0001/manifest.db", false, models.CategoryBackups},
		{"Ollama AI model", "/Users/alex/.ollama/models/blobs/sha256-abc", false, models.CategoryAIModels},
		{"GGUF LLM weights", "/Users/alex/Models/llama.gguf", false, models.CategoryAIModels},
		{"Parquet dataset", "/Users/alex/Data/events.parquet", false, models.CategoryDatabasesData},
		{"office spreadsheet", "/Users/alex/Work/budget.xlsx", false, models.CategoryDocuments},
		{"mail archive", "/Users/alex/Archive/inbox.mbox", false, models.CategoryMailMessages},
		{"Docker container VM disk", "/Users/alex/Library/Containers/com.docker.docker/Data/vms/0/data/Docker.raw", false, models.CategoryVirtualMachines},
		{"cloud placeholder", "/Users/alex/Documents/huge.mov", true, models.CategoryCloudManaged},
		{"developer jar", "/Users/alex/app/lib/foo.jar", false, models.CategoryDeveloperTools},
		{"unknown extension", "/Users/alex/misc/mystery.xyz999", false, models.CategoryUnknown},
	}

	for _, tc := range cases {
		if got := Classify(tc.path, home, tc.cloud); got != tc.want {
			t.Errorf("%s (%q): got %q, want %q", tc.name, tc.path, got, tc.want)
		}
	}
}
