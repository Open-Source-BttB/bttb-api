package utils

// GuestTokenSecret returns the HMAC secret for guest tokens.
func GuestTokenSecret() string {
	return GetEnv("GUEST_TOKEN_SECRET", "")
}
