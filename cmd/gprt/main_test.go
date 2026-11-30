package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hirano00o/gprt/internal/cache"
	"github.com/hirano00o/gprt/internal/config"
)

func TestCacheLimits(t *testing.T) {
	got := cacheLimits(config.CacheConfig{MemoryMB: 2, DiskMB: 3, MaxAgeDays: 4})
	want := cache.Limits{MemoryBytes: 2 << 20, DiskBytes: 3 << 20, MaxAge: 4 * 24 * time.Hour}
	if got != want {
		t.Errorf("cacheLimits() = %+v, want %+v", got, want)
	}
	if def := cacheLimits(config.Default().Cache); def != cache.DefaultLimits() {
		t.Errorf("cacheLimits(default config) = %+v, want %+v", def, cache.DefaultLimits())
	}
	// The documented maxima must not overflow int64 bytes or time.Duration.
	maxed := cacheLimits(config.CacheConfig{MemoryMB: 1 << 20, DiskMB: 1 << 20, MaxAgeDays: 36500})
	if maxed.MemoryBytes != 1<<40 || maxed.DiskBytes != 1<<40 || maxed.MaxAge != 36500*24*time.Hour {
		t.Errorf("cacheLimits(max) = %+v, overflowed", maxed)
	}
}

func TestLoadConfigExplicitPathMissingIsAnError(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "does-not-exist.yaml")

	_, err := loadConfig(missing)
	if err == nil {
		t.Fatal("loadConfig with an explicit, missing --config path returned a nil error")
	}
	if !strings.Contains(err.Error(), missing) {
		t.Errorf("error %q does not name the missing path", err)
	}
	if !strings.Contains(err.Error(), "no such file") {
		t.Errorf("error %q does not say \"no such file\"", err)
	}
}

func TestLoadConfigExplicitPathThatExists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("host: example.com\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	cfg, err := loadConfig(path)
	if err != nil {
		t.Fatalf("loadConfig(%q) returned an error: %v", path, err)
	}
	if cfg.Host != "example.com" {
		t.Errorf("cfg.Host = %q, want %q", cfg.Host, "example.com")
	}
}

func TestLoadConfigExplicitBrokenSymlinkReportsConfigLoadsOwnError(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "config.yaml")
	if err := os.Symlink(filepath.Join(dir, "missing-target.yaml"), link); err != nil {
		t.Fatalf("Symlink: %v", err)
	}

	// A broken symlink is a real directory entry, so loadConfig's own
	// existence check must not short-circuit it with a generic "no such
	// file"; config.Load reports it with a more specific error instead.
	_, err := loadConfig(link)
	if err == nil {
		t.Fatal("loadConfig with a broken symlink returned a nil error")
	}
	if strings.Contains(err.Error(), "no such file") {
		t.Errorf("error %q looks like loadConfig's own existence check fired instead of config.Load's broken-symlink error", err)
	}
}

func TestLoadConfigImplicitPathMissingKeepsDefaults(t *testing.T) {
	// With --config left unset, a missing config.yaml under the resolved
	// config directory is not an error: it falls back to config.Default(),
	// unlike an explicit --config path pointing at a file that does not
	// exist.
	t.Setenv("GPRT_CONFIG_DIR", t.TempDir())

	cfg, err := loadConfig("")
	if err != nil {
		t.Fatalf("loadConfig(\"\") with no config file present returned an error: %v", err)
	}
	if cfg.Icons != "unicode" {
		t.Errorf("cfg.Icons = %q, want the default %q", cfg.Icons, "unicode")
	}
}

func TestDebugFromEnv(t *testing.T) {
	tests := []struct {
		value string
		want  bool
	}{
		{"", false},
		{"0", false},
		{"false", false},
		{"1", true},
		{"true", true},
		{"TRUE", true},
		{"yes", false}, // unparseable: ignored rather than failing startup
	}
	for _, tc := range tests {
		t.Run(tc.value, func(t *testing.T) {
			t.Setenv("GPRT_DEBUG", tc.value)
			if got := debugFromEnv(); got != tc.want {
				t.Errorf("debugFromEnv() with GPRT_DEBUG=%q = %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}
