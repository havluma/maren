package deck

import (
	"strings"
	"testing"
	"time"
)

// A calm stream: the captain's own block is headed "<person>  HH:MM" (no arrow, no kind), a report that only
// says its turn ended makes no rows, and an empty draft ("quiet", "ears: …") is not a draft.
func TestCalmStream(t *testing.T) {
	r, at := renderer{W: 100}, time.Now()
	words := strip(strings.Join(gutter(liveWords(r, "Ada", at, at, "hello sea"), 100, "", band(false)), "\n"))
	if head, _, _ := strings.Cut(strings.TrimPrefix(words, "\n"), "\n"); strings.Contains(head, "→") || strings.Contains(head, "question") || !strings.HasPrefix(head, "ada  ") {
		t.Errorf("the captain's head: %q", head)
	}
	ended := LiveItem{Name: "backend", Since: at.Add(-2 * time.Second), Done: true, OK: true, Took: 2 * time.Second, Result: "its turn ended"}
	if rows := foldRows("Ada", []LiveItem{ended})(r); len(rows) != 0 {
		t.Errorf("an empty report makes rows: %q", rows)
	}
	if !emptyDraft("quiet\n") || !emptyDraft("ears: useful –; noise 1; missed –") || emptyDraft("quietly done") {
		t.Error("emptyDraft does not match narrowly")
	}
}
