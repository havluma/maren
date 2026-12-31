package hosts

import (
	"os/exec"
	"runtime"
	"strings"
	"unicode/utf16"
)

// WSLDistros lists the installed WSL distributions (Windows only).
func WSLDistros() []string {
	if runtime.GOOS != "windows" {
		return nil
	}
	out, err := exec.Command("wsl.exe", "-l", "-q").Output()
	if err != nil {
		return nil
	}
	return parseDistros(out)
}

// parseDistros reads wsl.exe's list, which is UTF-16 (sometimes not).
func parseDistros(out []byte) []string {
	text := string(out)
	if len(out) >= 2 && (out[1] == 0 || (out[0] == 0xff && out[1] == 0xfe)) {
		u := make([]uint16, 0, len(out)/2)
		for i := 0; i+1 < len(out); i += 2 {
			u = append(u, uint16(out[i])|uint16(out[i+1])<<8)
		}
		text = string(utf16.Decode(u))
	}
	var names []string
	for _, l := range strings.Split(text, "\n") {
		l = CleanDistro(strings.Trim(l, "\r\ufeff \t\x00"))
		if l != "" {
			names = append(names, l)
		}
	}
	return names
}

// CleanDistro turns what 'wsl -l' shows ("Ubuntu (Default)") into the name.
func CleanDistro(s string) string {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "* "))
	for _, suffix := range []string{"(Default)", "(Standard)", "(default)"} {
		s = strings.TrimSpace(strings.TrimSuffix(s, suffix))
	}
	return s
}
