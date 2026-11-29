package cache

const (
	// defaultMemBudget bounds the bytes held in Store's memory map. A
	// pull request's changed-files pages (full patches) dominate: a large
	// PR is a few MiB, so 64 MiB keeps dozens of recently viewed PRs warm
	// while capping a long session well below what a TUI should hold.
	defaultMemBudget int64 = 64 << 20

	// entryOverhead is the fixed per-entry charge on top of len(Body),
	// covering the Entry header, list element, map slot and path key.
	entryOverhead = 512
)

// memItem is one list element: the entry plus its charged size.
type memItem struct {
	path string
	e    Entry
	size int64
}

func memCost(e Entry) int64 { return int64(len(e.Body)) + entryOverhead }

// touchMemLocked marks path's entry most recently used and returns it, if
// resident. Caller holds s.mu.
func (s *Store) touchMemLocked(path string) (Entry, bool) {
	el, ok := s.mem[path]
	if !ok {
		return Entry{}, false
	}
	s.lru.MoveToFront(el)
	return el.Value.(*memItem).e, true
}

// setMemLocked makes e the most recently used entry for path and evicts
// least recently used entries until the budget holds. An entry larger than
// the whole budget is not kept (any older copy under path is dropped so
// memory never serves a stale body). Eviction is memory-only; the disk file
// stays. Caller holds s.mu.
func (s *Store) setMemLocked(path string, e Entry) {
	s.removeMemLocked(path)
	size := memCost(e)
	if size > s.memBudget {
		return
	}
	s.mem[path] = s.lru.PushFront(&memItem{path: path, e: e, size: size})
	s.memBytes += size
	for s.memBytes > s.memBudget {
		s.removeMemLocked(s.lru.Back().Value.(*memItem).path)
	}
}

// removeMemLocked drops path from memory, if resident. Caller holds s.mu.
func (s *Store) removeMemLocked(path string) {
	el, ok := s.mem[path]
	if !ok {
		return
	}
	s.memBytes -= el.Value.(*memItem).size
	s.lru.Remove(el)
	delete(s.mem, path)
}
