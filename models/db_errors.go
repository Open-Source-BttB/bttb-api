package models

import "strings"

// IsUniqueConstraintError reports PostgreSQL unique constraint violations.
func IsUniqueConstraintError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "duplicate key value") || strings.Contains(msg, "unique constraint")
}
