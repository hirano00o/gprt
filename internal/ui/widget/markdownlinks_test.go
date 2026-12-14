package widget

import (
	"reflect"
	"testing"
)

func TestMarkdownLinks(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
		want []string
	}{
		{"empty", "", nil},
		{"no links", "just text", nil},
		{"inline link", "see [docs](https://example.com/a)", []string{"https://example.com/a"}},
		{"autolink", "see <https://x.example/y>", []string{"https://x.example/y"}},
		{"bare url", "see https://bare.example/z now", []string{"https://bare.example/z"}},
		{"duplicate removed", "[a](https://d.example) and https://d.example and [b](https://e.example)", []string{"https://d.example", "https://e.example"}},
		{"unsupported schemes", "[m](mailto:a@b.c) [r](/rel/path) [f](ftp://f.example) <ftp://g.example>", nil},
		{"uppercase scheme", "[a](HTTPS://U.example)", []string{"HTTPS://U.example"}},
		{"code span excluded", "`https://code.example` and [a](http://ok.example)", []string{"http://ok.example"}},
		{"fenced code excluded", "```\nhttps://fence.example\n```\nhttps://after.example", []string{"https://after.example"}},
		{"order preserved", "https://2.example [x](https://1.example)", []string{"https://2.example", "https://1.example"}},
		{"entity decoded like the renderer", "[a](https://a.example/x?a=1&amp;b=2)", []string{"https://a.example/x?a=1&b=2"}},
		{"backslash escape decoded", `[a](https://a.example/a\_b)`, []string{"https://a.example/a_b"}},
		{"reference link", "[t][r]\n\n[r]: https://ref.example", []string{"https://ref.example"}},
		{"image alone excluded", "![i](https://img.example/i.png)", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := MarkdownLinks(tc.body); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("MarkdownLinks(%q) = %v, want %v", tc.body, got, tc.want)
			}
		})
	}
}
