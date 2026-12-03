package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/e1025735/nd-rating-sync/internal/logging"
	"github.com/e1025735/nd-rating-sync/internal/media"
	scanner "github.com/e1025735/nd-rating-sync/internal/scanner"
)

// The resolved config types are the scanner's own, so the config hash and
// the sync engine always see exactly what loadConfig produced.
type (
	userConfig    = scanner.UserConfig
	libraryConfig = scanner.LibraryConfig
	pluginConfig  = scanner.PluginConfig
)

type jsonUserConfig struct {
	Username              string   `json:"username"`
	SkipAlreadyRated      string   `json:"skip_already_rated"`
	ClearRatingIfUntagged string   `json:"clear_rating_if_untagged"`
	RatingTagOrder        []string `json:"ratingTagOrder"`
	HalfStarRounding      string   `json:"half_star_rounding"`
}

type jsonLibraryConfig struct {
	LibraryID   string           `json:"libraryId"`
	LibraryName string           `json:"libraryName"`
	Users       []jsonUserConfig `json:"users"`
}

// parseTristateConfig parses a PDK string value into a tristate bool pointer.
// "true"/"1"/"yes"/"on" → &true; "false"/"0"/"no"/"off" → &false; anything else → nil (not set).
func parseTristateConfig(v string) *bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "1", "yes", "on":
		b := true
		return &b
	case "false", "0", "no", "off":
		b := false
		return &b
	default:
		return nil
	}
}

// resolveTristate returns the first non-nil value in: user → admin → plugin hardcoded fallback.
func resolveTristate(user, admin *bool, fallback bool) bool {
	if user != nil {
		return *user
	}
	if admin != nil {
		return *admin
	}
	return fallback
}

// parseRoundingConfig parses a half-star rounding value. "skip"/"up"/"down"
// set it; "inherit", empty and unknown values → nil (not set). An unknown
// value is logged with where(), which names the setting; it is called only
// then, so valid configs do not pay for the label on every callback.
func parseRoundingConfig(v string, where func() string) *media.Rounding {
	var r media.Rounding
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "skip":
		r = media.RoundSkip
	case "up":
		r = media.RoundUp
	case "down":
		r = media.RoundDown
	case "", "inherit":
		return nil
	default:
		logging.Warn(fmt.Sprintf("nd-rating-sync: invalid %s=%q – expected inherit, skip, up or down; treating it as inherit", where(), v))
		return nil
	}
	return &r
}

// resolveRounding returns the first set value in: user → admin → skip.
func resolveRounding(user, admin *media.Rounding) media.Rounding {
	if user != nil {
		return *user
	}
	if admin != nil {
		return *admin
	}
	return media.RoundSkip
}

// configGetter abstracts how a single config key is fetched. Production passes
// the real PDK getConfig; tests pass a closure over a local map.
type configGetter func(key string) (string, bool)

// loadConfig reads from the real PDK config store. It is the production entry
// point; tests should call loadConfigFrom directly with their own getter.
func loadConfig() pluginConfig { return loadConfigFrom(getConfig) }

func loadConfigFrom(get configGetter) pluginConfig {
	cfg := pluginConfig{
		SyncSchedule:    "0 * * * *",
		IncrementalSync: true,
	}

	if v, ok := get("sync_schedule"); ok {
		if s := strings.TrimSpace(v); s != "" {
			cfg.SyncSchedule = s
		}
	}
	if v, ok := get("incremental_sync"); ok {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "false", "0", "no", "off":
			cfg.IncrementalSync = false
		case "true", "1", "yes", "on", "":
			// keep default true (or explicit true)
		default:
			logging.Warn(fmt.Sprintf(
				"nd-rating-sync: invalid incremental_sync=%q – keeping default %v", v, cfg.IncrementalSync))
		}
	}
	if v, ok := get("dry_run"); ok {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true", "1", "yes", "on":
			cfg.DryRun = true
		}
	}
	if v, ok := get("default_skip_already_rated"); ok {
		cfg.DefaultSkipAlreadyRated = parseTristateConfig(v)
	}
	if v, ok := get("default_clear_rating_if_untagged"); ok {
		cfg.DefaultClearRatingIfUntagged = parseTristateConfig(v)
	}
	if v, ok := get("default_half_star_rounding"); ok {
		cfg.DefaultHalfStarRounding = parseRoundingConfig(v, func() string { return "default_half_star_rounding" })
	}
	if v, ok := get("libraries"); ok && v != "" {
		var rawLibs []jsonLibraryConfig
		if err := json.Unmarshal([]byte(v), &rawLibs); err != nil {
			// %q on err.Error() so a crafted config blob can't smuggle CR/LF
			// or ANSI escapes through the json.Unmarshal echo into log sinks.
			logging.Warn(fmt.Sprintf("nd-rating-sync: failed to parse libraries config: %q", err.Error()))
		} else {
			for _, rl := range rawLibs {
				lc := libraryConfig{LibraryID: rl.LibraryID, LibraryName: rl.LibraryName}
				for _, ru := range rl.Users {
					userRounding := parseRoundingConfig(ru.HalfStarRounding, func() string {
						return fmt.Sprintf("half_star_rounding of user %q in library %q", ru.Username, rl.LibraryID)
					})
					uc := userConfig{
						Username:              ru.Username,
						SkipAlreadyRated:      resolveTristate(parseTristateConfig(ru.SkipAlreadyRated), cfg.DefaultSkipAlreadyRated, true),
						ClearRatingIfUntagged: resolveTristate(parseTristateConfig(ru.ClearRatingIfUntagged), cfg.DefaultClearRatingIfUntagged, false),
						RatingTagOrder:        ru.RatingTagOrder,
						HalfStarRounding:      resolveRounding(userRounding, cfg.DefaultHalfStarRounding),
					}
					if len(uc.RatingTagOrder) == 0 {
						uc.RatingTagOrder = scanner.DefaultTagOrder
					}
					lc.Users = append(lc.Users, uc)
				}
				cfg.Libraries = append(cfg.Libraries, lc)
			}
		}
	}

	logging.Debug(fmt.Sprintf(
		"nd-rating-sync: config – libraries=%d sync_schedule=%q incremental=%v",
		len(cfg.Libraries), cfg.SyncSchedule, cfg.IncrementalSync))
	return cfg
}
