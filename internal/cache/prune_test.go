package cache

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func setMtime(t *testing.T, path string, age time.Duration) {
	t.Helper()
	mt := time.Now().Add(-age)
	if err := os.Chtimes(path, mt, mt); err != nil {
		t.Fatalf("Chtimes() error = %v", err)
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// pruneStore puts n entries with a fresh Store afterwards, so memory is
// empty and Prune sees only what is on disk.
func pruneStore(t *testing.T, n int) (*Store, []string) {
	t.Helper()
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	paths := make([]string, n)
	for i := range n {
		putN(t, s, i)
		paths[i] = s.path(lruKey(t, i))
	}
	fresh, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	return fresh, paths
}

func TestPrune_RemovesEntriesOlderThanMaxAge(t *testing.T) {
	s, paths := pruneStore(t, 3)
	setMtime(t, paths[0], defaultMaxAge+time.Hour)
	setMtime(t, paths[1], defaultMaxAge-time.Hour)
	if err := s.Prune(context.Background()); err != nil {
		t.Fatalf("Prune() error = %v", err)
	}
	if exists(paths[0]) {
		t.Error("entry older than maxAge was kept")
	}
	if !exists(paths[1]) || !exists(paths[2]) {
		t.Error("entries younger than maxAge were removed")
	}
}

func TestPrune_OverBudgetRemovesLeastRecentlyUsedFirst(t *testing.T) {
	s, paths := pruneStore(t, 4)
	for i, p := range paths {
		// paths[0] is the oldest, paths[3] the newest.
		setMtime(t, p, time.Duration(4-i)*time.Hour)
	}
	fi, err := os.Stat(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	s.diskBudget = fi.Size()*2 + fi.Size()/2 // room for two files
	if err := s.Prune(context.Background()); err != nil {
		t.Fatalf("Prune() error = %v", err)
	}
	for i, want := range []bool{false, false, true, true} {
		if got := exists(paths[i]); got != want {
			t.Errorf("entry %d exists = %v, want %v", i, got, want)
		}
	}
}

func TestPrune_KeepsMemoryResidentEntries(t *testing.T) {
	s, paths := pruneStore(t, 2)
	setMtime(t, paths[0], defaultMaxAge+time.Hour)
	if _, ok, err := s.Get(lruKey(t, 0)); !ok || err != nil { // loads into memory
		t.Fatalf("Get() = (%v, %v)", ok, err)
	}
	setMtime(t, paths[0], defaultMaxAge+time.Hour) // Get touched it
	if err := s.Prune(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !exists(paths[0]) {
		t.Error("an entry resident in memory must not lose its disk copy")
	}
}

func TestPrune_RemovesEmptyDirsAndSparesForeignFiles(t *testing.T) {
	s, paths := pruneStore(t, 1)
	setMtime(t, paths[0], defaultMaxAge+time.Hour)
	outside := filepath.Join(s.dir, "unrelated.json")
	inside := filepath.Join(filepath.Dir(paths[0]), "notes.txt")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	setMtime(t, outside, defaultMaxAge+time.Hour)
	setMtime(t, inside, defaultMaxAge+time.Hour)

	if err := s.Prune(context.Background()); err != nil {
		t.Fatal(err)
	}
	if exists(paths[0]) {
		t.Error("expired entry kept")
	}
	if !exists(outside) {
		t.Error("file outside the v1 tree was touched")
	}
	if !exists(inside) {
		t.Error("non-cache file inside the v1 tree was touched")
	}
	if !exists(filepath.Join(s.dir, "v1")) {
		t.Error("v1 root must stay")
	}

	// With the foreign file gone, the now-empty chain below v1 is removed.
	if err := os.Remove(inside); err != nil {
		t.Fatal(err)
	}
	if err := s.Prune(context.Background()); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(s.dir, "v1"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("empty directories left under v1: %v", entries)
	}
}

func TestPrune_ContextCancelled(t *testing.T) {
	s, paths := pruneStore(t, 1)
	setMtime(t, paths[0], defaultMaxAge+time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := s.Prune(ctx); err == nil {
		t.Error("Prune() on a cancelled context returned nil")
	}
}

func TestPrune_MissingTreeIsNotAnError(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Prune(context.Background()); err != nil {
		t.Errorf("Prune() on an empty cache = %v, want nil", err)
	}
}

func TestGet_DiskHitRefreshesMtime(t *testing.T) {
	s, paths := pruneStore(t, 1)
	setMtime(t, paths[0], 48*time.Hour)
	if _, ok, err := s.Get(lruKey(t, 0)); !ok || err != nil {
		t.Fatalf("Get() = (%v, %v)", ok, err)
	}
	fi, err := os.Stat(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	if age := time.Since(fi.ModTime()); age > time.Minute {
		t.Errorf("mtime age after disk hit = %v, want ~0", age)
	}
}
