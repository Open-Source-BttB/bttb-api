package utils

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrGuestTokenInvalid = errors.New("guest token invalid")
	ErrGuestTokenExpired = errors.New("guest token expired")
)

type GuestTokenPayload struct {
	GuestID string `json:"gid"`
	Expires int64  `json:"exp"`
}

func GenerateGuestToken(guestID string, expiresAt time.Time) (string, error) {
	secret := strings.TrimSpace(GuestTokenSecret())
	if secret == "" {
		return "", errors.New("guest token secret is empty")
	}
	if strings.TrimSpace(guestID) == "" {
		return "", errors.New("guest id is empty")
	}

	payload := GuestTokenPayload{
		GuestID: guestID,
		Expires: expiresAt.UTC().Unix(),
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("failed to marshal guest token payload: %w", err)
	}

	payloadEncoded := base64.RawURLEncoding.EncodeToString(payloadBytes)
	signature := signGuestPayload(payloadEncoded, secret)
	return fmt.Sprintf("%s.%s", payloadEncoded, signature), nil
}

// ParseGuestToken verifies the token signature and returns the payload.
// JWT expiry is not checked — use this to resume an existing DB session on refresh.
func ParseGuestToken(token string) (*GuestTokenPayload, error) {
	return parseGuestToken(token, false)
}

// VerifyGuestToken verifies signature and enforces JWT expiry.
func VerifyGuestToken(token string) (*GuestTokenPayload, error) {
	payload, err := parseGuestToken(token, true)
	if err != nil {
		return nil, err
	}
	return payload, nil
}

func parseGuestToken(token string, enforceExpiry bool) (*GuestTokenPayload, error) {
	token = strings.TrimSpace(token)
	if strings.HasPrefix(strings.ToLower(token), "guest_") {
		token = strings.TrimSpace(token[6:])
	}
	if token == "" {
		return nil, ErrGuestTokenInvalid
	}

	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return nil, ErrGuestTokenInvalid
	}

	payloadEncoded := parts[0]
	signature := parts[1]

	secret := strings.TrimSpace(GuestTokenSecret())
	if secret == "" {
		return nil, errors.New("guest token secret is empty")
	}

	expected := signGuestPayload(payloadEncoded, secret)
	if !hmac.Equal([]byte(signature), []byte(expected)) {
		return nil, ErrGuestTokenInvalid
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(payloadEncoded)
	if err != nil {
		return nil, ErrGuestTokenInvalid
	}

	var payload GuestTokenPayload
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return nil, ErrGuestTokenInvalid
	}
	if strings.TrimSpace(payload.GuestID) == "" {
		return nil, ErrGuestTokenInvalid
	}
	if enforceExpiry && payload.Expires > 0 && time.Now().UTC().Unix() > payload.Expires {
		return nil, ErrGuestTokenExpired
	}

	return &payload, nil
}

func signGuestPayload(payloadEncoded, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(payloadEncoded))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// EstimateTokens returns a rough token count for billing/limit purposes.
func EstimateTokens(text string) int {
	n := len([]rune(strings.TrimSpace(text)))
	if n == 0 {
		return 0
	}
	return (n + 3) / 4
}
