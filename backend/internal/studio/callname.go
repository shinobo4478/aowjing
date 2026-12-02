package studio

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxCallNameRunes is the longest call name a cast member may have.
const MaxCallNameRunes = 60

// A call name is the words the ENGLISH prompts use for one cast member ("the older sister", "the
// street vendor"). Two characters of the same kind need different ones, or the picture and clip
// models cannot tell which of them a sentence is about. Empty means the role's own words (see
// RolePhrase). It is English because the picture and video models receive English only.

// CallNameProblem says what is wrong with a call name (already trimmed), or "" when it is fine.
func CallNameProblem(s string) string {
	if s == "" {
		return ""
	}
	if utf8.RuneCountInString(s) > MaxCallNameRunes {
		return "The call name must be 60 characters or fewer."
	}
	for _, r := range s {
		if unicode.Is(unicode.Thai, r) {
			return "Write the call name in English: the picture and video models receive English only."
		}
		if r == '"' || r == '\\' || unicode.IsControl(r) {
			return "The call name may not hold quotation marks or line breaks."
		}
	}
	return ""
}

// SameCallName reports whether two call names are the same words (case and the spaces at the ends do
// not count). Two empty names are never "the same": most members have none.
func SameCallName(a, b string) bool {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	return a != "" && strings.EqualFold(a, b)
}
