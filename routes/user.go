package routes

import (
	"bttb/models"
	"database/sql"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type userResponse struct {
	ID                string               `json:"id"`
	Email             string               `json:"email"`
	FirstName         string               `json:"first_name"`
	LastName          string               `json:"last_name"`
	Age               *int                 `json:"age,omitempty"`
	Sex               *string              `json:"sex,omitempty"`
	AcquisitionSource *string              `json:"acquisition_source,omitempty"`
	Role              *string              `json:"role,omitempty"`
	PLevel            *string              `json:"plevel,omitempty"`
	PLevelAt          *time.Time           `json:"plevel_computed_at,omitempty"`
	CreatedAt         time.Time            `json:"created_at"`
	UpdatedAt         time.Time            `json:"updated_at"`
	LastLogin         *time.Time           `json:"last_login,omitempty"`
	Preferences       []preferenceResponse `json:"preferences"`
}

func getLatestSpiritualCheckupPLevel(userID string) (*string, *time.Time) {
	surveyID, err := models.ResolveAlias("survey", "spiritual-checkup")
	if err != nil {
		return nil, nil
	}
	plevel, err := models.GetLatestUserPLevelForSurvey(userID, surveyID)
	if err != nil || plevel == nil {
		return nil, nil
	}
	return &plevel.PLevel, &plevel.ComputedAt
}

// getUserByToken gets a user by token
// @param c *gin.Context
// @return The user
// @return An error if the user is not found
func getAuthenticatedUser(c *gin.Context) {
	userIDValue, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID not found in context"})
		return
	}
	userID, ok := userIDValue.(string)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID is not a string"})
		return
	}

	user, err := models.GetUserById(userID)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	} else if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Server error"})
		return
	}

	// Get user role if assigned
	var role *string
	userRole, roleErr := models.GetUserRole(userID)
	// log useRole
	fmt.Printf("User role for userID %s: %+v (error: %v)\n", userID, userRole, roleErr)

	if roleErr == nil {
		roleStr := string(userRole.Role)
		role = &roleStr
	} // If roleErr is ErrNoRole or other error, role remains nil

	// Build response with preferences as key-value array
	resp := userResponse{
		ID:                user.ID,
		Email:             user.Email,
		FirstName:         user.FirstName,
		LastName:          user.LastName,
		Age:               user.Age,
		Sex:               user.Sex,
		AcquisitionSource: user.AcquisitionSource,
		Role:              role,
		CreatedAt:         user.CreatedAt,
		UpdatedAt:         user.UpdatedAt,
		LastLogin:         user.LastLogin,
	}
	resp.PLevel, resp.PLevelAt = getLatestSpiritualCheckupPLevel(userID)

	// Attach user preferences as array of key-value pairs
	if prefs, perr := models.ListUserPreferences(userID, 50); perr == nil {
		prefResponses := make([]preferenceResponse, 0, len(prefs))
		for _, prefMap := range prefs {
			prefResponses = append(prefResponses, preferenceResponse{
				Key:   prefMap.PreferenceKey,
				Value: parsePrefValue(prefMap.PreferenceValue),
			})
		}
		resp.Preferences = prefResponses
	} else {
		resp.Preferences = []preferenceResponse{}
	}

	c.JSON(http.StatusOK, resp)
}

// getUserByID gets a user by ID
// @param c *gin.Context
// @return The user
// @return An error if the user is not found
func getUserByID(c *gin.Context) {
	userID := c.Param("id")

	user, err := models.GetUserById(userID)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	} else if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Server error"})
		return
	}

	// Get user role if assigned
	var role *string
	userRole, roleErr := models.GetUserRole(user.ID)
	if roleErr == nil {
		roleStr := string(userRole.Role)
		role = &roleStr
	} // If roleErr is ErrNoRole or other error, role remains nil

	// Build response with role
	resp := userResponse{
		ID:                user.ID,
		Email:             user.Email,
		FirstName:         user.FirstName,
		LastName:          user.LastName,
		Age:               user.Age,
		Sex:               user.Sex,
		AcquisitionSource: user.AcquisitionSource,
		Role:              role,
		CreatedAt:         user.CreatedAt,
		UpdatedAt:         user.UpdatedAt,
		LastLogin:         user.LastLogin,
	}
	resp.PLevel, resp.PLevelAt = getLatestSpiritualCheckupPLevel(userID)

	c.JSON(http.StatusOK, resp)
}

func updateAuthenticatedUser(c *gin.Context) {
	userIDValue, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID not found in context"})
		return
	}
	userID, ok := userIDValue.(string)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID is not a string"})
		return
	}

	user, err := models.GetUserById(userID)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	} else if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Server error"})
		return
	}

	var req struct {
		FirstName *string `json:"first_name"`
		LastName  *string `json:"last_name"`
		Age       *int    `json:"age"`
		Sex       *string `json:"sex"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// PATCH semantics: only apply fields present in JSON; omit = keep existing.
	updatedUser := *user

	if req.FirstName != nil {
		updatedUser.FirstName = *req.FirstName
	}
	if req.LastName != nil {
		updatedUser.LastName = *req.LastName
	}
	if req.Age != nil {
		updatedUser.Age = req.Age
	}
	if req.Sex != nil {
		updatedUser.Sex = req.Sex
	}

	updatedUser.ID = userID
	err = updatedUser.Update()
	if err != nil {
		fmt.Println("-----------33 updateAuthenticatedUser err", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Server error"})
		return
	}

	c.JSON(http.StatusOK, updatedUser)
}

// listUsers returns users for admin. By default only confirmed users; use ?include_unconfirmed=true for all.
func listUsers(c *gin.Context) {
	includeUnconfirmed := c.Query("include_unconfirmed") == "true" || c.Query("include_unconfirmed") == "1"
	var users []models.User
	var err error
	if includeUnconfirmed {
		users, err = models.ListAllUsersIncludingUnconfirmed()
	} else {
		users, err = models.ListAllUsers()
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list users"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"users": users})
}
