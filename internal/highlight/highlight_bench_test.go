package highlight

import "testing"

var benchLines = []string{"func main() {", "\tfmt.Println(1)", "}"}

func BenchmarkLinesForLanguageUnknown(b *testing.B) {
	h := New(Options{})
	for b.Loop() {
		if _, err := h.LinesForLanguage("suggestion", benchLines); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLinesForLanguageKnown(b *testing.B) {
	h := New(Options{})
	for b.Loop() {
		if _, err := h.LinesForLanguage("go", benchLines); err != nil {
			b.Fatal(err)
		}
	}
}
