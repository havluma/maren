package scrub

import (
	"regexp"
	"strconv"
	"strings"
)

// Customer data cannot be stripped the way a secret is: a file that looks
// like it holds some does not leave for a remote at all (#232). False
// positives are fine: such a file only stays on the user's machines.

var (
	// a Swedish personnummer or samordningsnummer: YYMMDD or YYYYMMDD, an
	// optional - or +, then four digits
	personnummerRe = regexp.MustCompile(`\b(?:\d{2})?(\d{2})(\d{2})(\d{2})[-+]?\d{4}\b`)
	emailRe        = regexp.MustCompile(`(?i)\b[a-z0-9._%+-]+@([a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,})\b`)
	// +46 or 07x, then 8 or more digits in all
	phoneRe = regexp.MustCompile(`(?:\+46|\b07)[\d \-]{6,}\d`)
	// a customer named by a word: "kund Anna", "customer: Anna", "personnummer 1234"
	customerWordRe = regexp.MustCompile(`(?i)\b(?:kund|personnummer)\b\s*[:=]?\s*[^\s:=]|\bcustomer:\s*\S`)
)

// allowedEmailDomains are addresses that are never a customer's.
var allowedEmailDomains = []string{"example.com", "example.org", "users.noreply.github.com"}

// Customer says why text looks like it holds customer data ("" when it
// does not). allow are e-mail addresses that are the user's own.
func Customer(b []byte, allow ...string) string {
	s := string(b)
	for _, m := range personnummerRe.FindAllStringSubmatch(s, -1) {
		mm, _ := strconv.Atoi(m[2])
		dd, _ := strconv.Atoi(m[3])
		if mm >= 1 && mm <= 12 && ((dd >= 1 && dd <= 31) || (dd >= 61 && dd <= 91)) {
			return "a personnummer"
		}
	}
	for _, m := range emailRe.FindAllStringSubmatch(s, -1) {
		if !allowedEmail(m[0], m[1], allow) {
			return "an e-mail address"
		}
	}
	for _, m := range phoneRe.FindAllString(s, -1) {
		if n := strings.Count(m, "") - 1 - strings.Count(m, " ") - strings.Count(m, "-") - strings.Count(m, "+"); n >= 9 {
			return "a phone number"
		}
	}
	if customerWordRe.MatchString(s) {
		return "a customer named"
	}
	return ""
}

func allowedEmail(addr, domain string, allow []string) bool {
	addr, domain = strings.ToLower(addr), strings.ToLower(domain)
	if strings.HasPrefix(addr, "noreply@") || strings.HasPrefix(addr, "no-reply@") || strings.Contains(addr, "+noreply@") {
		return true
	}
	for _, d := range allowedEmailDomains {
		if domain == d || strings.HasSuffix(domain, "."+d) {
			return true
		}
	}
	for _, a := range allow {
		if a != "" && strings.EqualFold(addr, strings.TrimSpace(a)) {
			return true
		}
	}
	return false
}
