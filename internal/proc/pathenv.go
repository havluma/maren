package proc

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// UserPathFileEnv names a file that stands in for the user's PATH setting
// (the registry on Windows, the shell start files elsewhere). Tests set it,
// so they never change the real one.
const UserPathFileEnv = "MAREN_USER_PATH_FILE"

// FixUserPath takes the folder out off the user's PATH (the setting new
// terminals read; no admin needed) and puts in on it, at the end. It says
// what changed and returns how to undo it.
func FixUserPath(out, in string) (string, func() error, error) {
	if f := os.Getenv(UserPathFileEnv); f != "" {
		b, err := os.ReadFile(f)
		if err != nil && !os.IsNotExist(err) {
			return "", nil, err
		}
		old := strings.TrimSpace(string(b))
		now, said := EditPathList(old, string(os.PathListSeparator), out, in, nil)
		if now == old {
			return "", func() error { return nil }, nil
		}
		if err := os.WriteFile(f, []byte(now+"\n"), 0o644); err != nil {
			return "", nil, err
		}
		return said + " (" + f + ")", func() error { return os.WriteFile(f, b, 0o644) }, nil
	}
	return fixUserPath(out, in)
}

// EditPathList takes out off a PATH list and puts in at its end (when it is
// not there yet). expand writes an entry as a path (%LOCALAPPDATA%...); nil
// keeps entries as they are. It returns the new list and what changed.
func EditPathList(list, sep, out, in string, expand func(string) string) (string, string) {
	var keep, said []string
	have := false
	for _, e := range strings.Split(list, sep) {
		if strings.TrimSpace(e) == "" {
			continue
		}
		p := e
		if expand != nil {
			p = expand(e)
		}
		p = strings.TrimRight(strings.TrimSpace(p), `\/`)
		if out != "" && samePathEntry(p, out) {
			said = append(said, "took "+e+" off PATH")
			continue
		}
		if in != "" && samePathEntry(p, in) {
			have = true
		}
		keep = append(keep, e)
	}
	if in != "" && !have {
		keep = append(keep, in)
		said = append(said, "put "+in+" on PATH")
	}
	if len(said) == 0 {
		return list, ""
	}
	return strings.Join(keep, sep), strings.Join(said, ", ")
}

func samePathEntry(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// SwapPathEnv is env with PATH's out entry taken off and in put first, for
// a program started now (it does not read the user's setting anew).
func SwapPathEnv(env []string, out, in string) []string {
	res := make([]string, 0, len(env))
	for _, e := range env {
		k, v, ok := strings.Cut(e, "=")
		if ok && strings.EqualFold(k, "PATH") {
			now, _ := EditPathList(v, string(os.PathListSeparator), out, "", nil)
			parts := []string{in}
			for _, p := range strings.Split(now, string(os.PathListSeparator)) {
				if p != "" && !samePathEntry(strings.TrimRight(p, `\/`), in) {
					parts = append(parts, p)
				}
			}
			e = k + "=" + strings.Join(parts, string(os.PathListSeparator))
		}
		res = append(res, e)
	}
	return res
}
