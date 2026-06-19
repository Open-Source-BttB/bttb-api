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

// GetEnvAsBool gets an environment variable as a boolean with a fallback default.
// Accepts the values understood by strconv.ParseBool (1, t, T, TRUE, true, True,
// 0, f, F, FALSE, false, False). Any unparseable value falls back to the default.
// @param key string
// @param defaultValue bool
// @return The environment variable as a boolean
func GetEnvAsBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		if boolValue, err := strconv.ParseBool(value); err == nil {
			return boolValue
		}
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
