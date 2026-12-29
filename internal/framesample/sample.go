package framesample

import (
	"math"
	"time"

	"github.com/chipskein/cade/internal/llm"
)

// CandidateInterval is how often a picture is looked at.
const CandidateInterval = 10 * time.Second

// Shot is a picture chosen, and when it is shown.
type Shot struct {
	At      time.Duration
	Picture llm.RGBImage
}

// Budget is how many pictures of a video are described.
type Budget struct {
	PerMinute   int
	MaxPerVideo int
}

// For is the budget of a video this long, at least one picture.
//
//	framesample.Budget{PerMinute: 2, MaxPerVideo: 60}.For(90 * time.Second) // 3
func (b Budget) For(length time.Duration) int {
	return max(min(int(math.Ceil(length.Minutes()*float64(b.PerMinute))), b.MaxPerVideo), 1)
}

// Sampler keeps the pictures of a video that show something new, up to a
// budget. It never holds more than that, since a long video has a thousand
// candidates.
type Sampler struct {
	budget int
	kept   []candidate
}

type candidate struct {
	shot Shot
	grid grid
	// change is the difference from the picture kept before it.
	change float64
}

// NewSampler keeps up to budget pictures.
//
//	sampler := framesample.NewSampler(budget.For(video.Duration()))
func NewSampler(budget int) *Sampler {
	return &Sampler{budget: max(budget, 1)}
}

// Add takes the next picture, in order. One like the last kept is dropped, and
// so is, over the budget, the one that differs least from the one before it.
func (s *Sampler) Add(shot Shot) {
	added := candidate{shot: shot, grid: gridOf(shot.Picture), change: 1}
	if len(s.kept) > 0 {
		added.change = added.grid.difference(&s.kept[len(s.kept)-1].grid)
	}
	if added.change < sameShare {
		return
	}
	s.kept = append(s.kept, added)
	if len(s.kept) > s.budget {
		s.dropLeastNew()
	}
}

func (s *Sampler) dropLeastNew() {
	// The first picture always stays: nothing comes before it.
	least := 1
	for i := range s.kept {
		if i > 0 && s.kept[i].change < s.kept[least].change {
			least = i
		}
	}
	s.kept = append(s.kept[:least], s.kept[least+1:]...)
	if least < len(s.kept) {
		s.kept[least].change = s.kept[least].grid.difference(&s.kept[least-1].grid)
	}
}

// Shots are the pictures kept, in order.
func (s *Sampler) Shots() []Shot {
	shots := make([]Shot, len(s.kept))
	for i, one := range s.kept {
		shots[i] = one.shot
	}
	return shots
}
