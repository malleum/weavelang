package docs

import (
	"strings"
	"testing"

	weave "github.com/malleum/weave"
)

func TestSectionsSkipFencedComments(t *testing.T) {
	md := "# Top\n\nintro\n\n## One\n\n```weave\n# not a heading\nx is 1\n```\n\n### Inner\n\ntext\n\n## Two\n\nend\n"
	secs := Sections(md)
	var titles []string
	for _, s := range secs {
		titles = append(titles, s.Title)
	}
	if got := strings.Join(titles, "|"); got != "Top|One|Inner|Two" {
		t.Fatalf("headings: %s", got)
	}
	if !strings.Contains(secs[1].Text, "### Inner") || strings.Contains(secs[1].Text, "## Two") {
		t.Errorf("a section holds its subsections and stops at the next one as high:\n%s", secs[1].Text)
	}
}

func TestLookupPrefersHeadings(t *testing.T) {
	md := "# Book\n\n## Named fields\n\nfields by name\n\n## Other\n\nmentions named fields here\n"
	titled, mentioned := Lookup(md, "named fields")
	if len(titled) != 1 || titled[0].Title != "Named fields" || mentioned != nil {
		t.Fatalf("titled %v, mentioned %v", titled, mentioned)
	}
	titled, mentioned = Lookup(md, "here")
	if titled != nil || len(mentioned) != 1 || mentioned[0].Title != "Other" {
		t.Fatalf("a word in the text names the deepest section holding it: titled %v, mentioned %v", titled, mentioned)
	}
}

// The documents are the ones in the repository, so the compiler answers what
// the tutorial says — the question that started this was how to name a
// type's fields, from a compiler installed with no docs beside it.
func TestTheBuiltInDocsAnswerSyntaxQuestions(t *testing.T) {
	titled, _ := Lookup(weave.Tutorial, "named fields")
	if len(titled) == 0 || !strings.Contains(titled[0].Text, "(name Type)") {
		t.Fatalf("the tutorial's section on named fields was not found")
	}
	if titled, _ := Lookup(weave.Spec, "where"); len(titled) == 0 {
		t.Errorf("the spec's section on `where` was not found")
	}
}
