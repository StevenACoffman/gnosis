package split

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// limit is large enough to hold the frontmatter reserve plus a few small sections.
const limit = frontmatterReserve + 3000

// para returns n bytes of paragraph text ending in a blank line, so tests can size
// sections precisely without the content mattering.
func para(n int) string {
	line := strings.Repeat("word ", 15) + "\n"
	var b strings.Builder
	for b.Len() < n {
		b.WriteString(line)
	}
	b.WriteString("\n")
	return b.String()
}

func mustSplit(t *testing.T, src string, opt Options) *Plan {
	t.Helper()
	if opt.Source == "" {
		opt.Source = "book.md"
	}
	if opt.Limit == 0 {
		opt.Limit = limit
	}
	plan, err := Split([]byte(src), opt)
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	return plan
}

func names(plan *Plan) []string {
	out := make([]string, 0, len(plan.Parts))
	for i := range plan.Parts {
		out = append(out, plan.Parts[i].Name)
	}
	return out
}

func TestASourceUnderTheLimitIsNotSplit(t *testing.T) {
	plan := mustSplit(t, "# Title\n\n"+para(100), Options{})
	if len(plan.Parts) != 0 {
		t.Fatalf("got %d parts for a source under the limit, want 0", len(plan.Parts))
	}
	if plan.SHA256 == "" {
		t.Error("the digest is recorded even when nothing is split")
	}
}

func TestChaptersAreCutAndTheTrailNamesTheBook(t *testing.T) {
	src := "# Book\n\nfront\n\n" +
		"## One\n\n" + para(2000) +
		"## Two\n\n" + para(2000) +
		"## Three\n\n" + para(2000)
	plan := mustSplit(t, src, Options{})

	want := []string{"book-01-book.md", "book-02-two.md", "book-03-three.md"}
	if got := names(plan); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf(
			"names = %v, want %v (the lead joins the first chapter and names the part)",
			got,
			want,
		)
	}
	if got := plan.Parts[1].Headings; strings.Join(got, "/") != "Book/Two" {
		t.Errorf("trail = %v, want [Book Two]", got)
	}
	if plan.Parts[0].Start != 0 || plan.Parts[len(plan.Parts)-1].End != len(src) {
		t.Error("the parts do not span the source")
	}
}

func TestAnOversizeChapterIsCutAtItsSections(t *testing.T) {
	src := "# Book\n\n" +
		"## One\n\n" + para(500) +
		"## Two\n\n" + para(200) +
		"### Two A\n\n" + para(2500) +
		"### Two B\n\n" + para(2500)
	plan := mustSplit(t, src, Options{})

	var trails []string
	for _, p := range plan.Parts {
		trails = append(trails, strings.Join(p.Headings, "/"))
	}
	got := strings.Join(trails, " | ")
	if !strings.Contains(got, "Book/Two | ") || !strings.Contains(got, "Book/Two/Two B") {
		t.Fatalf("trails = %s; Two should have been cut, its lead joined to Two A", got)
	}
	if len(plan.Oversize) != 0 {
		t.Errorf("oversize = %v, want none", plan.Oversize)
	}
}

func TestAHeadingInsideAFenceIsNotACutPoint(t *testing.T) {
	src := "# Book\n\n" +
		"## One\n\n" + para(1500) + "```sh\n# not a heading\n```\n\n" + para(1500) +
		"## Two\n\n" + para(1500)
	plan := mustSplit(t, src, Options{})
	for _, p := range plan.Parts {
		if strings.Contains(p.Name, "not-a-heading") {
			t.Fatalf("cut at a fenced comment: %v", names(plan))
		}
	}
}

func TestASetextHeadingIsACutPoint(t *testing.T) {
	src := "Book\n====\n\n" +
		"One\n---\n\n" + para(2800) +
		"Two\n---\n\n" + para(2800)
	plan := mustSplit(t, src, Options{})
	if got := names(plan); len(got) != 2 || !strings.HasSuffix(got[1], "-two.md") {
		t.Fatalf("names = %v, want a part per setext section", got)
	}
}

func TestADefinitionUsedInAnotherPartIsCopiedThere(t *testing.T) {
	src := "# Book\n\n" +
		"## One\n\n" + "See [the spec][spec].\n\n[spec]: https://example.org/spec \"Spec\"\n\n" +
		para(2500) +
		"## Two\n\n" + "Again, [the spec][spec].\n\n" + para(2500)
	plan := mustSplit(t, src, Options{})
	if len(plan.Parts) != 2 {
		t.Fatalf("got %d parts, want 2", len(plan.Parts))
	}
	two := plan.Parts[1]
	if strings.Join(two.Copied, ",") != "spec" {
		t.Errorf("copied = %v, want [spec]", two.Copied)
	}
	if !bytes.Contains(two.Content, []byte("[spec]: https://example.org/spec \"Spec\"\n")) {
		t.Error("the definition was not copied verbatim")
	}
	if len(plan.Parts[0].Copied) != 0 {
		t.Error("the part holding the definition should not copy it")
	}
}

func TestLevelCutsChaptersThatWouldFitTogether(t *testing.T) {
	src := "# Book\n\n## One\n\n" + para(100) + "## Two\n\n" + para(100)
	plan := mustSplit(t, src, Options{Level: 2})
	if got := names(plan); len(got) != 3 {
		t.Fatalf("names = %v, want the lead and one part per chapter", got)
	}
}

func TestAStretchWithNoHeadingIsPlannedAndReportedOversize(t *testing.T) {
	src := "# Book\n\n## One\n\n" + para(limit+500) + "## Two\n\n" + para(100)
	plan := mustSplit(t, src, Options{})
	if len(plan.Oversize) != 1 || !strings.HasSuffix(plan.Oversize[0], "-one.md") {
		t.Fatalf("oversize = %v, want the one heading-less chapter", plan.Oversize)
	}
}

func TestFrontmatterInTheSourceIsRefused(t *testing.T) {
	_, err := Split([]byte("---\ntitle: x\n---\n\n# Book\n"), Options{Source: "b.md", Limit: 10})
	if !errors.Is(err, ErrFrontmatter) {
		t.Fatalf("err = %v, want ErrFrontmatter", err)
	}
}

func TestSplittingIsDeterministic(t *testing.T) {
	src := "# Book\n\n## One\n\n" + para(2000) + "## Two\n\n" + para(2000) +
		"## Three\n\n" + para(2000)
	a := mustSplit(t, src, Options{})
	b := mustSplit(t, src, Options{})
	if len(a.Parts) != len(b.Parts) {
		t.Fatal("two runs planned different part counts")
	}
	for i := range a.Parts {
		if a.Parts[i].Name != b.Parts[i].Name ||
			!bytes.Equal(a.Parts[i].Content, b.Parts[i].Content) {
			t.Fatalf("part %d differs between runs", i+1)
		}
	}
}

func TestEveryPartRecordsWhereItCameFrom(t *testing.T) {
	src := "# Book\n\n## One\n\n" + para(2800) + "## Two\n\n" + para(2800)
	plan := mustSplit(t, src, Options{})
	p := plan.Parts[1]
	for _, want := range []string{
		"source: book.md\n",
		"source_sha256: " + plan.SHA256 + "\n",
		"part: 2\n",
		"parts: 2\n",
		"splitter_version: " + strconv.Itoa(Version) + "\n",
	} {
		if !bytes.Contains(p.Content, []byte(want)) {
			t.Errorf("frontmatter lacks %q", want)
		}
	}
	if !strings.HasPrefix(src[p.Start:], "## Two") {
		t.Errorf("part 2 starts at byte %d, which is not its heading", p.Start)
	}
}

// The checks verify runs are the package's promise, so each is shown able to fail.
func TestVerifyRefusesAPartThatChangesTheRendering(t *testing.T) {
	src := []byte("# A\n\ntext\n\n# B\n\nmore\n")
	good := []Part{
		{Start: 0, End: 11, Content: []byte("---\nx: 1\n---\n\n# A\n\ntext\n")},
		{Start: 11, End: len(src), Content: []byte("---\nx: 2\n---\n\n# B\n\nmore\n")},
	}
	if err := verify(src, good); err != nil {
		t.Fatalf("a faithful split was refused: %v", err)
	}

	gap := []Part{good[0], {Start: 12, End: len(src), Content: good[1].Content}}
	if err := verify(src, gap); err == nil {
		t.Error("a gap between parts was accepted")
	}

	altered := []Part{good[0], {
		Start: 11, End: len(src),
		Content: []byte("---\nx: 2\n---\n\n# B\n\nmore\n\n[x]: /y\n\nextra\n"),
	}}
	if err := verify(src, altered); !errors.Is(err, ErrRenderChanged) {
		t.Errorf("err = %v, want ErrRenderChanged for added content", err)
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{
		"Chapter 8: Transactions":  "chapter-8-transactions",
		"What You Won’t Find Here": "what-you-won-t-find-here",
		"  ":                       "section",
		strings.Repeat("abc ", 40): "abc-abc-abc-abc-abc-abc-abc-abc-abc-abc-abc-abc",
	} {
		if got := slug(in); got != want {
			t.Errorf("slug(%q) = %q, want %q", in, got, want)
		}
	}
}

// drawBook draws a Markdown source: optional text before any heading, then sections at
// any of three levels in any order, each with a body of any size.
func drawBook(t *rapid.T) string {
	// Front matter, which owns and fitsWhole treat specially, among ordinary titles.
	titles := []string{
		"Preface", "Contents", "About the Author", "Introduction", "Chapter", "Part", "Appendix",
	}
	var b strings.Builder
	if rapid.Bool().Draw(t, "lead") {
		b.WriteString("Title\nSubtitle\n\n")
	}
	n := rapid.IntRange(0, 40).Draw(t, "sections")
	for i := range n {
		level := rapid.IntRange(1, 3).Draw(t, "level")
		title := rapid.SampledFrom(titles).Draw(t, "title")
		b.WriteString(strings.Repeat("#", level) + " " + title + " " + strconv.Itoa(i) + "\n\n")
		b.WriteString(para(rapid.IntRange(0, 4000).Draw(t, "body")))
	}
	return b.String()
}

// drawOptions draws the inputs Split accepts. Limit is drawn relative to the source, a
// concentration rather than a contract bound: a limit far above the source plans
// nothing, and one far below cuts at every heading, so neither reaches the joins.
func drawOptions(t *rapid.T, src string) Options {
	return Options{
		Source:   "book.md",
		Limit:    rapid.IntRange(1, 2*len(src)+frontmatterReserve).Draw(t, "limit"),
		MinBytes: rapid.Int().Draw(t, "minBytes"),
		Level:    rapid.IntRange(0, 6).Draw(t, "level"), // the CLI accepts 0 and 1-6
	}
}

// spec: Split's Ensures — the parts tile the source. Reaching the assertion at all is
// the termination property: a cut that made no progress overflowed the stack.
func TestSplitTerminatesAndThePartsTileTheSource(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		src := drawBook(t)
		plan, err := Split([]byte(src), drawOptions(t, src))
		if err != nil {
			t.Fatalf("Split: %v", err)
		}
		if len(plan.Parts) == 0 {
			return
		}
		at := 0
		for i := range plan.Parts {
			p := &plan.Parts[i]
			// An empty source forced to a level is one empty part, which tiles it.
			if p.Start != at || p.End == p.Start && src != "" {
				t.Fatalf("part %d covers [%d, %d), want it to start at %d and be non-empty",
					i, p.Start, p.End, at)
			}
			at = p.End
		}
		if at != len(src) {
			t.Fatalf("the parts end at %d of %d bytes", at, len(src))
		}
	})
}

// spec: MinBytes joins pieces and never cuts one, so turning it on never adds a part.
func TestMinBytesNeverAddsAPart(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		src := drawBook(t)
		opt := drawOptions(t, src)
		opt.MinBytes = 0
		without, err := Split([]byte(src), opt)
		if err != nil {
			t.Fatalf("Split without MinBytes: %v", err)
		}
		opt.MinBytes = rapid.IntRange(1, 2*len(src)+1).Draw(t, "minBytes")
		with, err := Split([]byte(src), opt)
		if err != nil {
			t.Fatalf("Split with MinBytes %d: %v", opt.MinBytes, err)
		}
		if len(with.Parts) > len(without.Parts) {
			t.Fatalf("MinBytes %d gave %d parts, %d without it",
				opt.MinBytes, len(with.Parts), len(without.Parts))
		}
	})
}
