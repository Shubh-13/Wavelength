// Package score turns a guess on the Wavelength dial into points.
// Angles are normalized to [0,1]. Distance is absolute in that space and is
// not wrapped around the ends of the dial.
package score

import "math"

const (
	// Band boundaries. A distance that lands on a boundary awards the higher score.
	BandFour  = 0.04
	BandThree = 0.10
	BandTwo   = 0.18

	PointsFour  = 4
	PointsThree = 3
	PointsTwo   = 2
	PointsMiss  = 0
)

// Score returns the points for guess relative to target.
func Score(guess, target float64) int {
	d := math.Abs(guess - target)
	switch {
	case d <= BandFour:
		return PointsFour
	case d <= BandThree:
		return PointsThree
	case d <= BandTwo:
		return PointsTwo
	default:
		return PointsMiss
	}
}
