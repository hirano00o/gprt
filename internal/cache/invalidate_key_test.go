package cache

import (
	"os"
	"sync"
	"testing"
	"time"

	"github.com/hirano00o/gprt/internal/model"
)

func TestStore_Invalidate_RemovesOnlyThatKey(t *testing.T) {
	t.Parallel()
	store, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	pr := model.PRRef{Repo: model.RepoRef{Host: "github.com", Owner: "hirano00o", Name: "gprt"}, Number: 42}
	detail := Key{Host: "github.com", Login: "octocat", PR: &pr, Rest: "detail"}
	files := Key{Host: "github.com", Login: "octocat", PR: &pr, Rest: "files/page-1"}
	for _, k := range []Key{detail, files} {
		if err := store.Put(k, Entry{Body: []byte("{}"), ETag: "e", FetchedAt: time.Now()}); err != nil {
			t.Fatalf("Put(%+v) error = %v", k, err)
		}
	}

	if err := store.Invalidate(detail); err != nil {
		t.Fatalf("Invalidate() error = %v", err)
	}

	if _, ok, err := store.Get(detail); ok || err != nil {
		t.Errorf("Get(detail) = (ok=%v, err=%v) after Invalidate, want (false, nil)", ok, err)
	}
	if _, err := os.Stat(store.path(detail)); !os.IsNotExist(err) {
		t.Errorf("detail file still on disk after Invalidate, Stat error = %v", err)
	}
	e, ok, err := store.Get(files)
	if !ok || err != nil || e.ETag != "e" {
		t.Errorf("Get(files) = (%+v, ok=%v, err=%v) after Invalidate(detail), want the untouched entry", e, ok, err)
	}
}

func TestStore_Invalidate_MissingKeyIsNotAnError(t *testing.T) {
	t.Parallel()
	store, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := store.Invalidate(Key{Host: "github.com", Login: "octocat", Rest: "never-stored"}); err != nil {
		t.Errorf("Invalidate(missing) error = %v, want nil", err)
	}
}

func TestStore_ConcurrentGetPutInvalidate(t *testing.T) {
	t.Parallel()
	store, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	key := Key{Host: "github.com", Login: "octocat", Rest: "q"}

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				if err := store.Put(key, Entry{Body: []byte("{}"), FetchedAt: time.Now()}); err != nil {
					t.Errorf("Put() error = %v", err)
					return
				}
				if _, _, err := store.Get(key); err != nil {
					t.Errorf("Get() error = %v", err)
					return
				}
				if err := store.Invalidate(key); err != nil {
					t.Errorf("Invalidate() error = %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
}
