package caller

import (
	"strings"
	"unicode"
)

// PersonRole is the person's role value in messages (From/To), as maren writes it.
// maren writes "captain" and still reads legacyRole from older messages.
const PersonRole = "captain"

// legacyRole is the role value older messages carry for the person (read, never written).
const legacyRole = "erik"

// IsPerson says if s names the person's role in a message: PersonRole or legacyRole, any case.
func IsPerson(s string) bool {
	return strings.EqualFold(s, PersonRole) || strings.EqualFold(s, legacyRole)
}

// PersonRef is how prose names the person (the harbor's [vessel] person): a role noun (lower
// case, "captain") takes "the", a name ("Ada") stands alone.
func PersonRef(name string) string {
	if r := []rune(name); len(r) > 0 && unicode.IsLower(r[0]) {
		return "the " + name
	}
	return name
}
