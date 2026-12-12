package widget

import (
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// MarkdownLinks returns the http and https URLs written in body, GitHub
// Flavored Markdown, in order of first appearance without duplicates: inline
// link destinations, <autolinks> and linkified bare URLs. Other schemes
// (mailto:, ftp:) and relative destinations are skipped, and text inside code
// spans or code blocks is not a link at all. It parses with the same parser
// RenderMarkdown draws with, so what it finds is what the user sees as a link.
func MarkdownLinks(body string) []string {
	src := []byte(body)
	doc := mdParser.Parse(text.NewReader(src))
	var out []string
	seen := map[string]bool{}
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var url string
		switch l := n.(type) {
		case *ast.Link:
			url = decodeText(l.Destination)
		case *ast.AutoLink:
			url = string(l.URL(src))
		default:
			return ast.WalkContinue, nil
		}
		if isWebURL(url) && !seen[url] {
			seen[url] = true
			out = append(out, url)
		}
		return ast.WalkContinue, nil
	})
	return out
}

// isWebURL reports whether url starts with an http:// or https:// scheme,
// in any letter case.
func isWebURL(url string) bool {
	lower := strings.ToLower(url)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}
