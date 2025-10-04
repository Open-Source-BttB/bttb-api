package utils

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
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
	url = strings.TrimRight(url, "/")
	return fmt.Sprintf("%s/auth/magic-link?hash=%s", url, hash)
}
