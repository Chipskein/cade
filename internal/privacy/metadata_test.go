package privacy

import (
	"testing"

	"github.com/chipskein/cade/internal/event"
)

func TestEventKeepsProseWithAQuestionAsWritten(t *testing.T) {
	prose := []string{
		"Bom dia? tudo certo",
		"Quanto custou? 50% do preço & frete",
		"Vazou a senha? #incidente em produção",
		"É o código?code",
		"C:\\notas\\o que é? rascunho.txt",
	}
	for _, text := range prose {
		image := event.Image{Status: event.CaptionDescribed, Description: text, VisibleText: text}
		page := event.PDFPageImage{Number: 1, Image: event.Image{SHA256: "p1", Description: text, VisibleText: text}}
		masked := Event(event.Event{Source: event.SourceFile, Metadata: image.Metadata()}, true).Image()
		scanned := Event(event.Event{Source: event.SourceFile, Metadata: event.PDFPageImagesMetadata([]event.PDFPageImage{page})}, true).PDFPageImages()[0].Image
		for _, got := range []string{masked.Description, masked.VisibleText, scanned.Description, scanned.VisibleText} {
			if got != text {
				t.Errorf("Event() changed %q to %q", text, got)
			}
		}
	}
}

func TestMetadataValueMasksTheSecretsOfAddresses(t *testing.T) {
	masked := map[string]string{
		"https://example.com/a b":                        "https://example.com/a b",
		"https://example.com/é?token=abc&topic=go":       "https://example.com/%C3%A9?topic=go",
		"example.com/cb?token=abc":                       "example.com/cb",
		"example.com/cb?token=abc&topic=go&code=1":       "example.com/cb?topic=go",
		"Abra example.com/cb?token=abc agora? sim":       "Abra example.com/cb agora? sim",
		"Quem viu? https://example.com/cb?x=1&token=abc": "Quem viu? https://example.com/cb?x=1",
		"example.com/cb?x=1 &token=abc?d":                "example.com/cb?x=1 ",
		"R&D?token=abc":                                  "R&D",
		"cb?%74oken=abc&X-Amz-Signature=abc":             "cb",
		"linha\nexample.com/cb?API_KEY=abc#topo":         "linha\nexample.com/cb#topo",
		"Certo? ghp_abcdefghijklmnopqrstuvwxyz123456 aí": "Certo? [redacted:github-token] aí",
	}
	for value, want := range masked {
		if got := MetadataValue(value); got != want {
			t.Errorf("MetadataValue(%q) = %q, want %q", value, got, want)
		}
	}
}
