// Package scrub strips secrets from text before it reaches a model, a
// transcript, a log or a repo: what looks like a token, key or password
// (patterns).
package scrub

import (
	"bytes"
	"regexp"
)

// Redacted replaces a secret.
const Redacted = "[secret removed by maren]"

// What looks like a secret.
var (
	whole = []*regexp.Regexp{
		regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`),
		regexp.MustCompile(`\b(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{20,}`),
		regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}`),
		regexp.MustCompile(`\bsk-(?:ant-|proj-)?[A-Za-z0-9_-]{20,}`),
		regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`),
		regexp.MustCompile(`\bxox[abposr]-[A-Za-z0-9-]{10,}`),
		regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}`),
		regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{20,}`),
		regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}`), // a JWT
	}
	// name = value, name: "value", Bearer value: the value goes
	value = []*regexp.Regexp{
		regexp.MustCompile(`(?i)((?:\b|_)(?:api[_-]?key|apikey|secret|client[_-]?secret|password|passwd|pwd|access[_-]?key|access[_-]?token|auth[_-]?token|refresh[_-]?token|token|accountkey|sharedaccesskey|connection[_-]?string)(?:\\?["'])?\s*[:=]\s*(?:\\?["'])?)([^\s"'\\,;}]{8,})`),
		regexp.MustCompile(`(?i)\b(bearer\s+)([A-Za-z0-9._~+/=-]{16,})`),
		regexp.MustCompile(`(?i)(://[^\s:/@"'\\]+:)([^\s@/"'\\]{4,})(@)`), // https://user:password@host
	}
)

// Bytes strips what looks like a secret, line by line (the same every
// time, so a text that only grew keeps its stripped prefix).
func Bytes(b []byte) []byte {
	lines := bytes.Split(b, []byte("\n"))
	for i, l := range lines {
		lines[i] = Line(l)
	}
	return bytes.Join(lines, []byte("\n"))
}

// Line strips what looks like a secret from one line.
func Line(l []byte) []byte {
	for _, re := range whole {
		l = re.ReplaceAll(l, []byte(Redacted))
	}
	for _, re := range value {
		l = re.ReplaceAllFunc(l, func(m []byte) []byte {
			sub := re.FindSubmatch(m)
			if len(sub) < 3 || bytes.Contains(sub[2], []byte(Redacted)) {
				return m
			}
			out := append([]byte{}, sub[1]...)
			out = append(out, Redacted...)
			for _, s := range sub[3:] {
				out = append(out, s...)
			}
			return out
		})
	}
	return l
}

// String is Bytes for a string.
func String(s string) string { return string(Bytes([]byte(s))) }
