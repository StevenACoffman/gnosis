package split_test

import (
	"strings"
	"testing"

	"github.com/StevenACoffman/gnosis/internal/split"
)

// flatBook is a book whose conversion put every section at one level: a few real
// chapters among many tiny sections, as Terraform: Up & Running came out.
func flatBook() string {
	var b strings.Builder
	b.WriteString("# Book\n\n")
	for _, title := range []string{"Preface", "Conventions", "Contact"} {
		b.WriteString("## " + title + "\n\nA line or two.\n\n")
	}
	b.WriteString("## Chapter 1\n\n" + chapterText())
	b.WriteString("## Conclusion\n\nShort.\n\n")
	b.WriteString("## Chapter 2\n\n" + chapterText())
	b.WriteString("## Conclusion\n\nShort.\n\n")
	return b.String()
}

func TestMinBytesJoinsSmallSectionsWithoutPassingTheLimit(t *testing.T) {
	const limit = 6000 // room for one chapter and its small neighbours, not two chapters
	cases := map[string]struct {
		min       int
		wantParts int
	}{
		"off keeps every section": {min: 0, wantParts: 7},
		"joins the tiny sections": {min: 1000, wantParts: 2},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			plan, err := split.Split([]byte(flatBook()), split.Options{
				Source: "book.md", Limit: limit, MinBytes: tc.min,
			})
			if err != nil {
				t.Fatalf("Split: %v", err)
			}
			if len(plan.Parts) != tc.wantParts {
				t.Fatalf("parts = %d, want %d", len(plan.Parts), tc.wantParts)
			}
			checkJoinedParts(t, plan, limit, tc.min > 0)
		})
	}
}

// checkJoinedParts asserts every part is under the limit and records the joining
// threshold exactly when one was set.
func checkJoinedParts(t *testing.T, plan *split.Plan, limit int, wantRecorded bool) {
	t.Helper()
	for i := range plan.Parts {
		p := &plan.Parts[i]
		if len(p.Content) > limit {
			t.Errorf("%s is %d bytes, over the limit", p.Name, len(p.Content))
		}
		if got := strings.Contains(string(p.Content), "min_part_bytes:"); got != wantRecorded {
			t.Errorf("%s records min_part_bytes = %v, want %v", p.Name, got, wantRecorded)
		}
	}
}

// TestMinBytesJoinsFrontMatterThatOpensWithoutAHeading is go_recipes_book.md's
// shape: a title page of plain text and level-2 headings, then level-1 front matter,
// all small enough to join. The joined span has no heading at its start, so nothing
// owns it, and a shallower heading inside it once made cut re-cut it into the same
// pieces, which joinSmall joined back into the same span, until the stack overflowed.
func TestMinBytesJoinsFrontMatterThatOpensWithoutAHeading(t *testing.T) {
	const limit = 6000 // one chapter and the front matter, not two chapters
	src := "Go Recipes\nA Problem-Solution Approach\n\n" +
		"## A Problem-Solution Approach\n\nA line.\n\n" +
		"## Shiju Varghese\n\nA line.\n\n" +
		"# Contents at a Glance\n\nA line.\n\n" +
		"# Contents\n\n" + strings.Repeat("Chapter n ... page\n", 40) + "\n" +
		"# About the Author\n\nA line.\n\n" +
		"# About the Technical Reviewer\n\nA line.\n\n" +
		"# Chapter 1\n\n" + chapterText() +
		"# Chapter 2\n\n" + chapterText()
	plan, err := split.Split([]byte(src), split.Options{
		Source: "book.md", Limit: limit, MinBytes: 1000,
	})
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if len(plan.Parts) != 3 {
		t.Fatalf("parts = %d, want 3: the joined front matter and two chapters", len(plan.Parts))
	}
	if !strings.Contains(string(plan.Parts[1].Content), "# Chapter 1") {
		t.Errorf("part 2 does not open on Chapter 1")
	}
	checkJoinedParts(t, plan, limit, true)
}
