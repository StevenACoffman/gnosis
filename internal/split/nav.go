package split

import (
	"fmt"
	"slices"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// neighbours returns the parts before and after part i in reading order, nil where
// there is none.
func neighbours(parts []Part, i int) (prev, next *Part) {
	if before := parts[:i]; len(before) > 0 {
		prev = &before[len(before)-1]
	}
	if after := parts[i+1:]; len(after) > 0 {
		next = &after[0]
	}
	return prev, next
}

// navigation returns the footer linking a part to prev and next, or nil when both are
// nil.
//
// It is one plain paragraph, never a heading: a reader of the sources matches a
// section-only anchor against headings, and a footer heading would offer every part a
// section named for its neighbour. Like a copied definition it holds no stretch of the
// source, so it stays out of the verbatim and rendering checks; checkNavigation is what
// proves it links where it says.
//
// Ensures: prev, when present, is linked first as "Previous", and next as "Next"; the
// footer opens with a blank line so it cannot run on into the paragraph before it. Pure.
func navigation(prev, next *Part) []byte {
	var items []string
	if prev != nil {
		items = append(items, "Previous: "+navLink(prev))
	}
	if next != nil {
		items = append(items, "Next: "+navLink(next))
	}
	if len(items) == 0 {
		return nil
	}
	return []byte("\n" + strings.Join(items, " · ") + "\n")
}

func navLink(p *Part) string {
	return "[" + linkText(partTitle(p)) + "](" + p.Name + ")"
}

// partTitle is the name a part is linked by: its own heading, or "Front matter" for a
// part that has none.
func partTitle(p *Part) string {
	if len(p.Headings) > 0 {
		return p.Headings[len(p.Headings)-1]
	}
	return "Front matter"
}

// checkNavigation proves each part's footer links exactly its neighbours, in order,
// reading the footer with the comparison's own parser rather than trusting the code
// that wrote it.
//
// A neighbour with no name has no file to link, so it is expected to be absent.
func checkNavigation(parts []Part) error {
	md := newMarkdown()
	for i := range parts {
		var want []string
		prev, next := neighbours(parts, i)
		for _, n := range []*Part{prev, next} {
			if n != nil && n.Name != "" {
				want = append(want, n.Name)
			}
		}
		got, err := destinations(md.Parser().Parse(text.NewReader(parts[i].footer)))
		if err != nil {
			return fmt.Errorf("part %d: %w", i+1, err)
		}
		if !slices.Equal(got, want) {
			return fmt.Errorf("part %d: its navigation links %q, want %q", i+1, got, want)
		}
	}
	return nil
}

// destinations returns every link destination under root, in document order.
func destinations(root ast.Node) ([]string, error) {
	var out []string
	err := ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if l, ok := n.(*ast.Link); ok && entering {
			out = append(out, string(l.Destination))
		}
		return ast.WalkContinue, nil
	})
	if err != nil {
		return nil, fmt.Errorf("read navigation links: %w", err)
	}
	return out, nil
}
