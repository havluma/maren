package deck

import (
	"bytes"
	"strings"
	"testing"

	"github.com/havluma/carrier/width"
)

// Nothing cut (the captain's rule): a "⟲ <command>" row wider than the console wraps under the
// command's first char, like a draft's text, never cut with "…"; every word is there.
func TestCommandRowsWrapNeverCut(t *testing.T) {
	const w = 60
	var buf bytes.Buffer
	m := New(Config{})
	m.attach(&buf, w)
	cmd := "cd C:/Users/alice.EXAMPLE/.maren/vessels/foot1b/work/m && go test -run TestCommandRowsWrapNeverCut ./internal/deck && git log --oneline -3 && echo the-very-last-word"
	m.onNews([]News{{Doing: cmd}})
	m.flush()
	var rows []string
	for _, r := range strings.Split(strip(buf.String()), "\n") {
		if r = strings.TrimRight(strings.TrimLeft(r, "\r"), " \r"); strings.TrimSpace(r) != "" {
			rows = append(rows, r)
		}
	}
	t.Logf("the command rows:\n%s", strings.Join(rows, "\n"))
	if len(rows) < 3 {
		t.Fatalf("want the command wrapped over 3+ rows at width %d, got %d:\n%s", w, len(rows), strings.Join(rows, "\n"))
	}
	if !strings.HasPrefix(rows[0], "  ⟲ ") {
		t.Errorf("first row is not \"  ⟲ <command>\": %q", rows[0])
	}
	var got []string
	for i, r := range rows {
		if strings.Contains(r, "…") {
			t.Errorf("row %d is cut with …: %q", i, r)
		}
		if width.String(r) > w {
			t.Errorf("row %d is %d wide, over %d: %q", i, width.String(r), w, r)
		}
		if i == 0 {
			got = append(got, strings.TrimPrefix(r, "  ⟲ "))
			continue
		}
		if !strings.HasPrefix(r, "    ") || r[4] == ' ' {
			t.Errorf("row %d is not indented under the command's first char (4 columns): %q", i, r)
		}
		got = append(got, strings.TrimSpace(r))
	}
	if strings.Join(strings.Fields(strings.Join(got, " ")), "") != strings.Join(strings.Fields(cmd), "") {
		t.Errorf("the command is not there word for word:\n got %q\nwant %q", strings.Join(got, " "), cmd)
	}
}

func TestWrapCmdKeepsEveryChar(t *testing.T) {
	for _, c := range []struct {
		cmd string
		w   int
	}{
		{"short", 40},
		{"a b c d e f g h i j k l m n o p", 5},
		{strings.Repeat("x", 23), 7},
		{"grep -rn \"**\" internal/deck\nsecond line of a heredoc", 12},
	} {
		rows := wrapCmd(c.cmd, c.w)
		for _, r := range rows {
			if width.String(r) > c.w {
				t.Errorf("%q at %d: row %q too wide", c.cmd, c.w, r)
			}
		}
		if strings.Join(strings.Fields(strings.Join(rows, " ")), "") != strings.Join(strings.Fields(c.cmd), "") {
			t.Errorf("%q at %d: not word for word: %q", c.cmd, c.w, rows)
		}
	}
}
