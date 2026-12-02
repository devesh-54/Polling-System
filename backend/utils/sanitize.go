package utils

import (
	"strings"
	"unicode"
)

// StripControlAndTrim removes ASCII/Unicode control characters (keeping spaces) and trims whitespace.
func StripControlAndTrim(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsControl(r) {
			if r == '\n' || r == '\t' {
				b.WriteRune(' ')
			}
			continue
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}
