package models

// Central registry for user_preferences.preference_key values and related enumerations
// used by this service. Add new keys here first, then reference these constants from
// call sites so keys stay consistent and easy to audit (logs, DB, API).
//
// Note: clients may store arbitrary keys via PUT /user/preferences; this file lists only
// keys the server defines and reads.

const (
	// UserPrefPersistReasoningKey — stored value is a bool string ("true"/"false").
	// When true, assistant reasoning summaries are persisted (see routes/chat_turn_reasoning.go).
	UserPrefPersistReasoningKey = "chat.persist_reasoning"

	// EmailUnsubscribedCategoriesKey — stored value is a JSON array of category strings
	// the user opted out of (see models/email_preferences.go).
	EmailUnsubscribedCategoriesKey = "email_unsubscribed_categories"
)

// Email notification category identifiers (values inside the JSON array for EmailUnsubscribedCategoriesKey).
const (
	EmailCategoryNotification = "notification"
)

// RegisteredPreferenceKeys returns every preference_key constant this package defines.
// Useful for debugging, docs, and tests; not an exhaustive list of rows in user_preferences.
func RegisteredPreferenceKeys() []string {
	return []string{
		UserPrefPersistReasoningKey,
		EmailUnsubscribedCategoriesKey,
	}
}
