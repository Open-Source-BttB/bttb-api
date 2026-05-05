package models

import (
	"bttb/db"
	"database/sql"
	"encoding/json"

	"github.com/lib/pq"
)

func GetEmailUnsubscribedCategories(userID string) ([]string, error) {
	pref, err := GetUserPreference(userID, EmailUnsubscribedCategoriesKey)
	if err != nil {
		if err == sql.ErrNoRows {
			return []string{}, nil
		}
		return nil, err
	}

	if pref.PreferenceValue == "" {
		return []string{}, nil
	}

	var categories []string
	if err := json.Unmarshal([]byte(pref.PreferenceValue), &categories); err != nil {
		return nil, err
	}

	return categories, nil
}

func IsUserUnsubscribedFromCategory(userID string, category string) (bool, error) {
	categories, err := GetEmailUnsubscribedCategories(userID)
	if err != nil {
		return false, err
	}

	for _, value := range categories {
		if value == category {
			return true, nil
		}
	}
	return false, nil
}

func AddUserUnsubscribeCategory(userID string, category string) error {
	categories, err := GetEmailUnsubscribedCategories(userID)
	if err != nil {
		return err
	}

	for _, value := range categories {
		if value == category {
			return nil
		}
	}

	categories = append(categories, category)
	payload, err := json.Marshal(categories)
	if err != nil {
		return err
	}

	_, err = UpsertUserPreference(userID, EmailUnsubscribedCategoriesKey, string(payload))
	return err
}

func LoadEmailUnsubscribedCategoryMap() (map[string]map[string]struct{}, error) {
	rows, err := db.DB.Query(`
		SELECT user_id, preference_value
		FROM user_preferences
		WHERE preference_key = $1
	`, EmailUnsubscribedCategoriesKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]map[string]struct{})
	for rows.Next() {
		var userID string
		var raw string
		if err := rows.Scan(&userID, &raw); err != nil {
			return nil, err
		}
		if raw == "" {
			continue
		}
		var categories []string
		if err := json.Unmarshal([]byte(raw), &categories); err != nil {
			return nil, err
		}
		if len(categories) == 0 {
			continue
		}
		categorySet := make(map[string]struct{}, len(categories))
		for _, category := range categories {
			categorySet[category] = struct{}{}
		}
		result[userID] = categorySet
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func LoadEmailUnsubscribedCategoryMapForUsers(userIDs []string) (map[string]map[string]struct{}, error) {
	if len(userIDs) == 0 {
		return map[string]map[string]struct{}{}, nil
	}

	rows, err := db.DB.Query(`
		SELECT user_id, preference_value
		FROM user_preferences
		WHERE preference_key = $1
		AND user_id = ANY($2)
	`, EmailUnsubscribedCategoriesKey, pq.Array(userIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]map[string]struct{})
	for rows.Next() {
		var userID string
		var raw string
		if err := rows.Scan(&userID, &raw); err != nil {
			return nil, err
		}
		if raw == "" {
			continue
		}
		var categories []string
		if err := json.Unmarshal([]byte(raw), &categories); err != nil {
			return nil, err
		}
		if len(categories) == 0 {
			continue
		}
		categorySet := make(map[string]struct{}, len(categories))
		for _, category := range categories {
			categorySet[category] = struct{}{}
		}
		result[userID] = categorySet
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// UserAcceptsNotificationEmails reports whether we should send notification-category
// emails to this user (legacy daily job, admin campaigns). If the user has opted out
// of EmailCategoryNotification in unsubscribedMap, returns false. This matches
// jobs.processConfirmedUsersBatch.
func UserAcceptsNotificationEmails(unsubscribedMap map[string]map[string]struct{}, userID string) bool {
	if cats, ok := unsubscribedMap[userID]; ok {
		if _, found := cats[EmailCategoryNotification]; found {
			return false
		}
	}
	return true
}
