package framesample

import (
	"testing"
	"time"

	"github.com/chipskein/cade/internal/llm"
)

func at(seconds int, picture llm.RGBImage) Shot {
	return Shot{At: time.Duration(seconds) * time.Second, Picture: picture}
}

func instants(sampler *Sampler) []int {
	var seconds []int
	for _, shot := range sampler.Shots() {
		seconds = append(seconds, int(shot.At.Seconds()))
	}
	return seconds
}

func sameInstants(got []int, want ...int) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestAStillScreenIsKeptOnce(t *testing.T) {
	sampler := NewSampler(10)
	for i := range 5 {
		sampler.Add(at(i*10, terminal(10)))
	}
	sampler.Add(at(50, blankScreen(200)))
	if got := instants(sampler); !sameInstants(got, 0, 50) {
		t.Errorf("kept %v, want 0 and 50", got)
	}
}

// Compared with the last one kept, a line at a time still adds up.
func TestSlowTypingIsSeen(t *testing.T) {
	sampler := NewSampler(10)
	for i := range 12 {
		sampler.Add(at(i*10, terminal(5+i)))
	}
	if got := len(sampler.Shots()); got < 3 || got > 7 {
		t.Errorf("kept %d of 12 lines typed one by one, want 3 to 7", got)
	}
}

func TestOverTheBudgetTheLeastNewGoes(t *testing.T) {
	sampler := NewSampler(3)
	for i, picture := range []llm.RGBImage{blankScreen(20), blankScreen(240), typed(blankScreen(240), 0, 5, 1), blankScreen(20), blankScreen(130)} {
		sampler.Add(at(i*10, picture))
	}
	if got := instants(sampler); len(got) != 3 || got[0] != 0 || got[2] != 40 {
		t.Errorf("kept %v, want three, with the first and the last", got)
	}
	for _, second := range instants(sampler) {
		if second == 20 {
			t.Error("kept the few lines added at 20 s instead of a whole change")
		}
	}
	single := NewSampler(1)
	single.Add(at(0, blankScreen(0)))
	single.Add(at(10, blankScreen(255)))
	if got := instants(single); !sameInstants(got, 0) {
		t.Errorf("budget of one kept %v", got)
	}
}

func TestBudgetForALength(t *testing.T) {
	budget := Budget{PerMinute: 2, MaxPerVideo: 60}
	for length, want := range map[time.Duration]int{0: 1, 20 * time.Second: 1, 90 * time.Second: 3, 30 * time.Minute: 60, 3 * time.Hour: 60} {
		if got := budget.For(length); got != want {
			t.Errorf("For(%v) = %d, want %d", length, got, want)
		}
	}
}
