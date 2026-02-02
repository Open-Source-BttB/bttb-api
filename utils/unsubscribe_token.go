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

const UnsubscribeTokenSecretDefault = "unsubscribeSecretChangeMe"
const UnsubscribeTokenExpiryDaysDefault = 7

var ErrUnsubscribeTokenInvalid = errors.New("unsubscribe token invalid")
var ErrUnsubscribeTokenExpired = errors.New("unsubscribe token expired")

type UnsubscribeTokenPayload struct {
	Email    string `json:"email"`
	Category string `json:"category"`
	Expires  int64  `json:"exp"`
}

func GenerateUnsubscribeToken(email string, category string) (string, error) {
	secret := GetEnv("UNSUBSCRIBE_TOKEN_SECRET", UnsubscribeTokenSecretDefault)
	if strings.TrimSpace(secret) == "" {
		return "", errors.New("unsubscribe token secret is empty")
	}

	expDays := GetEnvAsInt("UNSUBSCRIBE_TOKEN_EXPIRY_DAYS", UnsubscribeTokenExpiryDaysDefault)
	if expDays <= 0 {
		expDays = UnsubscribeTokenExpiryDaysDefault
	}

	payload := UnsubscribeTokenPayload{
		Email:    email,
		Category: category,
		Expires:  time.Now().Add(time.Duration(expDays) * 24 * time.Hour).Unix(),
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("failed to marshal token payload: %w", err)
	}

	payloadEncoded := base64.RawURLEncoding.EncodeToString(payloadBytes)
	signature := signUnsubscribePayload(payloadEncoded, secret)

	return fmt.Sprintf("%s.%s", payloadEncoded, signature), nil
}

func VerifyUnsubscribeToken(token string) (*UnsubscribeTokenPayload, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return nil, ErrUnsubscribeTokenInvalid
	}

	payloadEncoded := parts[0]
	signature := parts[1]

	secret := GetEnv("UNSUBSCRIBE_TOKEN_SECRET", UnsubscribeTokenSecretDefault)
	if strings.TrimSpace(secret) == "" {
		return nil, errors.New("unsubscribe token secret is empty")
	}

	expected := signUnsubscribePayload(payloadEncoded, secret)
	if !hmac.Equal([]byte(signature), []byte(expected)) {
		return nil, ErrUnsubscribeTokenInvalid
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(payloadEncoded)
	if err != nil {
		return nil, ErrUnsubscribeTokenInvalid
	}

	var payload UnsubscribeTokenPayload
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return nil, ErrUnsubscribeTokenInvalid
	}

	if payload.Email == "" || payload.Category == "" {
		return nil, ErrUnsubscribeTokenInvalid
	}

	if time.Now().Unix() > payload.Expires {
		return nil, ErrUnsubscribeTokenExpired
	}

	return &payload, nil
}

func GenerateUnsubscribeLink(token string, url string) string {
	url = strings.TrimRight(url, "/")
	return fmt.Sprintf("%s/unsubscribe?token=%s", url, token)
}

func signUnsubscribePayload(payloadEncoded string, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payloadEncoded))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
