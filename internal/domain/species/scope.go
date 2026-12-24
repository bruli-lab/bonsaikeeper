package species

import "strings"

func Covers(scope, scientificName string) bool {
	words, name := strings.Fields(strings.ToLower(scope)), strings.Fields(strings.ToLower(scientificName))
	if len(words) == 0 || len(name) < len(words) {
		return false
	}
	for i, word := range words {
		if name[i] != word {
			return false
		}
	}
	return true
}
