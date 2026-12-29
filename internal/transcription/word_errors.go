package transcription

import (
	"strings"
	"unicode"
)

// WordErrors compares heard with reference word by word, ignoring case and
// punctuation: errors is how many words must be changed, added or removed,
// and words how many the reference has. Their ratio is the word error rate.
//
//	errors, words := transcription.WordErrors("o deploy é sexta", "O deploy é cesta.") // 1, 4
func WordErrors(reference, heard string) (errors, words int) {
	want, got := wordsOf(reference), wordsOf(heard)
	// previous[j] is the cost of turning the reference so far into got[:j].
	previous := make([]int, len(got)+1)
	for column := range previous {
		previous[column] = column
	}
	for row, word := range want {
		current := make([]int, len(got)+1)
		current[0] = row + 1
		for column, candidate := range got {
			replaced := previous[column]
			if word != candidate {
				replaced++
			}
			current[column+1] = min(replaced, previous[column+1]+1, current[column]+1)
		}
		previous = current
	}
	return previous[len(got)], len(want)
}

func wordsOf(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	})
}
