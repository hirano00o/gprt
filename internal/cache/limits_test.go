package cache

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"
)

func TestDefaultLimits(t *testing.T) {
	want := Limits{MemoryBytes: 64 << 20, DiskBytes: 512 << 20, MaxAge: 30 * 24 * time.Hour}
	if got := DefaultLimits(); got != want {
		t.Errorf("DefaultLimits() = %+v, want %+v", got, want)
	}
}

func TestNew_UsesDefaultLimits(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := DefaultLimits()
	if s.memBudget != d.MemoryBytes || s.diskBudget != d.DiskBytes || s.maxAge != d.MaxAge {
		t.Errorf("New() limits = (%d, %d, %v), want %+v", s.memBudget, s.diskBudget, s.maxAge, d)
	}
}

func TestNewWithLimits_MemoryBudgetIsHonoured(t *testing.T) {
	slot := int64(lruBodySize + entryOverhead)
	s, err := NewWithLimits(t.TempDir(), Limits{MemoryBytes: 2 * slot, DiskBytes: 1 << 30, MaxAge: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		putN(t, s, i)
	}
	if inMemory(s, lruKey(t, 0)) {
		t.Error("oldest entry should be evicted with a two-slot budget")
	}
	if !inMemory(s, lruKey(t, 1)) || !inMemory(s, lruKey(t, 2)) {
		t.Error("two newest entries should stay in memory")
	}
}

func TestNewWithLimits_OversizedEntryIsServedFromDisk(t *testing.T) {
	s, err := NewWithLimits(t.TempDir(), Limits{MemoryBytes: 1 << 20, DiskBytes: 1 << 30, MaxAge: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	k := lruKey(t, 0)
	big := Entry{Body: bytes.Repeat([]byte("x"), 3<<20), FetchedAt: time.Now()}
	if err := s.Put(k, big); err != nil {
		t.Fatalf("Put() error = %v", err)
	}
	e, ok, err := s.Get(k)
	if err != nil || !ok || !bytes.Equal(e.Body, big.Body) {
		t.Fatalf("Get() = (len %d, %v, %v), want the 3 MiB body back", len(e.Body), ok, err)
	}
	if inMemory(s, k) {
		t.Error("an entry larger than the memory budget must not be kept in memory")
	}
	assertAccounting(t, s)
}

func TestNewWithLimits_MaxAgeIsHonoured(t *testing.T) {
	s, paths := pruneStore(t, 2)
	s2, err := NewWithLimits(s.dir, Limits{MemoryBytes: 1 << 20, DiskBytes: 1 << 30, MaxAge: 48 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	setMtime(t, paths[0], 72*time.Hour)
	setMtime(t, paths[1], 24*time.Hour)
	if err := s2.Prune(context.Background()); err != nil {
		t.Fatalf("Prune() error = %v", err)
	}
	if exists(paths[0]) {
		t.Error("entry older than the configured MaxAge was kept")
	}
	if !exists(paths[1]) {
		t.Error("entry younger than the configured MaxAge was removed")
	}
}

func TestNewWithLimits_DiskBudgetIsHonoured(t *testing.T) {
	s, paths := pruneStore(t, 4)
	for i, p := range paths {
		setMtime(t, p, time.Duration(4-i)*time.Hour)
	}
	size := fileSize(t, paths[0])
	s2, err := NewWithLimits(s.dir, Limits{MemoryBytes: 1 << 20, DiskBytes: size*2 + size/2, MaxAge: 30 * 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if err := s2.Prune(context.Background()); err != nil {
		t.Fatalf("Prune() error = %v", err)
	}
	for i, want := range []bool{false, false, true, true} {
		if got := exists(paths[i]); got != want {
			t.Errorf("entry %d exists = %v, want %v", i, got, want)
		}
	}
}

func fileSize(t *testing.T, path string) int64 {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Size()
}
