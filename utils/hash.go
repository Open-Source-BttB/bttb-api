package utils

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
)

// GenerateHash generates a hash
// @param length int
// @return The hash
// @return An error if the hash generation fails
func GenerateHash(length int) (string, error) {
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

// GenerateMagicLink generates a magic link
// @param hash string
// @param url string
// @return The magic link
func GenerateMagicLink(hash string, url string) string {
	return GenerateMagicLinkWithRedirect(hash, url, "")
}

// GenerateMagicLinkWithRedirect generates a magic link with an optional redirect path.
// @param hash string
// @param baseURL string
// @param redirectPath string
// @return The magic link
func GenerateMagicLinkWithRedirect(hash string, baseURL string, redirectPath string) string {
	baseURL = strings.TrimRight(baseURL, "/")
	values := url.Values{}
	values.Set("hash", hash)
	if strings.TrimSpace(redirectPath) != "" {
		values.Set("redirect", strings.TrimSpace(redirectPath))
	}
	return fmt.Sprintf("%s/auth/magic-link?%s", baseURL, values.Encode())
}
