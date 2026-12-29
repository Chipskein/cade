// Package framesample chooses which pictures of a video are worth describing
// (#60): each costs seconds of the vision model, and most repeat the one before.
package framesample

import "github.com/chipskein/cade/internal/llm"

// A picture is compared by the average brightness of the cells of a grid, which
// evens out compression and camera noise. The share of cells that changed is
// told apart from how much they did: a slide in the same colors changes a lot
// of cells a little, a cursor changes one.
const (
	gridColumns = 64
	gridRows    = 36
	gridCells   = gridColumns * gridRows
	// cellChange is how much a cell's brightness, from 0 to 255, must move.
	cellChange = 6
	// sameShare: under it the picture repeats the last one. A cursor or a clock
	// changes under 0.5% of the cells, a line of text about 1%, and another
	// slide or window over 5% (difference_test.go).
	sameShare = 0.02
)

const rgbBytes = 3

// grid is a picture's brightness, cell by cell.
type grid [gridCells]float32

func gridOf(picture llm.RGBImage) grid {
	var sums, counts grid
	for y := range picture.Height {
		row := y * gridRows / picture.Height * gridColumns
		for x := range picture.Width {
			cell, at := row+x*gridColumns/picture.Width, (y*picture.Width+x)*rgbBytes
			// Green weighs twice, close to how bright each color looks.
			sums[cell] += float32(int(picture.Pixels[at])+2*int(picture.Pixels[at+1])+int(picture.Pixels[at+2])) / 4
			counts[cell]++
		}
	}
	for cell := range sums {
		sums[cell] /= max(counts[cell], 1)
	}
	return sums
}

// difference is the share of cells that changed, from 0 to 1.
func (g *grid) difference(other *grid) float64 {
	changed := 0
	for cell := range g {
		if moved := g[cell] - other[cell]; moved > cellChange || moved < -cellChange {
			changed++
		}
	}
	return float64(changed) / gridCells
}
