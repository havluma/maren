package deck

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A full redraw (F2, F3) keeps every row in the pane but writes only the last maxWrite to the terminal
// (18652 rows written froze the console 15 s).
func TestReflowWritesCapped(t *testing.T) {
	file := filepath.Join(t.TempDir(), "deck-reflow.log")
	m := New(Config{ReflowLog: file})
	var buf bytes.Buffer
	m.attach(&buf, 157)
	for c := 0; c < 5; c++ {
		m.print(func(renderer) []string {
			rows := make([]string, 1000)
			for i := range rows {
				rows[i] = fmt.Sprintf("row %d.%d", c, i)
			}
			return rows
		})
	}
	m.flush()
	buf.Reset()
	m.redraw("view")
	if n := m.pane.Len(); n != 5000 {
		t.Errorf("pane keeps %d rows, want 5000", n)
	}
	out := buf.String()
	if strings.Contains(out, "row 2.999\r\n") || !strings.Contains(out, "row 3.0\r\n") || !strings.Contains(out, "row 4.999") {
		t.Errorf("written: %d rows, want the last %d", strings.Count(out, "row "), maxWrite)
	}
	if b, _ := os.ReadFile(file); !strings.Contains(string(b), "rows=5000 wrote=2000 ") {
		t.Errorf("log: %q", b)
	}
}
