package widget

import "sync"

// markdownMemoCap bounds how many rendered bodies are kept. A DiffView
// rebuild renders every unfolded comment of one file and a DetailView
// rebuild every block of one PR, so a few hundred entries cover a large
// review while a long session that browses many PRs stays bounded.
const markdownMemoCap = 512

// markdownMemo backs RenderMarkdown. It is package-level because
// RenderMarkdown is a pure function called from widgets and from
// internal/ui's Block.Build closures alike; it is bounded, not unbounded.
var markdownMemo = newMdMemo(markdownMemoCap)

type mdKey struct {
	body  string
	width int
}

// mdMemo remembers rendered Markdown by (body, width), evicting the oldest
// entry first once full. Only renders of bodies with no standalone
// image are kept: those depend on nothing but the key, whereas an image can
// finish loading at any time and the memo has no way to be told, so a body
// containing one is simply re-rendered on every call. Theme styles are
// fixed after startup and so are not part of the key.
type mdMemo struct {
	mu      sync.Mutex
	limit   int
	entries map[mdKey][][]Span
	order   []mdKey // insertion order, oldest first
	renders int     // uncached renders performed, for tests
}

func newMdMemo(limit int) *mdMemo {
	return &mdMemo{limit: limit, entries: make(map[mdKey][][]Span)}
}

func (m *mdMemo) len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.entries)
}

// render returns RenderMarkdown's output for the arguments, from the memo
// when possible. The result is a deep copy: callers append to and edit
// span lines, and must not corrupt the shared entry.
func (m *mdMemo) render(body string, width int, images ImageSource) [][]Span {
	key := mdKey{body, max(width, 1)}

	m.mu.Lock()
	cached, ok := m.entries[key]
	m.mu.Unlock()
	if ok {
		return cloneLines(cached)
	}

	lines, imageDependent := renderMarkdown(body, key.width, images)

	m.mu.Lock()
	defer m.mu.Unlock()
	m.renders++
	if imageDependent {
		return lines
	}
	if _, dup := m.entries[key]; !dup {
		if len(m.order) >= m.limit {
			delete(m.entries, m.order[0])
			m.order = m.order[1:]
		}
		m.entries[key] = lines
		m.order = append(m.order, key)
	}
	return cloneLines(lines)
}

func cloneLines(lines [][]Span) [][]Span {
	if lines == nil {
		return nil
	}
	out := make([][]Span, len(lines))
	for i, l := range lines {
		out[i] = append([]Span(nil), l...)
	}
	return out
}
