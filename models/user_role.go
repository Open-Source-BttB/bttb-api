package models

import (
	"bttb/db"
	"errors"
	"time"
)

type UserRole string

const (
	RoleAdmin      UserRole = "admin"
	RoleDeveloper  UserRole = "developer"
	RoleSuperAdmin UserRole = "super-admin"
)

var ErrNoRole = errors.New("user has no role assigned")

// Role priorities: higher number = more permissions
var rolePriorities = map[UserRole]int{
	RoleAdmin:      1,
	RoleSuperAdmin: 2,
	RoleDeveloper:  3,
}

type UserRoleData struct {
	ID        int       `json:"id"`
	UserID    string    `json:"user_id"`
	Role      UserRole  `json:"role"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// HasAccess checks if the current role has access to the required role level
// Returns true if currentRole has equal or higher priority than requiredRole
func HasAccess(currentRole, requiredRole UserRole) bool {
	currentPriority, currentExists := rolePriorities[currentRole]
	requiredPriority, requiredExists := rolePriorities[requiredRole]

	if !currentExists || !requiredExists {
		return false
	}

	return currentPriority >= requiredPriority
}

// GetUserRole gets the role for a user
// Returns ErrNoRole if the user has no role assigned
func GetUserRole(userID string) (*UserRoleData, error) {
	query := `
		SELECT id, user_id, role, created_at, updated_at
		FROM user_roles
		WHERE user_id = $1
	`

	row := db.DB.QueryRow(query, userID)

	var roleData UserRoleData
	err := row.Scan(&roleData.ID, &roleData.UserID, &roleData.Role, &roleData.CreatedAt, &roleData.UpdatedAt)
	if err != nil {
		if err.Error() == "sql GetUserRole: no rows in result set" {
			return nil, ErrNoRole
		}
		return nil, err
	}

	return &roleData, nil
}

// AssignRole assigns or updates a role for a user
// If the user already has a role, it updates it. Otherwise, it creates a new one.
func AssignRole(userID string, role UserRole) error {
	query := `
		INSERT INTO user_roles (user_id, role, updated_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT (user_id)
		DO UPDATE SET
			role = EXCLUDED.role,
			updated_at = NOW()
	`

	_, err := db.DB.Exec(query, userID, role)
	return err
}

// RemoveRole removes the role from a user
func RemoveRole(userID string) error {
	query := `
		DELETE FROM user_roles
		WHERE user_id = $1
	`

	result, err := db.DB.Exec(query, userID)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrNoRole
	}

	return nil
}

// ListUserRoles gets all user roles (useful for admin purposes)
func ListUserRoles() ([]UserRoleData, error) {
	query := `
		SELECT id, user_id, role, created_at, updated_at
		FROM user_roles
		ORDER BY created_at DESC
	`

	rows, err := db.DB.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var roles []UserRoleData
	for rows.Next() {
		var role UserRoleData
		err := rows.Scan(&role.ID, &role.UserID, &role.Role, &role.CreatedAt, &role.UpdatedAt)
		if err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return roles, nil
}
