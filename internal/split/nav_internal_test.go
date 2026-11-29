package split

import (
	"bytes"
	"strings"
	"testing"
)

func TestNavigationLinksEachPartToItsNeighbours(t *testing.T) {
	plan := mustSplit(t, book(""), Options{})
	parts := plan.Parts
	if len(parts) < 3 {
		t.Fatalf("want at least 3 parts, got %v", names(plan))
	}
	link := func(p *Part) string { return "[" + partTitle(p) + "](" + p.Name + ")" }
	last := len(parts) - 1
	for i := range parts {
		var want string
		switch i {
		case 0:
			want = "\nNext: " + link(&parts[1]) + "\n"
		case last:
			want = "\nPrevious: " + link(&parts[last-1]) + "\n"
		default:
			want = "\nPrevious: " + link(&parts[i-1]) + " · Next: " + link(&parts[i+1]) + "\n"
		}
		if !bytes.HasSuffix(parts[i].Content, []byte(want)) {
			t.Errorf("part %d does not end with %q:\n%s", i+1, want, tail(parts[i].Content))
		}
	}
}

func TestNavigationIsOmittedForALonePart(t *testing.T) {
	if got := navigation(neighbours([]Part{{Name: "book-01-one.md"}}, 0)); got != nil {
		t.Errorf("a lone part got navigation %q", got)
	}
}

func TestNavigationIsNeverAHeading(t *testing.T) {
	plan := mustSplit(t, book(""), Options{})
	for i := range plan.Parts {
		for line := range strings.SplitSeq(string(plan.Parts[i].footer), "\n") {
			if strings.HasPrefix(line, "#") || strings.HasPrefix(line, "---") ||
				strings.HasPrefix(line, "===") {
				t.Errorf("part %d's navigation has a heading line %q", i+1, line)
			}
		}
	}
}

func TestVerifyRefusesAWrongOrUnrecordedNavigation(t *testing.T) {
	src := []byte(book(""))

	plan := mustSplit(t, book(""), Options{})
	parts := plan.Parts
	first, wrong := parts[1].Name, parts[2].Name
	parts[0].footer = bytes.Replace(parts[0].footer, []byte(first), []byte(wrong), 1)
	parts[0].Content = bytes.Replace(
		parts[0].Content, []byte("("+first+")"), []byte("("+wrong+")"), 1,
	)
	err := verify(src, parts)
	if err == nil || !strings.Contains(err.Error(), "navigation") {
		t.Errorf("err = %v, want a refusal of navigation pointing past the next part", err)
	}

	plan = mustSplit(t, book(""), Options{})
	parts = plan.Parts
	parts[0].Content = bytes.TrimSuffix(parts[0].Content, parts[0].footer)
	if err := verify(src, parts); err == nil {
		t.Error("a file missing its recorded footer was accepted")
	}
}

func tail(b []byte) []byte {
	return b[max(0, len(b)-300):]
}
