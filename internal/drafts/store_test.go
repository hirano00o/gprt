package drafts

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestNew_CreatesDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "drafts")
	if _, err := New(dir); err != nil {
		t.Fatalf("New() error = %v", err)
	}
	info, err := statDir(dir)
	if err != nil {
		t.Fatalf("stat dir: %v", err)
	}
	if !info.IsDir() {
		t.Fatalf("New() did not create a directory at %s", dir)
	}
}

func TestStore_SaveLoad_RoundTrip(t *testing.T) {
	s := newTestStore(t)
	k := Key{PR: "github.com/o/r#1", Kind: KindComment, Anchor: "issue"}

	if err := s.Save(k, "hello world"); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	got, ok, err := s.Load(k)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !ok {
		t.Fatal("Load() ok = false, want true")
	}
	if got.Text != "hello world" {
		t.Errorf("Load().Text = %q, want %q", got.Text, "hello world")
	}
	if got.Key != k {
		t.Errorf("Load().Key = %+v, want %+v", got.Key, k)
	}
	if got.UpdatedAt.IsZero() {
		t.Error("Load().UpdatedAt is zero, want non-zero")
	}
}

func TestStore_Load_Missing(t *testing.T) {
	s := newTestStore(t)
	k := Key{PR: "github.com/o/r#1", Kind: KindComment, Anchor: "issue"}

	_, ok, err := s.Load(k)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if ok {
		t.Fatal("Load() ok = true for a draft never saved, want false")
	}
}

func TestStore_Save_EmptyTextDeletes(t *testing.T) {
	s := newTestStore(t)
	k := Key{PR: "github.com/o/r#1", Kind: KindComment, Anchor: "issue"}

	if err := s.Save(k, "some text"); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if err := s.Save(k, ""); err != nil {
		t.Fatalf("Save(\"\") error = %v", err)
	}

	_, ok, err := s.Load(k)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if ok {
		t.Error("Load() ok = true after saving empty text, want false (no empty draft files)")
	}
}

func TestStore_Delete_Missing(t *testing.T) {
	s := newTestStore(t)
	k := Key{PR: "github.com/o/r#1", Kind: KindComment, Anchor: "issue"}

	if err := s.Delete(k); err != nil {
		t.Errorf("Delete() on a never-saved key error = %v, want nil", err)
	}
}

func TestStore_Delete_RemovesSaved(t *testing.T) {
	s := newTestStore(t)
	k := Key{PR: "github.com/o/r#1", Kind: KindComment, Anchor: "issue"}

	if err := s.Save(k, "text"); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if err := s.Delete(k); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	_, ok, err := s.Load(k)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if ok {
		t.Error("Load() ok = true after Delete, want false")
	}
}

func TestStore_List_OrderedByUpdatedAtDesc(t *testing.T) {
	s := newTestStore(t)
	pr := "github.com/o/r#1"

	times := []time.Time{
		time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC),
	}
	anchors := []string{"a", "b", "c"}
	for i, anchor := range anchors {
		when := times[i]
		s.now = func() time.Time { return when }
		if err := s.Save(Key{PR: pr, Kind: KindComment, Anchor: anchor}, "text-"+anchor); err != nil {
			t.Fatalf("Save() error = %v", err)
		}
	}

	list, err := s.List(pr)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("List() returned %d drafts, want 3", len(list))
	}
	wantOrder := []string{"b", "c", "a"} // Sep 3, Sep 2, Sep 1
	for i, want := range wantOrder {
		if list[i].Key.Anchor != want {
			t.Errorf("List()[%d].Key.Anchor = %q, want %q", i, list[i].Key.Anchor, want)
		}
	}
}

func TestStore_List_EmptyForUnknownPR(t *testing.T) {
	s := newTestStore(t)
	list, err := s.List("github.com/o/r#999")
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(list) != 0 {
		t.Errorf("List() = %+v, want empty", list)
	}
}

func TestStore_List_CorruptFileTolerance(t *testing.T) {
	s := newTestStore(t)
	pr := "github.com/o/r#1"

	if err := s.Save(Key{PR: pr, Kind: KindComment, Anchor: "good"}, "text"); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	corruptPath := filepath.Join(s.prDir(pr), "corrupt.json")
	if err := os.WriteFile(corruptPath, []byte("{not valid json"), 0o600); err != nil {
		t.Fatalf("write corrupt file: %v", err)
	}

	list, err := s.List(pr)
	if err == nil {
		t.Error("List() error = nil, want a non-nil aggregated error for the corrupt file")
	}
	if len(list) != 1 {
		t.Fatalf("List() returned %d drafts, want 1 (corrupt file skipped)", len(list))
	}
	if list[0].Key.Anchor != "good" {
		t.Errorf("List()[0].Key.Anchor = %q, want %q", list[0].Key.Anchor, "good")
	}
}

func TestStore_Count(t *testing.T) {
	s := newTestStore(t)
	pr := "github.com/o/r#1"

	if n, err := s.Count(pr); err != nil || n != 0 {
		t.Fatalf("Count() = (%d, %v), want (0, nil)", n, err)
	}

	if err := s.Save(Key{PR: pr, Kind: KindComment, Anchor: "a"}, "text"); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if err := s.Save(Key{PR: pr, Kind: KindComment, Anchor: "b"}, "text"); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	if n, err := s.Count(pr); err != nil || n != 2 {
		t.Fatalf("Count() = (%d, %v), want (2, nil)", n, err)
	}
}

// TestStore_Count_DoesNotDecodeFiles asserts Count is a plain directory
// listing, not len(List(pr)): a corrupt draft file makes List fail to
// decode it (and report the aggregated error), but Count must still
// count it — and, crucially, without returning that decode error at
// all — since gprt's own status bar calls Count on every render and
// cannot afford to read and unmarshal every draft file that often.
func TestStore_Count_DoesNotDecodeFiles(t *testing.T) {
	s := newTestStore(t)
	pr := "github.com/o/r#1"

	if err := s.Save(Key{PR: pr, Kind: KindComment, Anchor: "good"}, "text"); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	corruptPath := filepath.Join(s.prDir(pr), "corrupt.json")
	if err := os.WriteFile(corruptPath, []byte("{not valid json"), 0o600); err != nil {
		t.Fatalf("write corrupt file: %v", err)
	}

	n, err := s.Count(pr)
	if err != nil {
		t.Fatalf("Count() error = %v, want nil (a corrupt file must not surface a decode error here)", err)
	}
	if n != 2 {
		t.Fatalf("Count() = %d, want 2 (both draft files present, decodable or not)", n)
	}
}

func TestStore_Permissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission bits are not meaningful on Windows")
	}
	dir := t.TempDir()
	root := filepath.Join(dir, "state")
	s, err := New(root)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatalf("stat root: %v", err)
	}
	if perm := rootInfo.Mode().Perm(); perm != 0o700 {
		t.Errorf("root dir mode = %o, want 0700", perm)
	}

	k := Key{PR: "github.com/o/r#1", Kind: KindComment, Anchor: "issue"}
	if err := s.Save(k, "text"); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	prInfo, err := os.Stat(s.prDir(k.PR))
	if err != nil {
		t.Fatalf("stat pr dir: %v", err)
	}
	if perm := prInfo.Mode().Perm(); perm != 0o700 {
		t.Errorf("pr dir mode = %o, want 0700", perm)
	}

	fileInfo, err := os.Stat(s.filePath(k))
	if err != nil {
		t.Fatalf("stat draft file: %v", err)
	}
	if perm := fileInfo.Mode().Perm(); perm != 0o600 {
		t.Errorf("draft file mode = %o, want 0600", perm)
	}
}

func TestStore_ConcurrentSaves(t *testing.T) {
	s := newTestStore(t)
	pr := "github.com/o/r#1"

	const n = 20
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func(i int) {
			defer wg.Done()
			k := Key{PR: pr, Kind: KindComment, Anchor: fmt.Sprintf("anchor-%d", i%4)}
			if err := s.Save(k, fmt.Sprintf("text-%d", i)); err != nil {
				t.Errorf("Save() error = %v", err)
			}
		}(i)
	}
	wg.Wait()

	if _, err := s.List(pr); err != nil {
		t.Errorf("List() error = %v", err)
	}
}

// removeDraftFilesBehindBack deletes pr's directory without going through
// the Store, so a later read that still returns the old data can only have
// come from memory.
func removeDraftFilesBehindBack(t *testing.T, s *Store, pr string) {
	t.Helper()
	if err := os.RemoveAll(s.prDir(pr)); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}
}

func TestStore_ListAndCount_ServedFromCacheAfterFirstList(t *testing.T) {
	s := newTestStore(t)
	pr := "github.com/o/r#1"
	if err := s.Save(Key{PR: pr, Kind: KindComment, Anchor: "a"}, "text"); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if list, err := s.List(pr); err != nil || len(list) != 1 {
		t.Fatalf("first List() = (%v, %v), want 1 draft", list, err)
	}

	removeDraftFilesBehindBack(t, s, pr)

	list, err := s.List(pr)
	if err != nil || len(list) != 1 || list[0].Text != "text" {
		t.Errorf("List() after disk removal = (%v, %v), want the cached draft", list, err)
	}
	if n, err := s.Count(pr); err != nil || n != 1 {
		t.Errorf("Count() after disk removal = (%d, %v), want (1, nil) from cache", n, err)
	}
}

func TestStore_Count_ServedFromCacheAfterFirstCount(t *testing.T) {
	s := newTestStore(t)
	pr := "github.com/o/r#1"
	if err := s.Save(Key{PR: pr, Kind: KindComment, Anchor: "a"}, "text"); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if n, err := s.Count(pr); err != nil || n != 1 {
		t.Fatalf("first Count() = (%d, %v), want (1, nil)", n, err)
	}

	removeDraftFilesBehindBack(t, s, pr)

	if n, err := s.Count(pr); err != nil || n != 1 {
		t.Errorf("Count() after disk removal = (%d, %v), want (1, nil) from cache", n, err)
	}
}

func TestStore_Cache_FollowsSaveAndDelete(t *testing.T) {
	s := newTestStore(t)
	pr := "github.com/o/r#1"
	a := Key{PR: pr, Kind: KindComment, Anchor: "a"}
	b := Key{PR: pr, Kind: KindComment, Anchor: "b"}
	tick := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	s.now = func() time.Time { tick = tick.Add(time.Hour); return tick }

	// Prime the cache while the PR has no directory at all.
	if list, err := s.List(pr); err != nil || len(list) != 0 {
		t.Fatalf("List() = (%v, %v), want empty", list, err)
	}
	steps := []struct {
		name      string
		do        func() error
		wantOrder []string
	}{
		{"save a", func() error { return s.Save(a, "1") }, []string{"a"}},
		{"save b", func() error { return s.Save(b, "2") }, []string{"b", "a"}},
		{"resave a moves it first", func() error { return s.Save(a, "3") }, []string{"a", "b"}},
		{"delete a", func() error { return s.Delete(a) }, []string{"b"}},
		{"empty text deletes b", func() error { return s.Save(b, "") }, nil},
	}
	for _, st := range steps {
		if err := st.do(); err != nil {
			t.Fatalf("%s: %v", st.name, err)
		}
		list, err := s.List(pr)
		if err != nil {
			t.Fatalf("%s: List() error = %v", st.name, err)
		}
		var got []string
		for _, d := range list {
			got = append(got, d.Key.Anchor)
		}
		if !slices.Equal(got, st.wantOrder) {
			t.Errorf("%s: List() anchors = %v, want %v", st.name, got, st.wantOrder)
		}
		if n, err := s.Count(pr); err != nil || n != len(st.wantOrder) {
			t.Errorf("%s: Count() = (%d, %v), want %d", st.name, n, err, len(st.wantOrder))
		}
	}
}

func TestStore_CountOnlyCache_FollowsSaveAndDelete(t *testing.T) {
	s := newTestStore(t)
	pr := "github.com/o/r#1"
	a := Key{PR: pr, Kind: KindComment, Anchor: "a"}
	if n, _ := s.Count(pr); n != 0 {
		t.Fatalf("Count() = %d, want 0", n)
	}
	if err := s.Save(a, "x"); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Count(pr); err != nil || n != 1 {
		t.Errorf("Count() after Save = (%d, %v), want 1", n, err)
	}
	if err := s.Delete(a); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Count(pr); err != nil || n != 0 {
		t.Errorf("Count() after Delete = (%d, %v), want 0", n, err)
	}
}

func TestStore_List_ReturnsCopyNotCache(t *testing.T) {
	s := newTestStore(t)
	pr := "github.com/o/r#1"
	if err := s.Save(Key{PR: pr, Kind: KindComment, Anchor: "a"}, "text"); err != nil {
		t.Fatal(err)
	}
	first, _ := s.List(pr)
	first[0].Text = "mutated"
	second, _ := s.List(pr)
	if second[0].Text != "text" {
		t.Errorf("List() text = %q after caller mutation, want %q", second[0].Text, "text")
	}
}

func TestStore_Delete_RemovesEmptyPRDirButKeepsNonEmpty(t *testing.T) {
	s := newTestStore(t)
	pr := "github.com/o/r#1"
	a := Key{PR: pr, Kind: KindComment, Anchor: "a"}
	b := Key{PR: pr, Kind: KindComment, Anchor: "b"}
	for _, k := range []Key{a, b} {
		if err := s.Save(k, "x"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Delete(a); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.prDir(pr)); err != nil {
		t.Errorf("PR dir stat after deleting one of two drafts = %v, want it kept", err)
	}
	if err := s.Delete(b); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.prDir(pr)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("PR dir stat after deleting the last draft = %v, want not-exist", err)
	}
}
