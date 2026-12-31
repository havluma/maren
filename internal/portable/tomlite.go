package portable

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// readTOML reads the simple TOML the home uses: "key = value" lines under
// [section] headers, into "section.key" -> value (strings unquoted, other
// values as written). Arrays and inline tables stay raw text. A missing
// file is an empty map.
func readTOML(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]string{}
	section := ""
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
			continue
		case strings.HasPrefix(line, "[[") && strings.HasSuffix(line, "]]"):
			section = strings.TrimSpace(line[2 : len(line)-2])
			continue
		case strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]"):
			section = strings.TrimSpace(line[1 : len(line)-1])
			out[section] = ""
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.Trim(strings.TrimSpace(k), `"`)
		if section != "" {
			k = section + "." + k
		}
		out[k] = tomlValue(strings.TrimSpace(v))
	}
	return out, sc.Err()
}

// tomlValue unquotes a basic or literal string; anything else is returned
// without a trailing comment.
func tomlValue(v string) string {
	switch {
	case strings.HasPrefix(v, `"`):
		if end := closingQuote(v); end > 0 {
			if s, err := strconv.Unquote(v[:end+1]); err == nil {
				return s
			}
			return v[1:end]
		}
	case strings.HasPrefix(v, "'"):
		if end := strings.Index(v[1:], "'"); end >= 0 {
			return v[1 : end+1]
		}
	}
	if i := strings.Index(v, " #"); i >= 0 {
		v = v[:i]
	}
	return strings.TrimSpace(v)
}

// closingQuote is the index of the quote that ends the basic string v.
func closingQuote(v string) int {
	for i := 1; i < len(v); i++ {
		switch v[i] {
		case '\\':
			i++
		case '"':
			return i
		}
	}
	return -1
}
