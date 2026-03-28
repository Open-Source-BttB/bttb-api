package models

import "strconv"

// GetUserPreferenceBool parses a user preference as bool; missing or invalid values return defaultVal.
func GetUserPreferenceBool(userID string, key string, defaultVal bool) bool {
	up, err := GetUserPreference(userID, key)
	if err != nil || up == nil {
		return defaultVal
	}
	v, err := strconv.ParseBool(up.PreferenceValue)
	if err != nil {
		return defaultVal
	}
	return v
}
