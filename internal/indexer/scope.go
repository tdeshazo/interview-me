package indexer

import (
	"strings"
	"unicode"
)

// isClearlyOutOfScope recognizes requests for general help that do not ask
// about the owner. Ambiguous questions are left to retrieval.
func isClearlyOutOfScope(query string) bool {
	normalized := strings.ToLower(strings.TrimSpace(query))
	if mentionsOwner(normalized) {
		return false
	}
	for _, prefix := range []string{
		"how do i ",
		"how can i ",
		"teach me ",
		"show me how to ",
		"write me ",
		"build me ",
		"create me ",
		"can you write ",
		"can you generate ",
	} {
		if strings.HasPrefix(normalized, prefix) {
			return true
		}
	}
	return false
}

func mentionsOwner(query string) bool {
	words := strings.FieldsFunc(query, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	for _, word := range words {
		switch word {
		case "travis", "deshazo", "your", "his":
			return true
		}
	}
	return false
}
