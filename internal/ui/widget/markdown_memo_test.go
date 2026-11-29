package widget

import (
	"fmt"
	"reflect"
	"testing"
)

type switchableImages struct{ res ImageResult }

func (s *switchableImages) Image(string, int, int) ImageResult { return s.res }

func TestRenderMarkdownMemoReusesRenderForSameBodyAndWidth(t *testing.T) {
	t.Parallel()
	m := newMdMemo(8)
	first := m.render("hello **world**\n\n```go\nx := 1\n```", 40, nil)
	second := m.render("hello **world**\n\n```go\nx := 1\n```", 40, nil)

	if m.renders != 1 {
		t.Errorf("renders = %d, want 1 (second call must hit the memo)", m.renders)
	}
	if !reflect.DeepEqual(first, second) {
		t.Error("memoised output differs from the first render")
	}
	if want := RenderMarkdown("hello **world**\n\n```go\nx := 1\n```", 40, nil); !reflect.DeepEqual(second, want) {
		t.Error("memoised output differs from an uncached render")
	}
}

func TestRenderMarkdownMemoKeysOnWidthAndBody(t *testing.T) {
	t.Parallel()
	m := newMdMemo(8)
	m.render("some words to wrap around the line", 10, nil)
	m.render("some words to wrap around the line", 20, nil)
	m.render("another body", 20, nil)
	if m.renders != 3 {
		t.Errorf("renders = %d, want 3 (width and body are part of the key)", m.renders)
	}
}

func TestRenderMarkdownMemoReturnsACopyCallersMayMutate(t *testing.T) {
	t.Parallel()
	m := newMdMemo(8)
	first := m.render("alpha beta", 40, nil)
	first[0][0].Text = "mutated"
	first[0] = append(first[0], Span{Text: "extra"})

	second := m.render("alpha beta", 40, nil)
	if got := spansText(second[0]); got != "alpha beta" {
		t.Errorf("memo was corrupted by a caller: %q", got)
	}
}

func TestRenderMarkdownMemoDoesNotCacheOutputThatDependsOnImages(t *testing.T) {
	t.Parallel()
	m := newMdMemo(8)
	imgs := &switchableImages{res: ImageResult{Status: ImageLoading}}
	body := "![pic](https://example.com/a.png)"

	loading := spansText(m.render(body, 40, imgs)[0])
	imgs.res = ImageResult{Status: ImageReady, ID: 7, Cols: 4, Rows: 2}
	ready := m.render(body, 40, imgs)

	if len(ready) != 2 {
		t.Fatalf("ready image rendered as %d lines, want 2 placeholder rows (loading was %q)", len(ready), loading)
	}
	if m.renders != 2 {
		t.Errorf("renders = %d, want 2: an image-dependent body must be re-rendered", m.renders)
	}
}

func TestRenderMarkdownMemoStaysWithinItsCap(t *testing.T) {
	t.Parallel()
	const limit = 4
	m := newMdMemo(limit)
	for i := range 20 {
		m.render(fmt.Sprintf("body %d", i), 40, nil)
		if n := m.len(); n > limit {
			t.Fatalf("after %d bodies the memo holds %d entries, cap is %d", i+1, n, limit)
		}
	}
	m.render("body 19", 40, nil)
	if m.renders != 20 {
		t.Errorf("renders = %d, want 20: the newest entry must survive eviction", m.renders)
	}
}

func TestRenderMarkdownMemoEmptyBodyIsNil(t *testing.T) {
	t.Parallel()
	if got := newMdMemo(2).render("  \n", 10, nil); got != nil {
		t.Errorf("blank body = %v, want nil", got)
	}
}
