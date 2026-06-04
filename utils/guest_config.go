package utils

// Guest token signing secret remains environment-only (not stored in the database).
const GuestTokenSecretDefault = "guestTokenSecretChangeMe"

// GuestTokenSecret returns the HMAC secret for guest tokens.
func GuestTokenSecret() string {
	return GetEnv("GUEST_TOKEN_SECRET", GuestTokenSecretDefault)
}
