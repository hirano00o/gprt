package main

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
)

type fakePruner func(context.Context) error

func (f fakePruner) Prune(ctx context.Context) error { return f(ctx) }

type recordHandler struct {
	mu     sync.Mutex
	levels []slog.Level
}

func (h *recordHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h *recordHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.levels = append(h.levels, r.Level)
	return nil
}
func (h *recordHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *recordHandler) WithGroup(string) slog.Handler      { return h }

func TestPruneCache(t *testing.T) {
	boom := errors.New("boom")
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	tests := []struct {
		name   string
		ctx    context.Context
		pruner fakePruner
		want   []slog.Level
	}{
		{"ok", context.Background(), func(context.Context) error { return nil }, nil},
		{"error is a warning", context.Background(), func(context.Context) error { return boom }, []slog.Level{slog.LevelWarn}},
		{"cancelled is silent", cancelled, func(ctx context.Context) error { return ctx.Err() }, nil},
		{"panic is recovered", context.Background(), func(context.Context) error { panic("kaboom") }, []slog.Level{slog.LevelError}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := &recordHandler{}
			pruneCache(tc.ctx, tc.pruner, slog.New(h))
			if len(h.levels) != len(tc.want) {
				t.Fatalf("logged %v, want %v", h.levels, tc.want)
			}
			for i := range tc.want {
				if h.levels[i] != tc.want[i] {
					t.Errorf("entry %d level = %v, want %v", i, h.levels[i], tc.want[i])
				}
			}
		})
	}
}
