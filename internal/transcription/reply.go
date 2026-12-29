package transcription

import (
	"strings"

	"github.com/chipskein/cade/internal/chunking"
)

// Qwen3-ASR replies "language Portuguese<asr_text>o que foi dito", and
// "language None<asr_text>" when nobody speaks.
const (
	languageMark = "language "
	textMark     = "<asr_text>"
)

// spokenText is what was said, without the model's marks. A reply cut before
// its text has none.
func spokenText(reply string) string {
	_, text, marked := strings.Cut(reply, textMark)
	if !marked && strings.HasPrefix(strings.TrimSpace(reply), languageMark) {
		return ""
	}
	if !marked {
		text = reply
	}
	return strings.TrimSpace(strings.ReplaceAll(text, chunking.PageSeparator, " "))
}
