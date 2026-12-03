package media

import (
	"math"
	"strconv"
	"strings"
)

// Rounding says what to do with a half-star rating, which Navidrome cannot
// store. The zero value leaves such a file alone.
type Rounding int

const (
	RoundSkip Rounding = iota // do not rate the song (see ErrNotWholeStar)
	RoundUp                   // 3½ stars → 4
	RoundDown                 // 3½ stars → 3; ½ star → 1, never unrated
)

// String returns the config value of r.
func (r Rounding) String() string {
	switch r {
	case RoundUp:
		return "up"
	case RoundDown:
		return "down"
	default:
		return "skip"
	}
}

// apply turns the half star lower+½ into whole stars. It must not be called
// with RoundSkip.
func (r Rounding) apply(lower int) int {
	if r == RoundUp {
		return lower + 1
	}
	return max(lower, 1)
}

// roundingOf returns the optional rounding argument of a parser.
func roundingOf(round []Rounding) Rounding {
	if len(round) == 0 {
		return RoundSkip
	}
	return round[0]
}

// The functions below recognise the half-star values of the scales that have
// them. Each returns the whole stars below the half (0 for ½ … 4 for 4½).

// popmHalfStarValues are the half-star POPM bytes MusicBee and MediaMonkey
// write (see popmWholeStarValues).
var popmHalfStarValues = map[byte]int{13: 0, 54: 1, 118: 2, 186: 3, 242: 4}

func popmHalfStar(b byte) (int, bool) {
	lower, ok := popmHalfStarValues[b]
	return lower, ok
}

// percentHalfStar reads the 0–100 scale of MusicBee and MediaMonkey, where
// 10, 30 … 90 are half stars.
func percentHalfStar(s string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 || n > musicBee5Star || n%20 != 10 {
		return 0, false
	}
	return n / 20, true
}

// fmpsHalfStar reads an FMPS_Rating on a 0.1, 0.3 … 0.9 step, with the same
// tolerance fmpsToStars allows around whole stars.
func fmpsHalfStar(s string) (int, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(f) || f <= 0 || f >= 1 {
		return 0, false
	}
	scaled := f * 5
	lower := math.Floor(scaled)
	if math.Abs(scaled-lower-0.5) > fmpsWholeStarTolerance {
		return 0, false
	}
	return int(lower), true
}
