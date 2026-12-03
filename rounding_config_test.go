package main

import (
	"testing"

	"github.com/e1025735/nd-rating-sync/internal/media"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadConfig_HalfStarRounding(t *testing.T) {
	cases := []struct {
		name, admin, user string
		want              media.Rounding
	}{
		{"unset skips", "", "", media.RoundSkip},
		{"inherit without admin default", "inherit", "inherit", media.RoundSkip},
		{"admin default applies", "up", "inherit", media.RoundUp},
		{"user overrides admin", "up", "down", media.RoundDown},
		{"user skip overrides admin", "down", "skip", media.RoundSkip},
		{"invalid user value inherits", "down", "sideways", media.RoundDown},
		{"invalid admin value is unset", "sideways", "inherit", media.RoundSkip},
		{"invalid admin value, user set", "sideways", "up", media.RoundUp},
		{"case and whitespace accepted", " Down ", "  UP ", media.RoundUp},
		{"admin case and whitespace accepted", " DOWN ", "", media.RoundDown},
		{"user empty inherits", "up", "", media.RoundUp},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := loadConfigFrom(mapGetter(map[string]string{
				"default_half_star_rounding": tc.admin,
				"libraries":                  `[{"libraryId":"1","users":[{"username":"a","half_star_rounding":"` + tc.user + `"}]}]`,
			}))
			require.Len(t, cfg.Libraries, 1)
			assert.Equal(t, tc.want, cfg.Libraries[0].Users[0].HalfStarRounding)
		})
	}
}

func TestLoadConfig_HalfStarRoundingMissingKeys(t *testing.T) {
	cfg := loadConfigFrom(mapGetter(map[string]string{
		"libraries": `[{"libraryId":"1","users":[{"username":"a"}]}]`,
	}))
	require.Len(t, cfg.Libraries, 1)
	assert.Nil(t, cfg.DefaultHalfStarRounding)
	assert.Equal(t, media.RoundSkip, cfg.Libraries[0].Users[0].HalfStarRounding)
}
