package store

import (
	"testing"

	"github.com/hirano00o/gprt/internal/model"
)

// TestParseFilesPage_DropsRawPatch pins that the raw unified-diff text is
// not retained next to the parsed hunks (it would double the memory of
// every previewed pull request), while the input page - which
// cacheFilesPage writes to disk - keeps it.
func TestParseFilesPage_DropsRawPatch(t *testing.T) {
	const patch = "@@ -1 +1 @@\n-x\n+y"
	in := []model.ChangedFile{
		changedFile("a.go", patch),
		changedFile("bad.go", "not a patch"),
		{Path: "img.png", Status: model.FileStatusModified},
	}
	entries := parseFilesPage(in, 4)

	for _, e := range entries {
		if e.File.Patch != "" {
			t.Errorf("%s: File.Patch = %q, want it dropped", e.File.Path, e.File.Patch)
		}
	}
	if len(entries[0].Hunks) != 1 {
		t.Errorf("a.go hunks = %d, want 1", len(entries[0].Hunks))
	}
	if in[0].Patch != patch {
		t.Errorf("input page Patch = %q, want it untouched for the disk cache", in[0].Patch)
	}
}
