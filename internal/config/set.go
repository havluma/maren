package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// DefaultConsoleHeight is the console's height over a session, in % of the screen.
const DefaultConsoleHeight = 60

// ParseConsoleHeight reads "full", "half", "60%" or "60" as a percentage
// ("" is the default).
func ParseConsoleHeight(spec string) (int, error) {
	spec = strings.TrimSpace(strings.ToLower(spec))
	switch spec {
	case "":
		return DefaultConsoleHeight, nil
	case "full", "max", "100%":
		return 100, nil
	case "half":
		return 50, nil
	}
	n, err := strconv.Atoi(strings.TrimSuffix(spec, "%"))
	if err != nil || n < 20 || n > 100 {
		return 0, fmt.Errorf("height: use full, half or a percentage from 20 to 100, not %q", spec)
	}
	return n, nil
}

// ConsoleHeightSpec is how a height percentage is written in the config.
func ConsoleHeightSpec(pct int) string {
	switch pct {
	case 100:
		return "full"
	case 50:
		return "half"
	}
	return fmt.Sprintf("%d%%", pct)
}

// MinConsoleWidth is the narrowest column console_width may ask for.
const MinConsoleWidth = 40

// ParseConsoleWidth reads console_width: "full" (or "", "off", "0") is 0,
// the whole width; else a number of columns, at least MinConsoleWidth.
func ParseConsoleWidth(spec string) (int, error) {
	spec = strings.TrimSpace(strings.ToLower(spec))
	switch spec {
	case "", "full", "off", "0", "max":
		return 0, nil
	}
	n, err := strconv.Atoi(spec)
	if err != nil || n < MinConsoleWidth || n > 1000 {
		return 0, fmt.Errorf("width: use full or a number of columns from %d (e.g. 120), not %q", MinConsoleWidth, spec)
	}
	return n, nil
}

// ConsoleWidthSpec is how a console width is written in the config.
func ConsoleWidthSpec(cols int) string {
	if cols <= 0 {
		return "full"
	}
	return strconv.Itoa(cols)
}

// globalCheck validates (and normalizes) the value of a global setting.
var globalCheck = map[string]func(string) (string, error){
	"console_height": func(v string) (string, error) {
		p, err := ParseConsoleHeight(v)
		if err != nil {
			return "", err
		}
		return ConsoleHeightSpec(p), nil
	},
	"console_width": func(v string) (string, error) {
		n, err := ParseConsoleWidth(v)
		if err != nil {
			return "", err
		}
		return ConsoleWidthSpec(n), nil
	},
	"chore_max_tokens": func(v string) (string, error) {
		if _, err := ParseTokens(v); err != nil {
			return "", err
		}
		return strings.TrimSpace(v), nil
	},
	"theme":               oneOf("theme", "dark", "light"),
	"island_place":        oneOf("island_place", "home", "auto", "friend"),
	"auto_pr":             oneOf("auto_pr", "ready", "draft"),
	"harbor_oar_wait":     positiveDuration("harbor_oar_wait", "2m"),
	"harbor_oar_limit":    positiveDuration("harbor_oar_limit", "20m"),
	"harbor_branch_max":   countOrOpen("harbor_branch_max", "3"),
	"harbor_branch_burst": countOrOpen("harbor_branch_burst", "2"),
	"oar_wait":            positiveDuration("oar_wait", "2m"),
	"oar_limit":           positiveDuration("oar_limit", "2h"),
	"harbor_rest_idle":    positiveDuration("harbor_rest_idle", "2h"),
	"harbor_rest_above": func(v string) (string, error) {
		if _, err := ParseTokens(v); err != nil {
			return "", fmt.Errorf("harbor_rest_above: use a count like 100k (at least 1k), or none; not %q", v)
		}
		return strings.TrimSpace(v), nil
	},
	"idle_news": func(v string) (string, error) {
		d, err := time.ParseDuration(strings.TrimSpace(v))
		if err != nil || d < 0 {
			return "", fmt.Errorf("idle_news: use a duration like 3h (0: never), not %q", v)
		}
		return strings.TrimSpace(v), nil
	},
	"tide_quiet": func(v string) (string, error) {
		d, err := time.ParseDuration(strings.TrimSpace(v))
		if err != nil || d < 0 {
			return "", fmt.Errorf("tide_quiet: use a duration like 15m or 1h, not %q", v)
		}
		return strings.TrimSpace(v), nil
	},
}

// countOrOpen checks a count of one or more (like example), or open.
func countOrOpen(key, example string) func(string) (string, error) {
	return func(v string) (string, error) {
		v = strings.ToLower(strings.TrimSpace(v))
		if v == "open" || v == "" {
			return v, nil
		}
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return v, nil
		}
		return "", fmt.Errorf("%s: use a count like %s, or open (no limit), not %q", key, example, v)
	}
}

// positiveDuration checks a duration above zero, like example.
func positiveDuration(key, example string) func(string) (string, error) {
	return func(v string) (string, error) {
		d, err := time.ParseDuration(strings.TrimSpace(v))
		if err != nil || d <= 0 {
			return "", fmt.Errorf("%s: use a duration like %s, not %q", key, example, v)
		}
		return strings.TrimSpace(v), nil
	}
}

func oneOf(key string, allowed ...string) func(string) (string, error) {
	return func(v string) (string, error) {
		v = strings.ToLower(strings.TrimSpace(v))
		for _, a := range allowed {
			if v == a {
				return v, nil
			}
		}
		return "", fmt.Errorf("%s: use %s, not %q", key, strings.Join(allowed, " or "), v)
	}
}

// globalField finds the Global field with toml tag key that 'maren config set'
// may change: top-level strings and booleans.
func globalField(key string) (reflect.StructField, error) {
	t := reflect.TypeOf(Global{})
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if strings.Split(f.Tag.Get("toml"), ",")[0] != key {
			continue
		}
		switch {
		case f.Type.Kind() == reflect.String,
			f.Type.Kind() == reflect.Ptr && f.Type.Elem().Kind() == reflect.Bool:
			return f, nil
		}
		return f, fmt.Errorf("%s is not a simple setting: edit it in the file", key)
	}
	return reflect.StructField{}, fmt.Errorf("unknown setting %q (settings: %s)", key, strings.Join(GlobalKeys(), ", "))
}

// GlobalKeys lists the settings 'maren config set' can change.
func GlobalKeys() []string {
	var keys []string
	t := reflect.TypeOf(Global{})
	for i := 0; i < t.NumField(); i++ {
		key := strings.Split(t.Field(i).Tag.Get("toml"), ",")[0]
		if _, err := globalField(key); err == nil {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

// GlobalValue returns the value of key as written in the global config file
// ("" and false when it is not set there).
func GlobalValue(key string) (string, bool, error) {
	f, err := globalField(key)
	if err != nil {
		return "", false, err
	}
	g := &Global{}
	if _, err := toml.DecodeFile(GlobalPath(), g); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", false, fmt.Errorf("reading %s: %w", GlobalPath(), err)
	}
	v := reflect.ValueOf(g).Elem().FieldByIndex(f.Index)
	if v.Kind() == reflect.Ptr {
		if v.IsNil() {
			return "", false, nil
		}
		return strconv.FormatBool(v.Elem().Bool()), true, nil
	}
	return v.String(), v.String() != "", nil
}

// SetGlobal writes key = value to the global config (~/.maren/config.toml),
// creating the file from GlobalTemplate if needed. Comments and other keys
// are kept. It returns the value as written (normalized, e.g. "full").
func SetGlobal(key, value string) (string, error) {
	f, err := globalField(key)
	if err != nil {
		return "", err
	}
	var lit string
	var want any
	if f.Type.Kind() == reflect.Ptr {
		b, err := strconv.ParseBool(strings.TrimSpace(strings.ToLower(value)))
		if err != nil {
			return "", fmt.Errorf("%s: use true or false, not %q", key, value)
		}
		value, lit, want = strconv.FormatBool(b), strconv.FormatBool(b), b
	} else {
		if check := globalCheck[key]; check != nil {
			if value, err = check(value); err != nil {
				return "", err
			}
		}
		lit, want = tomlString(value), value
	}
	return value, editGlobal(key, key+" = "+lit, want)
}

var bareKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// SetInTable writes key = value in the [table] of the global config
// (value "": removes it), e.g. SetInTable("roles", "talk", "anthropic:haiku").
// Comments and everything else are kept; like SetGlobal it checks the
// result before it replaces the file.
func SetInTable(table, key, value string) error {
	if !bareKey.MatchString(table) || !bareKey.MatchString(key) {
		return fmt.Errorf("use letters, digits, - and _ in names, not %q", table+"."+key)
	}
	line := ""
	if value != "" {
		line = key + " = " + tomlString(value)
	}
	return editFile(table+"."+key, func(text string) string { return setInTable(text, table, key, line) }, func(m map[string]any) (any, bool) {
		t, ok := m[table].(map[string]any)
		if !ok {
			return nil, false
		}
		v, ok := t[key]
		return v, ok
	}, func(m map[string]any) {
		if t, ok := m[table].(map[string]any); ok {
			delete(t, key)
			if len(t) == 0 {
				delete(m, table)
			}
		}
	}, wantOf(value))
}

func wantOf(value string) any {
	if value == "" {
		return nil
	}
	return value
}

// setInTable is setTopLevel for a key in [table]: the table is added at
// the end when there is none.
func setInTable(text, table, key, line string) string {
	nl := "\n"
	if strings.Contains(text, "\r\n") {
		nl = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	head := regexp.MustCompile(`^\s*\[\s*` + regexp.QuoteMeta(table) + `\s*\]\s*(#.*)?$`)
	active := regexp.MustCompile(`^\s*` + regexp.QuoteMeta(key) + `\s*=`)
	start := -1
	for i, l := range lines {
		if head.MatchString(l) {
			start = i
			break
		}
	}
	if start < 0 {
		if line == "" {
			return text
		}
		for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
			lines = lines[:len(lines)-1]
		}
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, "["+table+"]", line, "")
		return strings.Join(lines, nl)
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		if tableHeader.MatchString(lines[i]) {
			end = i
			break
		}
	}
	for i := start + 1; i < end; i++ {
		if active.MatchString(lines[i]) {
			if line == "" {
				lines = append(lines[:i], lines[i+1:]...)
			} else {
				lines[i] = line
			}
			return strings.Join(lines, nl)
		}
	}
	if line == "" {
		return text
	}
	at := end
	for at > start+1 && strings.TrimSpace(lines[at-1]) == "" {
		at--
	}
	return strings.Join(insert(lines, at, line), nl)
}

// editGlobal writes line for the top-level key in the global config (removes
// it when line is ""). Before replacing the file atomically it checks that
// the result parses, that key now holds want (is gone for nil) and that
// nothing else changed.
func editGlobal(key, line string, want any) error {
	return editFile(key, func(text string) string { return setTopLevel(text, key, line) }, func(m map[string]any) (any, bool) {
		v, ok := m[key]
		return v, ok
	}, func(m map[string]any) { delete(m, key) }, want)
}

// editFile changes the global config with change. Before replacing the
// file atomically it checks that the result parses, that get finds want
// (finds nothing for nil) and that nothing else changed (drop takes the
// changed setting out of both before they are compared).
func editFile(name string, change func(string) string, get func(map[string]any) (any, bool), drop func(map[string]any), want any) error {
	path := GlobalPath()
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real // keep a linked config (dotfiles) linked
	}
	mode := fs.FileMode(0o644)
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		b, err = []byte(GlobalTemplate), nil
	} else if st, serr := os.Stat(path); serr == nil {
		mode = st.Mode().Perm()
	}
	if err != nil {
		return err
	}
	before := map[string]any{}
	if _, err := toml.Decode(string(b), &before); err != nil {
		return fmt.Errorf("reading %s: %w (fix it in the file)", path, err)
	}
	out := change(string(b))
	after := map[string]any{}
	unsafe := fmt.Errorf("%s: could not change %s safely; edit the file", path, name)
	if _, err := toml.Decode(out, &after); err != nil {
		return unsafe
	}
	got, has := get(after)
	if (want == nil && has) || (want != nil && !reflect.DeepEqual(got, want)) {
		return unsafe
	}
	drop(before)
	drop(after)
	if !reflect.DeepEqual(before, after) {
		return unsafe
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.toml")
	if err != nil {
		return err
	}
	_, err = tmp.WriteString(out)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), mode)
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

var tableHeader = regexp.MustCompile(`^\s*\[`)

// setTopLevel replaces the top-level line "key = ..." in text with line
// (removes it when line is ""). Without one, line goes after a commented
// "# key = ..." example, or else at the end of the top-level part (before
// the first [table]).
func setTopLevel(text, key, line string) string {
	nl := "\n"
	if strings.Contains(text, "\r\n") {
		nl = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	active := regexp.MustCompile(`^\s*` + regexp.QuoteMeta(key) + `\s*=`)
	example := regexp.MustCompile(`^\s*#\s*` + regexp.QuoteMeta(key) + `\s*=`)
	end, found, hint := len(lines), -1, -1
	for i, l := range lines {
		if tableHeader.MatchString(l) {
			end = i
			break
		}
		if active.MatchString(l) {
			found = i
		} else if hint < 0 && example.MatchString(l) {
			hint = i
		}
	}
	switch {
	case found >= 0 && line == "":
		lines = append(lines[:found], lines[found+1:]...)
	case found >= 0:
		lines[found] = line
	case line == "":
	case hint >= 0:
		lines = insert(lines, hint+1, line)
	default:
		at := end
		for at > 0 && strings.TrimSpace(lines[at-1]) == "" {
			at--
		}
		add := []string{line}
		if at == end && end < len(lines) {
			add = append(add, "") // a blank line before the [table]
		}
		lines = insert(lines, at, add...)
	}
	return strings.Join(lines, nl)
}

func insert(lines []string, at int, add ...string) []string {
	out := make([]string, 0, len(lines)+len(add))
	out = append(out, lines[:at]...)
	out = append(out, add...)
	return append(out, lines[at:]...)
}

// tomlString writes s as a TOML basic string.
func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
