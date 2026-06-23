package models

import "testing"

func TestValidateGuestSessionSettings(t *testing.T) {
	valid := GuestSessionSettings{
		TokenCookie:      "guest_token",
		MaxExchanges:     3,
		MaxTokens:        2000,
		MaxOutputTokens:  512,
		MaxSessionsPerIP: 2,
		SessionTTLHours:  24,
		PurgeAfterHours:  48,
	}
	if err := validateGuestSessionSettings(&valid); err != nil {
		t.Fatalf("expected valid settings: %v", err)
	}

	invalid := valid
	invalid.MaxExchanges = 0
	if err := validateGuestSessionSettings(&invalid); err != ErrGuestSessionSettingsInvalid {
		t.Fatalf("expected invalid error, got %v", err)
	}

	invalidOutput := valid
	invalidOutput.MaxOutputTokens = 0
	if err := validateGuestSessionSettings(&invalidOutput); err != ErrGuestSessionSettingsInvalid {
		t.Fatalf("expected invalid max_output_tokens error, got %v", err)
	}

	badCookie := valid
	badCookie.TokenCookie = "bad cookie!"
	if err := validateGuestSessionSettings(&badCookie); err != ErrGuestSessionSettingsInvalid {
		t.Fatalf("expected invalid cookie error, got %v", err)
	}
}
