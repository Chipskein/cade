package transcription

import "testing"

func TestWordErrors(t *testing.T) {
	for _, test := range []struct {
		reference, heard string
		errors, words    int
	}{
		{"o deploy é sexta", "O deploy é sexta.", 0, 4},
		{"o deploy é sexta", "o deploy é cesta", 1, 4},
		{"o deploy é sexta", "deploy é na sexta", 2, 4},
		{"o deploy é sexta", "", 4, 4},
		{"", "obrigado por assistir", 3, 0},
	} {
		if errors, words := WordErrors(test.reference, test.heard); errors != test.errors || words != test.words {
			t.Errorf("WordErrors(%q, %q) = %d, %d, expected %d, %d", test.reference, test.heard, errors, words, test.errors, test.words)
		}
	}
}
