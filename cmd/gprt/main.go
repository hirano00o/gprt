// Command gprt is a terminal UI for working with GitHub pull requests.
// Run it with no arguments to open the TUI (see the flags below); it reuses
// gh's own authentication (GH_TOKEN/GITHUB_TOKEN, or gh's stored
// config/keyring).
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/hirano00o/gprt/internal/browser"
	"github.com/hirano00o/gprt/internal/cache"
	"github.com/hirano00o/gprt/internal/clipboard"
	"github.com/hirano00o/gprt/internal/config"
	"github.com/hirano00o/gprt/internal/drafts"
	"github.com/hirano00o/gprt/internal/gh"
	"github.com/hirano00o/gprt/internal/inlineimg"
	"github.com/hirano00o/gprt/internal/logging"
	"github.com/hirano00o/gprt/internal/store"
	"github.com/hirano00o/gprt/internal/ui"
	"github.com/hirano00o/gprt/internal/ui/keys"
	"github.com/hirano00o/gprt/internal/ui/theme"
)

// version is gprt's version string, overridden at build time with
// -ldflags "-X main.version=v1.2.3".
var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// debugFromEnv reports whether GPRT_DEBUG holds a true boolean ("1", "true",
// ...). Unset, "0", "false" and unparseable values are all false: debug
// logging records HTTP bodies, so only an explicit opt-in may enable it.
func debugFromEnv() bool {
	on, err := strconv.ParseBool(os.Getenv("GPRT_DEBUG"))
	return err == nil && on
}

func run() error {
	configPath := flag.String("config", "", "path to config.yaml (default: gprt's config directory)")
	debug := flag.Bool("debug", debugFromEnv(), "enable debug logging to <state dir>/gprt.log")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("gprt " + version)
		return nil
	}

	cfg, err := loadConfig(*configPath)
	if err != nil {
		return err
	}

	logger, closeLog, err := setUpLogging(*debug)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := closeLog(); closeErr != nil {
			fmt.Fprintln(os.Stderr, "gprt: failed to close debug log:", closeErr)
		}
	}()

	theme.Apply()
	theme.SetHighlightStyle(cfg.HighlightStyle)

	cacheDir, err := config.CacheDir()
	if err != nil {
		return err
	}
	cacheStore, err := cache.NewWithLimits(cacheDir, cacheLimits(cfg.Cache))
	if err != nil {
		return err
	}
	// Pruning walks the whole tree, so it stays off the startup path; it is
	// cancelled on exit so a quick quit does not wait for it.
	pruneCtx, stopPrune := context.WithCancel(context.Background())
	defer stopPrune()
	go pruneCache(pruneCtx, cacheStore, logger)

	ghClient, err := gh.New(gh.Options{Host: cfg.Host, Debug: *debug, Logger: logger})
	if err != nil {
		return err
	}

	// app is assigned once ui.New returns, below — see its own doc comment
	// for why the Store's Dispatch closure has to work the same way despite
	// the App not existing yet when these closures are created. A launcher
	// exit failure can only happen after the user has pressed "o" inside a
	// running app, by which point app is always non-nil; the nil check
	// guards only the (never actually reached) case of an exit landing
	// before that.
	var app *ui.App
	opener := browser.New(cfg.Browser, func(launchErr error) {
		if app == nil {
			logger.Warn("browser launcher exited with an error", "err", launchErr)
			return
		}
		app.ShowError("browser: " + launchErr.Error())
	})

	km, err := keys.Merge(keys.Defaults(), cfg.Keys)
	if err != nil {
		return err
	}

	stateDir, err := config.StateDir()
	if err != nil {
		return err
	}
	draftStore, err := drafts.New(filepath.Join(stateDir, "drafts"))
	if err != nil {
		return err
	}

	st := store.New(store.Deps{
		GitHub:   ghClient,
		Cache:    cacheStore,
		Dispatch: func(f func()) { app.Dispatch(f) },
		Logger:   logger,
		Config:   cfg,
		Host:     ghClient.Host(),
		Images:   inlineimg.NewFetcher(),
	})

	app = ui.New(ui.Deps{
		Store:   st,
		Config:  cfg,
		Keymap:  km,
		Icons:   theme.IconsFor(cfg.Icons),
		Browser: opener,
		// The getter runs on the UI goroutine (from the copy view's yank
		// callback); Screen is nil until the first draw.
		Clipboard: clipboard.New(cfg.Clipboard, func() tcell.Screen { return app.Screen() }),
		Logger:    logger,
		Recent:    recentMessages(logger),
		Version:   version,
		Drafts:    draftStore,
	})

	return app.Run()
}

// loadConfig resolves path and loads it. An empty path (the "--config" flag
// left unset) falls back to config.DefaultPath and keeps config.Load's own
// "missing file means defaults" behaviour. An explicit path that does not
// exist is a startup error instead: a user who typed "--config" clearly
// meant to point at a real file, and silently falling back to defaults
// would hide a typo rather than reporting it.
func loadConfig(path string) (config.Config, error) {
	if path == "" {
		defaultPath, err := config.DefaultPath()
		if err != nil {
			return config.Config{}, err
		}
		path = defaultPath
		return config.Load(path)
	}

	// Lstat, not Stat: a broken symlink is a real directory entry (Lstat
	// succeeds), and config.Load already reports that case with its own,
	// more specific error — only a path with no entry at all here (Lstat
	// itself fails) is treated as "the user's --config path is wrong".
	if _, err := os.Lstat(path); err != nil {
		if os.IsNotExist(err) {
			return config.Config{}, fmt.Errorf("config %s: no such file", path)
		}
		return config.Config{}, fmt.Errorf("config %s: %w", path, err)
	}
	return config.Load(path)
}

// cacheLimits converts the validated config values to the cache's units.
// Validate's upper bounds keep these products far from overflow.
func cacheLimits(c config.CacheConfig) cache.Limits {
	return cache.Limits{
		MemoryBytes: int64(c.MemoryMB) << 20,
		DiskBytes:   int64(c.DiskMB) << 20,
		MaxAge:      time.Duration(c.MaxAgeDays) * 24 * time.Hour,
	}
}

// pruner is the one method of *cache.Store that pruneCache needs.
type pruner interface{ Prune(context.Context) error }

// pruneCache runs p.Prune as a background goroutine body. A panic is
// recovered and logged rather than crashing the TUI mid-alternate-screen;
// a returned error is logged unless ctx was cancelled (an exit in progress).
func pruneCache(ctx context.Context, p pruner, logger *slog.Logger) {
	defer func() {
		if r := recover(); r != nil {
			logger.Error("goroutine panic", "op", "cache prune", "err", fmt.Errorf("cache prune: panic: %v", r))
		}
	}()
	if err := p.Prune(ctx); err != nil && ctx.Err() == nil {
		logger.Warn("cache prune failed", "err", err)
	}
}

// setUpLogging builds gprt's logger, rooted at the state directory.
func setUpLogging(debug bool) (*slog.Logger, func() error, error) {
	stateDir, err := config.StateDir()
	if err != nil {
		return nil, nil, err
	}
	return logging.Setup(logging.Options{Debug: debug, Dir: stateDir})
}

// recentMessages returns a func suitable for ui.Deps.Recent: the logger's
// underlying Recorder's Recent method when one is present (it always is,
// per logging.Setup), or a func returning nil otherwise, so a misconfigured
// logger never causes a nil-pointer panic when the ":messages" command
// runs.
func recentMessages(logger *slog.Logger) func() []logging.Entry {
	if recorder, ok := logger.Handler().(*logging.Recorder); ok {
		return recorder.Recent
	}
	return func() []logging.Entry { return nil }
}
