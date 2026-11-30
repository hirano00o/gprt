package config

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/alecthomas/chroma/v2/styles"
)

// minRefreshInterval is the shortest allowed RefreshInterval, chosen to
// avoid hammering the GitHub API from an accidental typo like "5s".
const minRefreshInterval = 30 * time.Second

// Upper bounds for the cache keys: 1 TiB in MiB, and 100 years. They keep the
// conversions to bytes and time.Duration far from overflow.
const (
	maxCacheMB      = 1 << 20
	maxCacheAgeDays = 36500
)

// validIcons and validListStates are the accepted enum values for the
// corresponding config keys.
var (
	validIcons = map[string]bool{"unicode": true, "nerd": true}
	// validImageProtocols also accepts "" (see Validate): a config built
	// without Default() has no reason to spell out the default.
	validImageProtocols = map[string]bool{"": true, "auto": true, "kitty": true, "none": true}
	// validDiffLayouts also accepts "" (unified), like validImageProtocols.
	validDiffLayouts = map[string]bool{"": true, "unified": true, "split": true}
	validListStates  = map[string]bool{"open": true, "closed": true, "merged": true, "all": true}
)

// Validate checks the configuration for internal consistency: enum values,
// numeric ranges, and required fields on nested structures. All problems
// are collected and returned together via errors.Join, so a user fixing
// their config sees every issue in one run instead of one at a time.
//
// HighlightStyle is checked against chroma's own styles.Names() here,
// rather than left to theme.SetHighlightStyle to warn about at runtime:
// chroma.styles.Get silently falls back to a default style for an unknown
// name, so without this check a typo would never surface anywhere the user
// would see it (theme.SetHighlightStyle runs after logging.Setup redirects
// slog off the terminal, and gprt has no startup-toast mechanism that runs
// before the TUI itself takes over the screen). An empty HighlightStyle is
// accepted without checking it against styles.Names() at all: it is not
// itself a chroma style name, but theme.SetHighlightStyle already treats it
// as "use the default" (defaultHighlightStyleName) rather than an error, so
// rejecting it here would only make Validate stricter than the value's own
// documented meaning, not catch a real mistake — a config generated
// programmatically (or one deliberately clearing a previous override) has
// no reason to hardcode gprt's own default style name just to pass this
// check.
func (c Config) Validate() error {
	var errs []error

	if !validIcons[c.Icons] {
		errs = append(errs, fmt.Errorf("icons: must be \"unicode\" or \"nerd\", got %q", c.Icons))
	}
	if !validImageProtocols[c.ImageProtocol] {
		errs = append(errs, fmt.Errorf("image_protocol: must be \"auto\", \"kitty\", or \"none\", got %q", c.ImageProtocol))
	}
	if !validDiffLayouts[c.Diff.Layout] {
		errs = append(errs, fmt.Errorf("diff.layout: must be \"unified\" or \"split\", got %q", c.Diff.Layout))
	}
	if !validListStates[c.List.State] {
		errs = append(errs, fmt.Errorf("list.state: must be one of \"open\", \"closed\", \"merged\", \"all\", got %q", c.List.State))
	}
	if c.RefreshInterval < minRefreshInterval {
		errs = append(errs, fmt.Errorf("refresh_interval: must be at least %s, got %s", minRefreshInterval, c.RefreshInterval))
	}
	if c.TabWidth < 1 || c.TabWidth > 16 {
		errs = append(errs, fmt.Errorf("tab_width: must be between 1 and 16, got %d", c.TabWidth))
	}
	if c.Cache.MemoryMB < 1 || c.Cache.MemoryMB > maxCacheMB {
		errs = append(errs, fmt.Errorf("cache.memory_mb: must be between 1 and %d, got %d", maxCacheMB, c.Cache.MemoryMB))
	}
	if c.Cache.DiskMB < 1 || c.Cache.DiskMB > maxCacheMB {
		errs = append(errs, fmt.Errorf("cache.disk_mb: must be between 1 and %d, got %d", maxCacheMB, c.Cache.DiskMB))
	}
	if c.Cache.MaxAgeDays < 1 || c.Cache.MaxAgeDays > maxCacheAgeDays {
		errs = append(errs, fmt.Errorf("cache.max_age_days: must be between 1 and %d, got %d", maxCacheAgeDays, c.Cache.MaxAgeDays))
	}
	if c.HighlightStyle != "" && !slices.Contains(styles.Names(), c.HighlightStyle) {
		errs = append(errs, fmt.Errorf("highlight_style: %q is not a chroma style name (see github.com/alecthomas/chroma's styles.Names(), for example \"github-dark\", \"monokai\", \"dracula\")", c.HighlightStyle))
	}
	for i, s := range c.List.Sections {
		if s.Name == "" {
			errs = append(errs, fmt.Errorf("list.sections[%d]: name must not be empty", i))
		}
		if s.Query == "" {
			errs = append(errs, fmt.Errorf("list.sections[%d]: query must not be empty", i))
		}
	}
	// Keys is a map, so iterate in a fixed order: map iteration order is
	// randomized in Go, which would otherwise make the joined error
	// message (and its tests) nondeterministic.
	actions := make([]string, 0, len(c.Keys))
	for action := range c.Keys {
		actions = append(actions, action)
	}
	sort.Strings(actions)
	for _, action := range actions {
		if c.Keys[action] == "" {
			errs = append(errs, fmt.Errorf("keys[%s]: key sequence must not be empty", action))
		}
	}

	return errors.Join(errs...)
}
