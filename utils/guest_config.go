package utils

import "time"

const (
	GuestTokenCookieDefault      = "guest_token"
	GuestTokenSecretDefault      = "guestTokenSecretChangeMe"
	GuestMaxExchangesDefault     = 3
	GuestMaxTokensDefault        = 2000
	GuestMaxSessionsPerIPDefault = 2
	GuestSessionTTLHoursDefault  = 24
	GuestPurgeAfterHoursDefault  = 48
)

// GuestTokenCookie returns the cookie name for anonymous guest sessions.
func GuestTokenCookie() string {
	return GetEnv("GUEST_TOKEN_COOKIE", GuestTokenCookieDefault)
}

// GuestTokenSecret returns the HMAC secret for guest tokens.
func GuestTokenSecret() string {
	return GetEnv("GUEST_TOKEN_SECRET", GuestTokenSecretDefault)
}

// GuestMaxExchanges returns the max user/assistant turns per guest session.
func GuestMaxExchanges() int {
	v := GetEnvAsInt("GUEST_MAX_EXCHANGES", GuestMaxExchangesDefault)
	if v < 1 {
		return GuestMaxExchangesDefault
	}
	return v
}

// GuestMaxTokens returns the max estimated tokens per guest session.
func GuestMaxTokens() int {
	v := GetEnvAsInt("GUEST_MAX_TOKENS", GuestMaxTokensDefault)
	if v < 1 {
		return GuestMaxTokensDefault
	}
	return v
}

// GuestMaxSessionsPerIP returns how many new guest sessions an IP may create per 24h.
func GuestMaxSessionsPerIP() int {
	v := GetEnvAsInt("GUEST_MAX_SESSIONS_PER_IP", GuestMaxSessionsPerIPDefault)
	if v < 1 {
		return GuestMaxSessionsPerIPDefault
	}
	return v
}

// GuestSessionTTL returns guest session lifetime.
func GuestSessionTTL() time.Duration {
	hours := GetEnvAsInt("GUEST_SESSION_TTL_HOURS", GuestSessionTTLHoursDefault)
	if hours < 1 {
		hours = GuestSessionTTLHoursDefault
	}
	return time.Duration(hours) * time.Hour
}

// GuestPurgeAfter returns how long guest data is kept before cleanup.
func GuestPurgeAfter() time.Duration {
	hours := GetEnvAsInt("GUEST_PURGE_AFTER_HOURS", GuestPurgeAfterHoursDefault)
	if hours < 1 {
		hours = GuestPurgeAfterHoursDefault
	}
	return time.Duration(hours) * time.Hour
}
