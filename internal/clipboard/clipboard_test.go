package clipboard

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

type call struct {
	name  string
	args  []string
	stdin string
}

func fakeRun(got *call, err error) func(string, []string, string) error {
	return func(name string, args []string, stdin string) error {
		*got = call{name, args, stdin}
		return err
	}
}

func TestWriteCommand(t *testing.T) {
	tests := []struct {
		name     string
		command  string
		wantName string
		wantArgs []string
	}{
		{"bare", "pbcopy", "pbcopy", []string{}},
		{"args", "xclip -selection clipboard", "xclip", []string{"-selection", "clipboard"}},
		{"quoted", `sh -c 'pbcopy'`, "sh", []string{"-c", "pbcopy"}},
		{"surrounding space", "  wl-copy  ", "wl-copy", []string{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got call
			w := &Writer{Command: tc.command, Run: fakeRun(&got, nil)}
			if err := w.Write("hello\nworld"); err != nil {
				t.Fatalf("Write: %v", err)
			}
			want := call{tc.wantName, tc.wantArgs, "hello\nworld"}
			if got.name != want.name || !reflect.DeepEqual(append([]string{}, got.args...), want.args) || got.stdin != want.stdin {
				t.Errorf("run = %+v, want %+v", got, want)
			}
		})
	}
}

func TestWriteCommandErrors(t *testing.T) {
	boom := errors.New("boom")
	var got call
	w := &Writer{Command: "pbcopy", Run: fakeRun(&got, boom)}
	if err := w.Write("x"); !errors.Is(err, boom) {
		t.Errorf("err = %v, want wrapping %v", err, boom)
	}

	w = &Writer{Command: "echo 'unterminated", Run: fakeRun(&got, nil)}
	if err := w.Write("x"); err == nil || !strings.Contains(err.Error(), "clipboard") {
		t.Errorf("invalid command err = %v", err)
	}

	w = &Writer{Command: `""`, Run: fakeRun(&got, nil), Screen: func() tcell.Screen { return nil }}
	if err := w.Write("x"); err == nil {
		t.Error("empty command name: want error")
	}
}

func TestWriteOSC52(t *testing.T) {
	s := tcell.NewSimulationScreen("")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	w := &Writer{Command: " ", Screen: func() tcell.Screen { return s }}
	if err := w.Write("copied"); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if got := string(s.GetClipboardData()); got != "copied" {
		t.Errorf("clipboard = %q", got)
	}
}

func TestWriteNoScreen(t *testing.T) {
	for _, w := range []*Writer{
		{},
		{Screen: func() tcell.Screen { return nil }},
	} {
		if err := w.Write("x"); err == nil || !strings.Contains(err.Error(), "terminal not ready") {
			t.Errorf("err = %v", err)
		}
	}
}

// TestRunDoesNotWaitForBackgroundChildren pins that a command which forks a
// daemon holding stderr open (as xclip does to keep serving the selection)
// still returns once the command itself exits, instead of freezing the UI.
func TestRunDoesNotWaitForBackgroundChildren(t *testing.T) {
	start := time.Now()
	if err := run("sh", []string{"-c", "sleep 5 & true"}, "x"); err != nil {
		t.Fatalf("run() error = %v, want nil", err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("run() took %v, want it to return without waiting for the background child", d)
	}
}

// TestRunTimesOut pins that a command that never exits is abandoned with an
// error rather than blocking forever.
func TestRunTimesOut(t *testing.T) {
	old := runTimeout
	runTimeout = 200 * time.Millisecond
	t.Cleanup(func() { runTimeout = old })

	start := time.Now()
	if err := run("sh", []string{"-c", "sleep 5"}, "x"); err == nil {
		t.Fatal("run() error = nil, want a timeout error")
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("run() took %v, want it to stop at the timeout", d)
	}
}
