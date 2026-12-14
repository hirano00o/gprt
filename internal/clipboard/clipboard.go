// Package clipboard copies text to the system clipboard, either through a
// user-configured command (for example pbcopy or xclip) or, when none is
// configured, through the OSC 52 terminal escape sequence.
package clipboard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/hirano00o/gprt/internal/shellwords"
)

// maxCapturedStderr caps the stderr folded into a command failure's error.
const maxCapturedStderr = 4096

// Writer writes text to the clipboard. Its fields are exported so tests can
// substitute fakes; production code should construct a Writer with New.
type Writer struct {
	// Command is the "clipboard" config value: a shell-style command line
	// that receives the text on stdin. Blank selects OSC 52.
	Command string
	// Run executes name with args, feeding stdin to the process, and returns
	// once it has exited.
	Run func(name string, args []string, stdin string) error
	// Screen returns the live tcell screen, or nil before it exists. It is
	// only consulted on the OSC 52 path.
	Screen func() tcell.Screen
}

// New returns a Writer that runs Command with os/exec (stderr is folded into
// the returned error) and reaches the terminal through screen.
func New(command string, screen func() tcell.Screen) *Writer {
	return &Writer{Command: command, Run: run, Screen: screen}
}

// runTimeout bounds how long a clipboard command may run: Write is called on
// the UI goroutine, so a command that never exits would freeze the TUI.
var runTimeout = 5 * time.Second

// stderrWaitDelay is how long run keeps reading stderr after the command
// exits. Without it, a command that forks a daemon inheriting stderr (xclip
// keeps one alive to serve the selection) would block Run until that daemon
// exits.
const stderrWaitDelay = 500 * time.Millisecond

func run(name string, args []string, stdin string) error {
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = strings.NewReader(stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.WaitDelay = stderrWaitDelay
	if err := cmd.Run(); err != nil {
		// ErrWaitDelay means the command itself exited successfully and only
		// a background child still held stderr open.
		if errors.Is(err, exec.ErrWaitDelay) {
			return nil
		}
		msg := strings.ToValidUTF8(strings.TrimSpace(stderr.String()), "")
		if len(msg) > maxCapturedStderr {
			msg = strings.ToValidUTF8(msg[:maxCapturedStderr], "")
		}
		if msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return err
	}
	return nil
}

// Write copies text to the clipboard.
//
// With a non-blank Command it is split shell-style and run with text on
// stdin; a parse failure, an empty command name, a failing process, or one
// still running after runTimeout is returned as an error. A background child
// the command leaves behind (xclip's selection daemon) is not waited for.
//
// Otherwise the text is sent as an OSC 52 sequence through the tcell screen.
// tcell emits it only when the terminfo entry is xterm-like, and it cannot
// report whether the terminal accepted the sequence, so that path returns nil
// whenever a screen exists. It needs a terminal that supports OSC 52; tmux
// additionally needs `set-clipboard on`. A missing screen is an error.
func (w *Writer) Write(text string) error {
	if strings.TrimSpace(w.Command) != "" {
		fields, err := shellwords.Split(w.Command)
		if err != nil {
			return fmt.Errorf("clipboard: parse command %q: %w", w.Command, err)
		}
		if len(fields) == 0 || fields[0] == "" {
			return fmt.Errorf("clipboard: empty command %q", w.Command)
		}
		if err := w.Run(fields[0], fields[1:], text); err != nil {
			return fmt.Errorf("clipboard: run %q: %w", w.Command, err)
		}
		return nil
	}

	var s tcell.Screen
	if w.Screen != nil {
		s = w.Screen()
	}
	if s == nil {
		return errors.New("clipboard: terminal not ready")
	}
	s.SetClipboard([]byte(text))
	return nil
}
