package models

import (
	"bttb/db"
	"bttb/utils"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"
)

const guestSessionSettingsRowID = 1

const (
	GuestTokenCookieDefault       = "guest_token"
	GuestMaxExchangesDefault      = 3
	GuestMaxTokensDefault         = 2000
	GuestMaxOutputTokensDefault   = 512
	GuestMaxSessionsPerIPDefault  = 2
	GuestSessionTTLHoursDefault   = 24
	GuestPurgeAfterHoursDefault   = 48
)

var guestTokenCookieNameRe = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

// GuestSessionSettings is the singleton configuration for anonymous guest trials.
type GuestSessionSettings struct {
	TokenCookie      string    `json:"token_cookie"`
	MaxExchanges     int       `json:"max_exchanges"`      // max chat turns per session (daily quota)
	MaxTokens        int       `json:"max_tokens"`         // max estimated user+assistant tokens per session (daily quota)
	MaxOutputTokens  int       `json:"max_output_tokens"`  // max model output tokens per assistant reply
	MaxSessionsPerIP int       `json:"max_sessions_per_ip"`
	SessionTTLHours  int       `json:"session_ttl_hours"`
	PurgeAfterHours  int       `json:"purge_after_hours"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// GuestSessionSettingsUpdate supports PATCH (nil = unchanged).
type GuestSessionSettingsUpdate struct {
	TokenCookie     *string
	MaxExchanges    *int
	MaxTokens       *int
	MaxOutputTokens *int
	MaxSessionsPerIP *int
	SessionTTLHours  *int
	PurgeAfterHours  *int
}

var (
	guestSettingsCacheMu sync.RWMutex
	guestSettingsCache   *GuestSessionSettings
)

// InvalidateGuestSessionSettingsCache clears the in-memory settings cache (call after admin updates).
func InvalidateGuestSessionSettingsCache() {
	guestSettingsCacheMu.Lock()
	guestSettingsCache = nil
	guestSettingsCacheMu.Unlock()
}

func GuestTokenCookie() string {
	return effectiveGuestSessionSettings().TokenCookie
}

func GuestMaxExchanges() int {
	return effectiveGuestSessionSettings().MaxExchanges
}

func GuestMaxTokens() int {
	return effectiveGuestSessionSettings().MaxTokens
}

func GuestMaxOutputTokens() int {
	return effectiveGuestSessionSettings().MaxOutputTokens
}

func GuestMaxSessionsPerIP() int {
	return effectiveGuestSessionSettings().MaxSessionsPerIP
}

func GuestSessionTTL() time.Duration {
	hours := effectiveGuestSessionSettings().SessionTTLHours
	if hours < 1 {
		hours = GuestSessionTTLHoursDefault
	}
	return time.Duration(hours) * time.Hour
}

func GuestPurgeAfter() time.Duration {
	hours := effectiveGuestSessionSettings().PurgeAfterHours
	if hours < 1 {
		hours = GuestPurgeAfterHoursDefault
	}
	return time.Duration(hours) * time.Hour
}

func effectiveGuestSessionSettings() GuestSessionSettings {
	guestSettingsCacheMu.RLock()
	if guestSettingsCache != nil {
		s := *guestSettingsCache
		guestSettingsCacheMu.RUnlock()
		return s
	}
	guestSettingsCacheMu.RUnlock()

	s, err := GetGuestSessionSettings()
	if err != nil {
		return defaultGuestSessionSettingsFromEnv()
	}

	guestSettingsCacheMu.Lock()
	guestSettingsCache = &s
	guestSettingsCacheMu.Unlock()
	return s
}

// GetGuestSessionSettings loads the singleton row from the database.
func GetGuestSessionSettings() (GuestSessionSettings, error) {
	var s GuestSessionSettings
	err := db.DB.QueryRow(`
		SELECT token_cookie, max_exchanges, max_tokens, max_output_tokens, max_sessions_per_ip,
		       session_ttl_hours, purge_after_hours, created_at, updated_at
		FROM guest_session_settings
		WHERE id = $1
	`, guestSessionSettingsRowID).Scan(
		&s.TokenCookie, &s.MaxExchanges, &s.MaxTokens, &s.MaxOutputTokens, &s.MaxSessionsPerIP,
		&s.SessionTTLHours, &s.PurgeAfterHours, &s.CreatedAt, &s.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return defaultGuestSessionSettingsFromEnv(), nil
	}
	if err != nil {
		return GuestSessionSettings{}, err
	}
	normalizeGuestSessionSettings(&s)
	return s, nil
}

// ReplaceGuestSessionSettings replaces all tunable fields (PUT).
func ReplaceGuestSessionSettings(in GuestSessionSettings) (GuestSessionSettings, error) {
	if err := validateGuestSessionSettings(&in); err != nil {
		return GuestSessionSettings{}, err
	}
	normalizeGuestSessionSettings(&in)

	var out GuestSessionSettings
	err := db.DB.QueryRow(`
		UPDATE guest_session_settings
		SET token_cookie = $2,
		    max_exchanges = $3,
		    max_tokens = $4,
		    max_output_tokens = $5,
		    max_sessions_per_ip = $6,
		    session_ttl_hours = $7,
		    purge_after_hours = $8,
		    updated_at = NOW()
		WHERE id = $1
		RETURNING token_cookie, max_exchanges, max_tokens, max_output_tokens, max_sessions_per_ip,
		          session_ttl_hours, purge_after_hours, created_at, updated_at
	`, guestSessionSettingsRowID,
		in.TokenCookie, in.MaxExchanges, in.MaxTokens, in.MaxOutputTokens, in.MaxSessionsPerIP,
		in.SessionTTLHours, in.PurgeAfterHours,
	).Scan(
		&out.TokenCookie, &out.MaxExchanges, &out.MaxTokens, &out.MaxOutputTokens, &out.MaxSessionsPerIP,
		&out.SessionTTLHours, &out.PurgeAfterHours, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		return GuestSessionSettings{}, err
	}
	InvalidateGuestSessionSettingsCache()
	return out, nil
}

// PatchGuestSessionSettings applies partial updates (PATCH).
func PatchGuestSessionSettings(patch GuestSessionSettingsUpdate) (GuestSessionSettings, error) {
	current, err := GetGuestSessionSettings()
	if err != nil {
		return GuestSessionSettings{}, err
	}

	if patch.TokenCookie != nil {
		current.TokenCookie = *patch.TokenCookie
	}
	if patch.MaxExchanges != nil {
		current.MaxExchanges = *patch.MaxExchanges
	}
	if patch.MaxTokens != nil {
		current.MaxTokens = *patch.MaxTokens
	}
	if patch.MaxOutputTokens != nil {
		current.MaxOutputTokens = *patch.MaxOutputTokens
	}
	if patch.MaxSessionsPerIP != nil {
		current.MaxSessionsPerIP = *patch.MaxSessionsPerIP
	}
	if patch.SessionTTLHours != nil {
		current.SessionTTLHours = *patch.SessionTTLHours
	}
	if patch.PurgeAfterHours != nil {
		current.PurgeAfterHours = *patch.PurgeAfterHours
	}

	return ReplaceGuestSessionSettings(current)
}

var ErrGuestSessionSettingsInvalid = errors.New("invalid guest session settings")

func validateGuestSessionSettings(s *GuestSessionSettings) error {
	normalizeGuestSessionSettings(s)
	if !guestTokenCookieNameRe.MatchString(s.TokenCookie) {
		return ErrGuestSessionSettingsInvalid
	}
	if s.MaxExchanges < 1 || s.MaxTokens < 1 || s.MaxOutputTokens < 1 || s.MaxSessionsPerIP < 1 ||
		s.SessionTTLHours < 1 || s.PurgeAfterHours < 1 {
		return ErrGuestSessionSettingsInvalid
	}
	return nil
}

func normalizeGuestSessionSettings(s *GuestSessionSettings) {
	s.TokenCookie = strings.TrimSpace(s.TokenCookie)
	if s.TokenCookie == "" {
		s.TokenCookie = GuestTokenCookieDefault
	}
}

func defaultGuestSessionSettingsFromEnv() GuestSessionSettings {
	s := GuestSessionSettings{
		TokenCookie:      utils.GetEnv("GUEST_TOKEN_COOKIE", GuestTokenCookieDefault),
		MaxExchanges:     positiveInt(utils.GetEnvAsInt("GUEST_MAX_EXCHANGES", GuestMaxExchangesDefault), GuestMaxExchangesDefault),
		MaxTokens:        positiveInt(utils.GetEnvAsInt("GUEST_MAX_TOKENS", GuestMaxTokensDefault), GuestMaxTokensDefault),
		MaxOutputTokens:  positiveInt(utils.GetEnvAsInt("GUEST_MAX_OUTPUT_TOKENS", GuestMaxOutputTokensDefault), GuestMaxOutputTokensDefault),
		MaxSessionsPerIP: positiveInt(utils.GetEnvAsInt("GUEST_MAX_SESSIONS_PER_IP", GuestMaxSessionsPerIPDefault), GuestMaxSessionsPerIPDefault),
		SessionTTLHours:  positiveInt(utils.GetEnvAsInt("GUEST_SESSION_TTL_HOURS", GuestSessionTTLHoursDefault), GuestSessionTTLHoursDefault),
		PurgeAfterHours:  positiveInt(utils.GetEnvAsInt("GUEST_PURGE_AFTER_HOURS", GuestPurgeAfterHoursDefault), GuestPurgeAfterHoursDefault),
		UpdatedAt:        time.Now().UTC(),
		CreatedAt:        time.Now().UTC(),
	}
	normalizeGuestSessionSettings(&s)
	return s
}

func positiveInt(v, fallback int) int {
	if v < 1 {
		return fallback
	}
	return v
}
