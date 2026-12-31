package deck

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/havluma/carrier/input"
)

// The box is kept on disk, and so are the drafts put aside with Ctrl+S: a
// restart (a tide) brings back what was typed and not sent.

// loadStore brings back the box and the drafts. The first time, the old
// composer's kept draft becomes a draft.
func (m *Model) loadStore() {
	f := m.cfg.DraftsFile
	if f == "" {
		return
	}
	if s, ok := input.Load(f); ok {
		m.box.Restore(s)
		m.saved = s
		return
	}
	if old := m.cfg.OldDraftFile; old != "" {
		var d struct{ Text, Mode string }
		if b, err := os.ReadFile(old); err == nil && json.Unmarshal(b, &d) == nil && d.Mode != "note" && strings.TrimSpace(d.Text) != "" {
			m.box.Restore(input.Saved{Drafts: []string{d.Text}})
			m.saveStore()
		}
	}
}

// saveStore writes the box and the drafts (atomically, and only when they changed).
func (m *Model) saveStore() {
	f := m.cfg.DraftsFile
	if f == "" {
		return
	}
	s := m.box.Saved()
	if m.saving { // the write that runs off the loop is done first, so it cannot land after this one
		d := <-m.saveCh
		m.saving = false
		if d.err == nil {
			m.saved = d.s
		}
	}
	if s.Equal(m.saved) || (s.Box == "" && len(s.Drafts) == 0 && m.saved.Box == "" && len(m.saved.Drafts) == 0) {
		return
	}
	m.saveMu.Lock()
	err := input.Save(f, s)
	m.saveMu.Unlock()
	if err == nil {
		m.saved = s
	}
}

// saveAsync is the save that follows a key: the write goes off the loop (a
// disk can be slow), so typing never waits for it. One runs at a time; the
// box is looked at again when it is done.
func (m *Model) saveAsync() {
	f := m.cfg.DraftsFile
	if f == "" || m.saving {
		if m.saving {
			m.saveT = time.NewTimer(100 * time.Millisecond) // after the one that runs
		}
		return
	}
	s := m.box.Saved()
	if s.Equal(m.saved) || (s.Box == "" && len(s.Drafts) == 0 && m.saved.Box == "" && len(m.saved.Drafts) == 0) {
		return
	}
	m.saving = true
	go func() {
		m.saveMu.Lock()
		err := input.Save(f, s)
		m.saveMu.Unlock()
		m.saveCh <- saveDone{s, err}
	}()
}

// matches are the names that start with prefix (any case), the shortest first.
func matches(names []string, prefix string) []string {
	var out []string
	seen := map[string]bool{}
	for _, n := range names {
		if n != "" && !seen[n] && strings.HasPrefix(strings.ToLower(n), strings.ToLower(prefix)) {
			seen[n] = true
			out = append(out, n)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return len(out[i]) < len(out[j]) })
	return out
}
