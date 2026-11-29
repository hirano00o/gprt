package drafts

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"time"
)

// Draft is one saved draft's text, as returned by Store.Load/Store.List.
type Draft struct {
	Key       Key
	Text      string
	UpdatedAt time.Time
}

// fileFormat is the on-disk JSON shape of one draft file: Key is kept
// structured (rather than Key.String()'s flattened form) so PR/Kind/Anchor
// round-trip exactly regardless of what characters they contain.
type fileFormat struct {
	Key       Key       `json:"key"`
	Text      string    `json:"text"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Store persists drafts as small JSON files under a directory, one file
// per Key. It is safe for concurrent use.
type Store struct {
	mu  sync.Mutex
	dir string
	// now is overridden by tests for deterministic UpdatedAt ordering;
	// New always sets it to time.Now.
	now func() time.Time
	// cache holds, per PR key, what the directory listing/decoding last
	// yielded, so the status bar's per-render Count and the diff view's
	// per-refresh List do not touch the disk. gprt is the only writer of
	// the directory during a session, so Save and Delete keep it current
	// and no file watching is needed. Guarded by mu.
	cache map[string]*prCache
}

// prCache is one pull request's cached drafts. count is always valid; list
// is valid only when listed is true (a Count-only fill never decodes
// files). A list that hit a corrupt or unreadable file is never cached, so
// List keeps reporting that error the way an uncached read does.
type prCache struct {
	count  int
	listed bool
	list   []Draft
}

// New builds a Store rooted at dir, creating it (mode 0700) if it does not
// already exist.
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("drafts: create dir: %w", err)
	}
	return &Store{dir: dir, now: time.Now, cache: make(map[string]*prCache)}, nil
}

// sanitisePR returns a filesystem-safe directory name for pr: every byte
// outside [A-Za-z0-9.-] becomes "_", followed by a short content hash. The
// hash suffix (not just the sanitised text) is what actually guarantees
// two different pr values never share a directory: a GitHub owner/repo
// name may itself legitimately contain "_", so two distinct
// "host/owner/name#number" strings could otherwise sanitise to the exact
// same text (for example "h/a_b/c#1" and "h/a/b_c#1" both become
// "h_a_b_c_1") - a real collision that would make Store.List(pr) return
// another pull request's drafts. The plain-text prefix is kept purely for
// human-readable directory listings; only the hash needs to be trusted for
// correctness.
func sanitisePR(pr string) string {
	var b []byte
	for i := 0; i < len(pr); i++ {
		c := pr[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '.':
			b = append(b, c)
		default:
			b = append(b, '_')
		}
	}
	sum := sha256.Sum256([]byte(pr))
	return string(b) + "-" + hex.EncodeToString(sum[:4])
}

// prDir returns the directory holding every draft for pr.
func (s *Store) prDir(pr string) string {
	return filepath.Join(s.dir, sanitisePR(pr))
}

// filePath returns the on-disk path for k's draft file: its content hash
// (over Key.String()) as the file name, under k.PR's directory.
func (s *Store) filePath(k Key) string {
	sum := sha256.Sum256([]byte(k.String()))
	return filepath.Join(s.prDir(k.PR), hex.EncodeToString(sum[:])+".json")
}

// Save writes text as k's draft, atomically. An empty text deletes the
// draft instead (see Delete): gprt never keeps an on-disk file for an
// empty draft, so a cleared composer leaves nothing behind to restore
// later.
func (s *Store) Save(k Key, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if text == "" {
		return s.deleteLocked(k)
	}

	d := Draft{Key: k, Text: text, UpdatedAt: s.now()}
	data, err := json.Marshal(fileFormat(d))
	if err != nil {
		return fmt.Errorf("drafts: marshal: %w", err)
	}
	if err := writeAtomic(s.filePath(k), data); err != nil {
		delete(s.cache, k.PR)
		return fmt.Errorf("drafts: save %s: %w", k, err)
	}
	s.cacheUpsert(d)
	return nil
}

// Load reads k's draft, returning (Draft{}, false, nil) when none exists.
func (s *Store) Load(k Key) (Draft, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked(k)
}

func (s *Store) loadLocked(k Key) (Draft, bool, error) {
	data, err := os.ReadFile(s.filePath(k))
	if errors.Is(err, os.ErrNotExist) {
		return Draft{}, false, nil
	}
	if err != nil {
		return Draft{}, false, fmt.Errorf("drafts: load %s: %w", k, err)
	}
	var ff fileFormat
	if err := json.Unmarshal(data, &ff); err != nil {
		return Draft{}, false, fmt.Errorf("drafts: decode %s: %w", k, err)
	}
	return Draft(ff), true, nil
}

// Delete removes k's draft. A missing draft is not an error.
func (s *Store) Delete(k Key) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.deleteLocked(k)
}

func (s *Store) deleteLocked(k Key) error {
	err := os.Remove(s.filePath(k))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		delete(s.cache, k.PR)
		return fmt.Errorf("drafts: delete %s: %w", k, err)
	}
	s.cacheRemove(k)
	// Non-recursive on purpose: it fails harmlessly while any file is left
	// in the directory, so only a now-empty per-PR directory goes away.
	_ = os.Remove(s.prDir(k.PR))
	return nil
}

// cacheUpsert reflects a saved draft in pr's cache entry. An entry that was
// only counted is dropped instead, since it cannot say whether d is new.
func (s *Store) cacheUpsert(d Draft) {
	c, ok := s.cache[d.Key.PR]
	if !ok {
		return
	}
	if !c.listed {
		delete(s.cache, d.Key.PR)
		return
	}
	replaced := false
	for i := range c.list {
		if c.list[i].Key == d.Key {
			c.list[i] = d
			replaced = true
			break
		}
	}
	if !replaced {
		c.list = append(c.list, d)
	}
	sortDrafts(c.list)
	c.count = len(c.list)
}

// cacheRemove reflects a deleted draft in its pr's cache entry, dropping an
// entry that was only counted for the same reason as cacheUpsert.
func (s *Store) cacheRemove(k Key) {
	c, ok := s.cache[k.PR]
	if !ok {
		return
	}
	if !c.listed {
		delete(s.cache, k.PR)
		return
	}
	c.list = slices.DeleteFunc(c.list, func(d Draft) bool { return d.Key == k })
	c.count = len(c.list)
}

func sortDrafts(drafts []Draft) {
	sort.Slice(drafts, func(i, j int) bool { return drafts[i].UpdatedAt.After(drafts[j].UpdatedAt) })
}

// copyDrafts returns a copy of drafts that callers may sort or modify
// without touching the cache; nil for none, as List has always returned.
func copyDrafts(drafts []Draft) []Draft {
	if len(drafts) == 0 {
		return nil
	}
	return slices.Clone(drafts)
}

// List returns every draft for pr, sorted by UpdatedAt descending (most
// recently edited first). A pr with no drafts at all returns (nil, nil).
// A draft file that fails to read or decode is skipped rather than
// failing the whole call; every such failure is joined into the returned
// error (via errors.Join) so a caller can log it once instead of once per
// corrupt file.
func (s *Store) List(pr string) ([]Draft, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if c, ok := s.cache[pr]; ok && c.listed {
		return copyDrafts(c.list), nil
	}

	entries, err := os.ReadDir(s.prDir(pr))
	if errors.Is(err, os.ErrNotExist) {
		s.cache[pr] = &prCache{listed: true}
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("drafts: list %s: %w", pr, err)
	}

	var drafts []Draft
	var errs []error
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		path := filepath.Join(s.prDir(pr), e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("drafts: read %s: %w", path, err))
			continue
		}
		var ff fileFormat
		if err := json.Unmarshal(data, &ff); err != nil {
			errs = append(errs, fmt.Errorf("drafts: decode %s: %w", path, err))
			continue
		}
		drafts = append(drafts, Draft(ff))
	}

	sortDrafts(drafts)
	if len(errs) == 0 {
		s.cache[pr] = &prCache{count: len(drafts), listed: true, list: drafts}
		return copyDrafts(drafts), nil
	}
	return drafts, errors.Join(errs...)
}

// Count returns how many drafts exist for pr: a plain directory listing
// of its ".json" entries, deliberately never reading or decoding any of
// them the way List does — callers such as gprt's own status bar call
// Count on every render, far more often than they call List, so it must
// stay cheap regardless of how many drafts exist or whether any of them
// happen to be corrupt (which List reports as an aggregated error but
// Count does not: a corrupt file still counts as "one draft" here).
func (s *Store) Count(pr string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if c, ok := s.cache[pr]; ok {
		return c.count, nil
	}

	entries, err := os.ReadDir(s.prDir(pr))
	if errors.Is(err, os.ErrNotExist) {
		s.cache[pr] = &prCache{}
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("drafts: count %s: %w", pr, err)
	}

	n := 0
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".json" {
			n++
		}
	}
	s.cache[pr] = &prCache{count: n}
	return n, nil
}
