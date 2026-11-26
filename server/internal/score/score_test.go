package score

import (
	"math"
	"testing"
)

func TestScoreBoundaries(t *testing.T) {
	const target = 0.0
	tests := []struct {
		name  string
		guess float64
		want  int
	}{
		{"just inside 4", math.Nextafter(BandFour, 0), PointsFour},
		{"exactly 0.04", BandFour, PointsFour},
		{"just outside 0.04", math.Nextafter(BandFour, 1), PointsThree},
		{"exactly 0.10", BandThree, PointsThree},
		{"exactly 0.18", BandTwo, PointsTwo},
		{"just outside 0.18", math.Nextafter(BandTwo, 1), PointsMiss},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Score(tc.guess, target)
			if got != tc.want {
				t.Fatalf("Score(%v, %v) = %d, want %d", tc.guess, target, got, tc.want)
			}
		})
	}
}

func TestScoreIsNotWrapped(t *testing.T) {
	if got := Score(0, 1); got != PointsMiss {
		t.Fatalf("Score(0, 1) = %d, want %d", got, PointsMiss)
	}
}
