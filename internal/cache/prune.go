package cache

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

const (
	// defaultMaxAge drops entries unused for a month: older PR data is
	// refetched on demand anyway, and ETag revalidation makes that cheap.
	defaultMaxAge = 30 * 24 * time.Hour

	// defaultDiskBudget caps the tree at 512 MiB. Files hold base64 JSON
	// (about 4/3 of the body), so this is roughly 380 MiB of payloads,
	// a few hundred large PRs.
	defaultDiskBudget int64 = 512 << 20

	// staleTempAge is how old a ".tmp-*" file from writeAtomic must be
	// before Prune treats it as a crash leftover. Live temps exist only
	// under Store's lock, but the walk is lock-free, so be generous.
	staleTempAge = time.Hour
)

type diskFile struct {
	path  string
	size  int64
	mtime time.Time
	temp  bool
}

// Prune bounds the on-disk tree under <dir>/v1: it removes entries whose
// modification time (the "last used" stamp: Put rewrites it, a disk-load
// Get refreshes it) is older than the maximum age, then removes the least
// recently used remaining entries until the tree fits the disk budget, then
// removes directories left empty. Files outside v1 and non-cache files
// inside it are never touched.
//
// It is meant to run once in a goroutine started by the caller, which logs
// the returned error (the package has no logger). It never holds Store's
// lock for the whole walk: the tree is listed lock-free, and each deletion
// takes the lock, re-checks the file's mtime so a concurrent Put wins, and
// skips entries resident in memory (in use this session). Errors on single
// files do not stop the run; they are joined and returned at the end.
// Cancellation returns ctx.Err().
func (s *Store) Prune(ctx context.Context) error {
	root := filepath.Join(s.dir, "v1")
	var (
		files []diskFile
		errs  []error
	)
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				errs = append(errs, err)
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		isJSON := strings.HasSuffix(path, ".json")
		isTemp := strings.HasPrefix(d.Name(), ".tmp-")
		if !isJSON && !isTemp {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				errs = append(errs, err)
			}
			return nil
		}
		files = append(files, diskFile{path: path, size: fi.Size(), mtime: fi.ModTime(), temp: isTemp && !isJSON})
		return nil
	})
	if walkErr != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		errs = append(errs, walkErr)
	}

	sort.Slice(files, func(i, j int) bool { return files[i].mtime.Before(files[j].mtime) })

	now := time.Now()
	var total int64
	for _, f := range files {
		if !f.temp {
			total += f.size
		}
	}
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		var drop bool
		switch {
		case f.temp:
			drop = now.Sub(f.mtime) > staleTempAge
		case now.Sub(f.mtime) > s.maxAge:
			drop = true
		case total > s.diskBudget:
			drop = true
		}
		if !drop {
			continue
		}
		removed, err := s.pruneFile(f)
		if err != nil {
			errs = append(errs, err)
		}
		if removed && !f.temp {
			total -= f.size
		}
	}

	if err := s.pruneEmptyDirs(ctx, root); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// pruneFile removes f under Store's lock unless it was rewritten since the
// listing or is resident in memory.
func (s *Store) pruneFile(f diskFile) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, inUse := s.mem[f.path]; inUse {
		return false, nil
	}
	fi, err := os.Stat(f.path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("cache: prune stat %s: %w", f.path, err)
	}
	if !fi.ModTime().Equal(f.mtime) {
		return false, nil
	}
	if err := os.Remove(f.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("cache: prune remove %s: %w", f.path, err)
	}
	return true, nil
}

// pruneEmptyDirs removes empty directories below root (never root itself),
// deepest first, each removal under the lock so it cannot race a Put's
// MkdirAll-then-write.
func (s *Store) pruneEmptyDirs(ctx context.Context, root string) error {
	var dirs []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.IsDir() && path != root {
			dirs = append(dirs, path)
		}
		return nil
	})
	var errs []error
	if err != nil {
		errs = append(errs, err)
	}
	for i := len(dirs) - 1; i >= 0; i-- {
		s.mu.Lock()
		// os.Remove refuses a non-empty directory, which is exactly the
		// check wanted; that refusal is not an error here.
		rmErr := os.Remove(dirs[i])
		s.mu.Unlock()
		if rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) && !isNotEmpty(rmErr) {
			errs = append(errs, fmt.Errorf("cache: prune remove dir %s: %w", dirs[i], rmErr))
		}
	}
	return errors.Join(errs...)
}

func isNotEmpty(err error) bool {
	return errors.Is(err, syscall.ENOTEMPTY) || errors.Is(err, syscall.EEXIST)
}
