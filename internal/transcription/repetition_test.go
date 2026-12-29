package transcription

import (
	"strings"
	"testing"
)

func TestWithoutLoops(t *testing.T) {
	cases := map[string]string{
		"o deploy é sexta":                                 "o deploy é sexta",
		"não não não, espera":                              "não não não, espera",
		"agora, o" + strings.Repeat(" que é", 40) + " fim": "agora, o que é fim",
		strings.Repeat("obrigado. ", 60):                   "obrigado.",
		"":                                                 "",
	}
	for text, want := range cases {
		if got := withoutLoops(text); got != want {
			t.Errorf("withoutLoops(%.40q) = %q, want %q", text, got, want)
		}
	}
}
