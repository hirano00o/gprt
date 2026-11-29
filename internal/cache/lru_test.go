package cache

import (
	"bytes"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/hirano00o/gprt/internal/model"
)

const lruBodySize = 100

// lruStore returns a Store whose memory budget holds exactly slots entries
// of lruBodySize bytes.
func lruStore(t *testing.T, slots int) *Store {
	t.Helper()
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	s.memBudget = int64(slots) * (lruBodySize + entryOverhead)
	return s
}

func lruKey(t *testing.T, i int) Key {
	t.Helper()
	k, err := SearchKey("github.com", "octocat", fmt.Sprintf("k%d", i))
	if err != nil {
		t.Fatalf("SearchKey() error = %v", err)
	}
	return k
}

func lruEntry(fill byte) Entry {
	return Entry{Body: bytes.Repeat([]byte{fill}, lruBodySize), FetchedAt: time.Now()}
}

func putN(t *testing.T, s *Store, i int) {
	t.Helper()
	if err := s.Put(lruKey(t, i), lruEntry(byte('a'+i))); err != nil {
		t.Fatalf("Put(%d) error = %v", i, err)
	}
}

func inMemory(s *Store, k Key) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.mem[s.path(k)]
	return ok
}

// assertAccounting checks the byte counter against the list contents.
func assertAccounting(t *testing.T, s *Store) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	var sum int64
	for el := s.lru.Front(); el != nil; el = el.Next() {
		sum += el.Value.(*memItem).size
	}
	if sum != s.memBytes {
		t.Errorf("memBytes = %d, sum of items = %d", s.memBytes, sum)
	}
	if s.lru.Len() != len(s.mem) {
		t.Errorf("lru.Len() = %d, len(mem) = %d", s.lru.Len(), len(s.mem))
	}
	if s.memBytes < 0 || s.memBytes > s.memBudget {
		t.Errorf("memBytes = %d outside [0, %d]", s.memBytes, s.memBudget)
	}
}

func TestStore_MemoryBudgetEvictsOldest(t *testing.T) {
	s := lruStore(t, 3)
	for i := range 5 {
		putN(t, s, i)
	}
	assertAccounting(t, s)

	for i := range 5 {
		k := lruKey(t, i)
		want := i >= 2
		if got := inMemory(s, k); got != want {
			t.Errorf("entry %d in memory = %v, want %v", i, got, want)
		}
		// Remove the disk file behind the store's back: only memory
		// residents can still hit.
		if err := os.Remove(s.path(k)); err != nil {
			t.Fatalf("Remove() error = %v", err)
		}
		_, ok, err := s.Get(k)
		if err != nil || ok != want {
			t.Errorf("Get(%d) = (ok=%v, err=%v), want ok=%v", i, ok, err, want)
		}
	}
}

func TestStore_EvictedEntryReloadsFromDisk(t *testing.T) {
	s := lruStore(t, 1)
	putN(t, s, 0)
	putN(t, s, 1)
	if inMemory(s, lruKey(t, 0)) {
		t.Fatal("entry 0 should have been evicted")
	}
	e, ok, err := s.Get(lruKey(t, 0))
	if err != nil || !ok || e.Body[0] != 'a' {
		t.Fatalf("Get() = (%v, %v, %v), want the disk copy", e, ok, err)
	}
	if !inMemory(s, lruKey(t, 0)) || inMemory(s, lruKey(t, 1)) {
		t.Error("reloaded entry should be resident and displace the older one")
	}
	assertAccounting(t, s)
}

func TestStore_GetProtectsFromEviction(t *testing.T) {
	s := lruStore(t, 3)
	for i := range 3 {
		putN(t, s, i)
	}
	if _, ok, _ := s.Get(lruKey(t, 0)); !ok {
		t.Fatal("Get(0) missed")
	}
	putN(t, s, 3)
	if !inMemory(s, lruKey(t, 0)) {
		t.Error("recently read entry 0 was evicted")
	}
	if inMemory(s, lruKey(t, 1)) {
		t.Error("entry 1 should be the least recently used and evicted")
	}
	assertAccounting(t, s)
}

func TestStore_OversizedEntryServedFromDiskOnly(t *testing.T) {
	s := lruStore(t, 1)
	k := lruKey(t, 0)
	putN(t, s, 0) // small stale copy that the big Put must not leave behind
	big := Entry{Body: bytes.Repeat([]byte("x"), int(s.memBudget)+1), FetchedAt: time.Now()}
	if err := s.Put(k, big); err != nil {
		t.Fatalf("Put() error = %v", err)
	}
	if inMemory(s, k) {
		t.Error("oversized entry (and the stale small copy) must not stay in memory")
	}
	for range 2 {
		e, ok, err := s.Get(k)
		if err != nil || !ok || len(e.Body) != len(big.Body) {
			t.Fatalf("Get() = (len %d, %v, %v), want the oversized body from disk", len(e.Body), ok, err)
		}
		if inMemory(s, k) {
			t.Error("disk load of an oversized entry must not populate memory")
		}
	}
	assertAccounting(t, s)
}

func TestStore_OverwriteUpdatesAccounting(t *testing.T) {
	s := lruStore(t, 3)
	k := lruKey(t, 0)
	_ = s.Put(k, lruEntry('a'))
	_ = s.Put(k, Entry{Body: []byte("tiny"), FetchedAt: time.Now()})
	assertAccounting(t, s)
	s.mu.Lock()
	got := s.memBytes
	s.mu.Unlock()
	if want := int64(len("tiny") + entryOverhead); got != want {
		t.Errorf("memBytes = %d, want %d", got, want)
	}
}

func TestStore_InvalidationKeepsAccountingExact(t *testing.T) {
	s := lruStore(t, 10)
	repo := model.RepoRef{Host: "github.com", Owner: "o", Name: "r"}
	pr := model.PRRef{Repo: repo, Number: 1}
	prKey, err := PRKey("github.com", "octocat", pr, "detail")
	if err != nil {
		t.Fatal(err)
	}
	k := lruKey(t, 0)

	_ = s.Put(k, lruEntry('a'))
	_ = s.Put(prKey, lruEntry('b'))
	if err := s.Invalidate(k); err != nil {
		t.Fatal(err)
	}
	assertAccounting(t, s)
	_ = s.Put(k, lruEntry('a'))
	if err := s.InvalidatePR("github.com", "octocat", pr); err != nil {
		t.Fatal(err)
	}
	assertAccounting(t, s)
	if err := s.InvalidateSearch("github.com", "octocat"); err != nil {
		t.Fatal(err)
	}
	assertAccounting(t, s)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.memBytes != 0 || s.lru.Len() != 0 || len(s.mem) != 0 {
		t.Errorf("after invalidating everything: memBytes=%d lru=%d mem=%d, want all 0", s.memBytes, s.lru.Len(), len(s.mem))
	}
}

func TestStore_CorruptFileNotAccounted(t *testing.T) {
	s := lruStore(t, 3)
	k := lruKey(t, 0)
	putN(t, s, 0)
	s.mu.Lock()
	s.removeMemLocked(s.path(k))
	s.mu.Unlock()
	if err := os.WriteFile(s.path(k), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.Get(k); ok || err != nil {
		t.Fatalf("Get() = (ok=%v, err=%v), want a clean miss", ok, err)
	}
	assertAccounting(t, s)
	if inMemory(s, k) {
		t.Error("corrupt file must not enter memory")
	}
}

func TestStore_ConcurrentEvictionInvalidateAndPrune(t *testing.T) {
	s := lruStore(t, 4)
	s.maxAge = time.Nanosecond
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; ; i++ {
				select {
				case <-stop:
					return
				default:
				}
				k := lruKey(t, (g+i)%10)
				switch i % 4 {
				case 0, 1:
					_ = s.Put(k, lruEntry('z'))
				case 2:
					_, _, _ = s.Get(k)
				default:
					_ = s.Invalidate(k)
				}
			}
		}(g)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				_ = s.Prune(t.Context())
			}
		}
	}()
	time.Sleep(200 * time.Millisecond)
	close(stop)
	wg.Wait()
	assertAccounting(t, s)
}

func BenchmarkPutGetWithEviction(b *testing.B) {
	s, err := New(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	s.memBudget = 8 * (lruBodySize + entryOverhead)
	body := bytes.Repeat([]byte("x"), lruBodySize)
	keys := make([]Key, 32)
	for i := range keys {
		keys[i], _ = SearchKey("github.com", "octocat", fmt.Sprintf("k%d", i))
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		k := keys[i%len(keys)]
		_ = s.Put(k, Entry{Body: body, FetchedAt: time.Now()})
		_, _, _ = s.Get(keys[(i+3)%len(keys)])
	}
}
