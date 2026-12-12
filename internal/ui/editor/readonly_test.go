package editor

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/hirano00o/gprt/internal/ui/keys"
)

const roText = "foo bar\nbaz qux\nlast"

func TestReadOnlyBlocksEveryMutation(t *testing.T) {
	for _, seq := range []string{
		"i", "a", "I", "A", "o", "O", "s", "S", "C", "cc", "cw", "c$", "2cw",
		"dd", "dw", "d$", "D", "x", "X", "3x", "yyp", "yyP", "J", "u",
		"vd", "vx", "vc", "Vd", "Vx", "Vc", "vjd",
	} {
		t.Run(seq, func(t *testing.T) {
			f := newFakeText(t, roText, 2)
			v := NewVim(f)
			v.SetReadOnly(true)
			press(v, seq)
			if f.text != roText {
				t.Fatalf("%q changed the text to %q", seq, f.text)
			}
			if m := v.Mode(); m == ModeInsert || m == ModeCommand {
				t.Fatalf("%q left mode %v", seq, m)
			}
			// Typing afterwards must not edit either.
			press(v, "zq")
			if f.text != roText {
				t.Fatalf("typing after %q edited the text: %q", seq, f.text)
			}
		})
	}
}

func TestReadOnlyBlocksRedoAndKeepsNoUndoHistory(t *testing.T) {
	f := newFakeText(t, roText, 0)
	v := NewVim(f)
	press(v, "x") // editable: one undo entry
	press(v, "u")
	v.SetReadOnly(true)
	v.Handle(ctrl('r'))
	if f.text != roText {
		t.Fatalf("Ctrl-r redid in read-only: %q", f.text)
	}
	press(v, "v")
	v.Handle(ctrl('r'))
	if f.text != roText || v.Mode() != ModeNormal {
		t.Fatalf("visual Ctrl-r: text %q mode %v", f.text, v.Mode())
	}
}

func TestReadOnlyBlocksExternalEditCommand(t *testing.T) {
	f := newFakeText(t, roText, 0)
	v := NewVim(f)
	v.SetReadOnly(true)
	press(v, ":e")
	act := v.Handle(keys.Key{Kind: keys.KindSpecial, Special: tcell.KeyEnter})
	if act.Kind == ExternalEditRequested {
		t.Fatal(":e requested the external editor in read-only mode")
	}
	if v.Mode() != ModeNormal {
		t.Fatalf("mode = %v, want normal", v.Mode())
	}
}

func TestReadOnlyAllowsMotionsAndVisualYank(t *testing.T) {
	f := newFakeText(t, roText, 0)
	v := NewVim(f)
	v.SetReadOnly(true)
	var got []string
	v.SetOnYank(func(s string) { got = append(got, s) })

	press(v, "w")
	if f.Cursor() != 4 {
		t.Fatalf("w: cursor = %d, want 4", f.Cursor())
	}
	press(v, "j")
	if c := f.Cursor(); c < 8 || c > 15 {
		t.Fatalf("j: cursor = %d, want on line 2", c)
	}
	press(v, "gg")
	if f.Cursor() != 0 {
		t.Fatalf("gg: cursor = %d", f.Cursor())
	}
	press(v, "vey")
	if len(got) != 1 || got[0] != "foo" || v.Mode() != ModeNormal {
		t.Fatalf("visual y: got %q mode %v", got, v.Mode())
	}
	press(v, "Vjy")
	if len(got) != 2 || got[1] != "foo bar\nbaz qux\n" {
		t.Fatalf("visual-line y: got %q", got)
	}
	if f.text != roText {
		t.Fatalf("text changed: %q", f.text)
	}
}

func TestOnYankFiresForYanksOnly(t *testing.T) {
	for _, tc := range []struct {
		name string
		seq  string
		want []string
	}{
		{"yy", "yy", []string{"foo bar\n"}},
		{"yw", "yw", []string{"foo "}},
		{"y$", "y$", []string{"foo bar"}},
		{"yj", "yj", []string{"foo bar\nbaz qux\n"}},
		{"visual y", "veey", []string{"foo bar"}},
		{"visual-line y", "Vy", []string{"foo bar\n"}},
		{"dd", "dd", nil},
		{"x", "x", nil},
		{"cw", "cw", nil},
		{"D", "D", nil},
		{"visual d", "vd", nil},
		{"visual-line c", "Vc", nil},
		{"p after yy", "yyp", []string{"foo bar\n"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeText(t, roText, 0)
			v := NewVim(f)
			var got []string
			v.SetOnYank(func(s string) { got = append(got, s) })
			press(v, tc.seq)
			if strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Fatalf("yanked %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEditorReadOnlyIgnoresTypingAndShowsHint(t *testing.T) {
	var yanked []string
	e, screen := newTestEditor(t, Options{
		ReadOnly: true,
		OnYank:   func(s string) { yanked = append(yanked, s) },
	})
	e.SetText(roText)
	typeEditorText(e, screen, "ihello")
	typeEditorText(e, screen, "ddxpJ")
	if e.Text() != roText {
		t.Fatalf("text = %q, want unchanged", e.Text())
	}
	if e.Vim().Mode() != ModeNormal {
		t.Fatalf("mode = %v, want normal", e.Vim().Mode())
	}
	if got := e.status.GetText(true); !strings.Contains(got, "READ-ONLY") {
		t.Fatalf("status = %q, want READ-ONLY hint", got)
	}
	typeEditorText(e, screen, "yy")
	if len(yanked) != 1 || yanked[0] != "foo bar\n" {
		t.Fatalf("yanked = %q", yanked)
	}
}

func TestEditorOnYankFiresWhenEditable(t *testing.T) {
	var yanked []string
	e, screen := newTestEditor(t, Options{OnYank: func(s string) { yanked = append(yanked, s) }})
	typeEditorText(e, screen, "iabc")
	sendEditorKey(e, screen, tcell.NewEventKey(tcell.KeyEsc, 0, tcell.ModNone))
	typeEditorText(e, screen, "yy")
	if len(yanked) != 1 || yanked[0] != "abc\n" {
		t.Fatalf("yanked = %q", yanked)
	}
}
