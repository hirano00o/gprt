package highlight

import (
	"sync"
	"testing"
)

func TestLinesForLanguageCachesLookupIncludingUnknown(t *testing.T) {
	t.Parallel()
	h := New(Options{})
	lines := []string{"x := 1"}

	for _, lang := range []string{"go", "GO", "Go", "suggestion", "Suggestion"} {
		if _, err := h.LinesForLanguage(lang, lines); err != nil {
			t.Fatalf("LinesForLanguage(%q): %v", lang, err)
		}
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if got := len(h.langLexers); got != 2 {
		t.Errorf("cached languages = %d, want 2 (go, suggestion; case-insensitive)", got)
	}
	if l, ok := h.langLexers["suggestion"]; !ok || l != nil {
		t.Errorf("unknown language must be cached as a nil lexer, got (%v, %v)", l, ok)
	}
	if l := h.langLexers["go"]; l == nil {
		t.Error("known language must be cached with its lexer")
	}
}

func TestLinesForLanguageIsSafeConcurrently(t *testing.T) {
	t.Parallel()
	h := New(Options{})
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			lang := []string{"go", "suggestion", "JS", "py"}[i%4]
			if _, err := h.LinesForLanguage(lang, []string{"a"}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
}
