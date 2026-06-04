package utils

import (
	"os"
	"testing"
	"time"
)

func TestGuestTokenRoundTrip(t *testing.T) {
	_ = os.Setenv("GUEST_TOKEN_SECRET", "test-secret")
	defer os.Unsetenv("GUEST_TOKEN_SECRET")

	exp := time.Now().Add(2 * time.Hour)
	token, err := GenerateGuestToken("550e8400-e29b-41d4-a716-446655440000", exp)
	if err != nil {
		t.Fatalf("GenerateGuestToken: %v", err)
	}
	payload, err := VerifyGuestToken(token)
	if err != nil {
		t.Fatalf("VerifyGuestToken: %v", err)
	}
	if payload.GuestID != "550e8400-e29b-41d4-a716-446655440000" {
		t.Fatalf("guest id mismatch: %s", payload.GuestID)
	}
}

func TestParseGuestTokenIgnoresExpiry(t *testing.T) {
	_ = os.Setenv("GUEST_TOKEN_SECRET", "test-secret")
	defer os.Unsetenv("GUEST_TOKEN_SECRET")

	exp := time.Now().Add(-2 * time.Hour)
	token, err := GenerateGuestToken("550e8400-e29b-41d4-a716-446655440000", exp)
	if err != nil {
		t.Fatalf("GenerateGuestToken: %v", err)
	}
	payload, err := ParseGuestToken(token)
	if err != nil {
		t.Fatalf("ParseGuestToken should accept expired token: %v", err)
	}
	if payload.GuestID != "550e8400-e29b-41d4-a716-446655440000" {
		t.Fatalf("guest id mismatch: %s", payload.GuestID)
	}
	if _, err := VerifyGuestToken(token); err != ErrGuestTokenExpired {
		t.Fatalf("VerifyGuestToken should reject expired token, got %v", err)
	}
}

func TestEstimateTokens(t *testing.T) {
	if EstimateTokens("hello world") < 1 {
		t.Fatal("expected positive token estimate")
	}
}
