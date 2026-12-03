//go:build !tinygo

package scanner

import (
	"fmt"
	"testing"
	"time"

	"github.com/e1025735/nd-rating-sync/internal/media"
	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestPairFingerprint_HalfStarRounding(t *testing.T) {
	u := UserConfig{Username: "a", RatingTagOrder: DefaultTagOrder, SkipAlreadyRated: true}
	up, down := u, u
	up.HalfStarRounding = media.RoundUp
	down.HalfStarRounding = media.RoundDown
	assert.NotEqual(t, pairFingerprint(u), pairFingerprint(up), "turning rounding on re-reads the pair once")
	assert.NotEqual(t, pairFingerprint(up), pairFingerprint(down), "switching up ↔ down re-reads the pair once")
}

// A 3½-star file is written rounded with up or down and left alone with skip,
// whose clear setting must not touch it either.
func TestProcessSong_HalfStarRounding(t *testing.T) {
	cases := []struct {
		mode media.Rounding
		want int // 0 = nothing written
	}{
		{media.RoundUp, 4},
		{media.RoundDown, 3},
		{media.RoundSkip, 0},
	}
	for _, tc := range cases {
		t.Run(tc.mode.String(), func(t *testing.T) {
			resetSubsonicMock(t)
			file := songFile{path: writeFMPSFileAt(t, t.TempDir(), "song.mp3", "0.7"), found: true}
			if tc.want > 0 {
				host.SubsonicAPIMock.On("Call", fmt.Sprintf("setRating?id=song-1&rating=%d&u=alice", tc.want)).
					Return(`{"subsonic-response":{"status":"ok"}}`, nil)
			}

			tally := &syncTally{}
			processSong(
				UserConfig{Username: "alice", ClearRatingIfUntagged: true, RatingTagOrder: []string{"FMPS"}, HalfStarRounding: tc.mode},
				PluginConfig{},
				subsonicSong{ID: "song-1", Title: "Three and a half", Suffix: "mp3", UserRating: 1},
				time.Time{}, file, false, tally,
			)

			if tc.want > 0 {
				assert.Equal(t, 1, tally.rated)
				host.SubsonicAPIMock.AssertExpectations(t)
				return
			}
			assert.Equal(t, 1, tally.skippedNotWholeStar)
			assert.Zero(t, tally.cleared)
			host.SubsonicAPIMock.AssertNotCalled(t, "Call", mock.Anything)
		})
	}
}

func TestProcessSong_HalfStarRoundingDryRun(t *testing.T) {
	resetSubsonicMock(t)
	file := songFile{path: writeFMPSFileAt(t, t.TempDir(), "song.mp3", "0.1"), found: true}

	tally := &syncTally{}
	processSong(
		UserConfig{Username: "alice", RatingTagOrder: []string{"FMPS"}, HalfStarRounding: media.RoundDown},
		PluginConfig{DryRun: true},
		subsonicSong{ID: "song-2", Title: "Half", Suffix: "mp3"},
		time.Time{}, file, false, tally,
	)

	assert.Equal(t, 1, tally.wouldRate, "½ star rounded down is 1 star, not a clear")
	assert.Zero(t, tally.wouldClear)
	host.SubsonicAPIMock.AssertNotCalled(t, "Call", mock.Anything)
}
