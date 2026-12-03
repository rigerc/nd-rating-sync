//go:build !tinygo

package media

import (
	"fmt"
	"math/big"
	"strconv"
	"testing"

	"github.com/bogem/id3v2/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// halfCases lists each half star ½ … 4½ with what up and down make of it.
var halfCases = []struct {
	popm          byte
	percent, fmps string
	up, down      int
}{
	{13, "10", "0.1", 1, 1},
	{54, "30", "0.3", 2, 1},
	{118, "50", "0.5", 3, 2},
	{186, "70", "0.7", 4, 3},
	{242, "90", "0.9", 5, 4},
}

func TestRounding_HalfStarsInEveryScale(t *testing.T) {
	for _, h := range halfCases {
		parsers := map[string]func(Rounding) (int, bool, error){
			"MusicBee POPM": func(r Rounding) (int, bool, error) {
				return ratingFromID3v2(makeTagWithPOPM(t, "MusicBee", h.popm), "", []string{"MusicBee"}, r)
			},
			"MediaMonkey POPM": func(r Rounding) (int, bool, error) {
				return ratingFromID3v2(makeTagWithPOPM(t, "no@email", h.popm), "", []string{"MediaMonkey"}, r)
			},
			"ID3 FMPS": func(r Rounding) (int, bool, error) {
				return ratingFromID3v2(realID3v2(t, h.fmps), "", []string{"FMPS"}, r)
			},
			"Vorbis MusicBee": func(r Rounding) (int, bool, error) {
				return ratingFromFLAC(makeFLAC(t, "RATING="+h.percent), "", []string{"MusicBee"}, r)
			},
			"Vorbis MediaMonkey": func(r Rounding) (int, bool, error) {
				return ratingFromFLAC(makeFLAC(t, "RATING="+h.percent), "", []string{"MediaMonkey"}, r)
			},
			"Vorbis FMPS": func(r Rounding) (int, bool, error) {
				return ratingFromFLAC(makeFLAC(t, "FMPS_RATING="+h.fmps), "", []string{"FMPS"}, r)
			},
			"MP4 MusicBee": func(r Rounding) (int, bool, error) {
				return ratingFromM4A(buildM4A(map[string]string{"RATE": h.percent}), "", []string{"MusicBee"}, r)
			},
			"MP4 MediaMonkey": func(r Rounding) (int, bool, error) {
				return ratingFromM4A(buildM4A(map[string]string{"RATE": h.percent}), "", []string{"MediaMonkey"}, r)
			},
			"WMA FMPS": func(r Rounding) (int, bool, error) {
				return ratingFromWMA(buildWMA(t, []wmaDescriptor{{"FMPS_Rating", asfTypeUnicode, encodeUTF16LE(h.fmps)}}), "", []string{"FMPS"}, r)
			},
		}
		for name, parse := range parsers {
			t.Run(fmt.Sprintf("%s %s", name, h.percent), func(t *testing.T) {
				for mode, want := range map[Rounding]int{RoundUp: h.up, RoundDown: h.down} {
					stars, found, err := parse(mode)
					require.NoError(t, err, mode)
					assert.True(t, found, mode)
					assert.Equal(t, want, stars, mode)
				}
				_, found, err := parse(RoundSkip)
				assert.ErrorIs(t, err, ErrNotWholeStar)
				assert.False(t, found)
			})
		}
	}
}

func TestRounding_KeepsTagOrderPriority(t *testing.T) {
	data := makeFLAC(t, "FMPS_RATING=0.7", "RATING=40")
	order := []string{"FMPS", "MusicBee"}

	stars, _, err := ratingFromFLAC(data, "", order, RoundUp)
	require.NoError(t, err)
	assert.Equal(t, 4, stars, "the rounded half star of the first source wins")

	stars, _, err = ratingFromFLAC(data, "", order)
	require.NoError(t, err)
	assert.Equal(t, 2, stars, "skipping passes over it, as before")
}

func TestRounding_MediaMonkeyOwnFieldBeatsFMPS(t *testing.T) {
	order := []string{"MediaMonkey"}

	stars, _, err := ratingFromFLAC(makeFLAC(t, "FMPS_RATING=0.9", "RATING=30"), "", order, RoundDown)
	require.NoError(t, err)
	assert.Equal(t, 1, stars, "own half star replaces the fallback's")

	stars, _, err = ratingFromFLAC(makeFLAC(t, "FMPS_RATING=0.9", "RATING=40"), "", order, RoundDown)
	require.NoError(t, err)
	assert.Equal(t, 2, stars, "own whole star replaces the fallback's half")

	_, _, err = ratingFromFLAC(makeFLAC(t, "FMPS_RATING=0.9", "RATING=37"), "", order, RoundUp)
	assert.ErrorIs(t, err, ErrNotWholeStar, "own out-of-scale value replaces the fallback's half")
}

func TestRounding_OtherValuesStayUnusable(t *testing.T) {
	for _, tag := range []string{"RATING=7", "RATING=15", "RATING=110", "FMPS_RATING=0.25", "FMPS_RATING=0.001"} {
		_, _, err := ratingFromFLAC(makeFLAC(t, tag), "", []string{"MusicBee", "FMPS"}, RoundUp)
		assert.ErrorIs(t, err, ErrNotWholeStar, tag)
	}
	for n := 0; n <= 255; n++ {
		if _, ok := popmHalfStar(byte(n)); ok {
			assert.Zero(t, popmMusicBeeToStars(byte(n)), strconv.Itoa(n))
		}
	}
}

func TestRounding_ParseRating(t *testing.T) {
	stars, found, err := ParseRating("flac", makeFLAC(t, "RATING=70"), "", []string{"MusicBee"}, RoundDown)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, 3, stars)
}

func TestRounding_Apply(t *testing.T) {
	for lower, want := range map[int][2]int{0: {1, 1}, 1: {2, 1}, 2: {3, 2}, 3: {4, 3}, 4: {5, 4}} {
		assert.Equal(t, want[0], RoundUp.apply(lower), "up %d½", lower)
		assert.Equal(t, want[1], RoundDown.apply(lower), "down %d½", lower)
	}
	assert.Equal(t, "skip", RoundSkip.String())
	assert.Equal(t, "up", RoundUp.String())
	assert.Equal(t, "down", RoundDown.String())
}

// Values outside a scale stay unusable in every container, whatever the mode.
func TestRounding_OutOfRangeStaysUnusableEverywhere(t *testing.T) {
	cases := map[string]func(Rounding) (int, bool, error){
		"MusicBee POPM 100": func(r Rounding) (int, bool, error) {
			return ratingFromID3v2(makeTagWithPOPM(t, "MusicBee", 100), "", []string{"MusicBee"}, r)
		},
		"MediaMonkey POPM 100": func(r Rounding) (int, bool, error) {
			return ratingFromID3v2(makeTagWithPOPM(t, "no@email", 100), "", []string{"MediaMonkey"}, r)
		},
		"ID3 foobar2000 RATING=7": func(r Rounding) (int, bool, error) {
			return ratingFromID3v2(makeTagWithTXXX(t, "RATING", "7"), "", []string{"foobar2000"}, r)
		},
		"ID3 FMPS 0.65": func(r Rounding) (int, bool, error) {
			return ratingFromID3v2(realID3v2(t, "0.65"), "", []string{"FMPS"}, r)
		},
		"Vorbis RATING=65": func(r Rounding) (int, bool, error) {
			return ratingFromFLAC(makeFLAC(t, "RATING=65"), "", []string{"MusicBee", "MediaMonkey"}, r)
		},
		"MP4 RATE 65": func(r Rounding) (int, bool, error) {
			return ratingFromM4A(buildM4A(map[string]string{"RATE": "65"}), "", []string{"MusicBee", "MediaMonkey"}, r)
		},
		"WMA SharedUserRating 150": func(r Rounding) (int, bool, error) {
			return ratingFromWMA(buildWMA(t, []wmaDescriptor{{"WM/SharedUserRating", asfTypeDWORD, wmaDWordValue(150)}}), "", []string{"WMP", "MusicBee"}, r)
		},
	}
	for name, parse := range cases {
		for _, mode := range []Rounding{RoundSkip, RoundUp, RoundDown} {
			stars, found, err := parse(mode)
			assert.ErrorIs(t, err, ErrNotWholeStar, "%s %s", name, mode)
			assert.False(t, found, "%s %s", name, mode)
			assert.Zero(t, stars, "%s %s", name, mode)
		}
	}
}

func TestRounding_HalfStarOfUnlistedSourceIsIgnored(t *testing.T) {
	stars, found, err := ratingFromFLAC(makeFLAC(t, "FMPS_RATING=0.7"), "", []string{"MusicBee"}, RoundUp)
	require.NoError(t, err)
	assert.False(t, found)
	assert.Zero(t, stars)
}

// An earlier half star beats a later whole star in ID3 too (POPM and TXXX).
func TestRounding_ID3PriorityAcrossFrames(t *testing.T) {
	data := makeTagWithTXXXAndPOPM(t,
		id3v2.UserDefinedTextFrame{Encoding: id3v2.EncodingUTF8, Description: "FMPS_Rating", Value: "0.8"},
		id3v2.PopularimeterFrame{Email: "MusicBee", Rating: 118, Counter: big.NewInt(0)})
	order := []string{"MusicBee", "FMPS"}

	stars, _, err := ratingFromID3v2(data, "", order, RoundUp)
	require.NoError(t, err)
	assert.Equal(t, 3, stars, "MusicBee 2½ rounded up comes first")

	stars, _, err = ratingFromID3v2(data, "", order)
	require.NoError(t, err)
	assert.Equal(t, 4, stars, "skip passes over the half star to FMPS")
}

// A Vorbis RATING of 1–5 is foobar2000's scale, so MediaMonkey keeps the
// FMPS_RATING fallback, which is then rounded.
func TestRounding_FoobarScaleRatingLeavesFMPSFallback(t *testing.T) {
	stars, found, err := ratingFromFLAC(makeFLAC(t, "RATING=3", "FMPS_RATING=0.7"), "", []string{"MediaMonkey"}, RoundUp)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, 4, stars)
}

// MediaMonkey's own POPM half star overrides an FMPS whole star in ID3.
func TestRounding_MediaMonkeyOwnPOPMBeatsFMPS(t *testing.T) {
	data := makeTagWithTXXXAndPOPM(t,
		id3v2.UserDefinedTextFrame{Encoding: id3v2.EncodingUTF8, Description: "FMPS_Rating", Value: "1.0"},
		id3v2.PopularimeterFrame{Email: "no@email", Rating: 54, Counter: big.NewInt(0)})

	stars, _, err := ratingFromID3v2(data, "", []string{"MediaMonkey"}, RoundDown)
	require.NoError(t, err)
	assert.Equal(t, 1, stars)

	_, _, err = ratingFromID3v2(data, "", []string{"MediaMonkey"})
	assert.ErrorIs(t, err, ErrNotWholeStar)
}
