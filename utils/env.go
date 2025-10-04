package utils

import (
	"os"
	"strconv"
)

// GetEnv gets an environment variable with a fallback default
// @param key string
// @param defaultValue string
// @return The environment variable
// @return An error if the environment variable is not found
func GetEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// GetEnvAsInt gets an environment variable as integer with a fallback default
// @param key string
// @param defaultValue int
// @return The environment variable
// @return An error if the environment variable is not found
func GetEnvAsInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}
