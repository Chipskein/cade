package storage

import (
	"slices"
	"testing"
)

func TestAppearingPersonWordsKeepAShortNameButNotConnectors(t *testing.T) {
	cases := map[string][]string{"João da Silva": {"joao", "silva"}, "Zé": {"ze"}, "?!": nil}
	for name, want := range cases {
		if got := AppearingPersonWords(name); !slices.Equal(got, want) {
			t.Errorf("%q: words %v, expected %v", name, got, want)
		}
	}
}
