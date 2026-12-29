package transcription

import (
	"slices"
	"strings"
)

// A model that loses its way repeats a few words until the token limit ("que é
// que é que é…"). Nobody says the same thing this many times in 30 s.
const (
	longestLoop = 10
	loopRepeats = 8
)

// withoutLoops keeps one copy of a run of words repeated loopRepeats times or
// more.
func withoutLoops(text string) string {
	words := strings.Fields(text)
	kept := make([]string, 0, len(words))
	for start := 0; start < len(words); {
		size, end := loopAt(words, start)
		kept = append(kept, words[start:start+size]...)
		start = end
	}
	return strings.Join(kept, " ")
}

// loopAt is the size of the unit that loops from start and where the loop
// ends; one word when nothing loops there.
func loopAt(words []string, start int) (size, end int) {
	for size := 1; size <= longestLoop && start+size*loopRepeats <= len(words); size++ {
		unit, end := words[start:start+size], start+size
		for end+size <= len(words) && slices.Equal(words[end:end+size], unit) {
			end += size
		}
		if end-start >= size*loopRepeats {
			return size, end
		}
	}
	return 1, start + 1
}
