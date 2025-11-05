package routes

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"

	"bttb/db"
	"bttb/models"

	"github.com/gin-gonic/gin"
)

var prefKeyRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)

type preferenceResponse struct {
	Key   string      `json:"key"`
	Value interface{} `json:"value"`
}

type upsertPreferenceRequest struct {
	Value interface{} `json:"value"`
}

type bulkUpsertPreferencesRequest struct {
	Preferences []preferenceResponse `json:"preferences"`
}

func listUserPreferences(c *gin.Context) {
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

	limit := 100
	if l := c.Query("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil && n > 0 {
			limit = n
		}
	}

	items, err := models.ListUserPreferences(userID, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Server error"})
		return
	}

	resp := make([]preferenceResponse, 0, len(items))
	for _, it := range items {
		resp = append(resp, preferenceResponse{Key: it.PreferenceKey, Value: parsePrefValue(it.PreferenceValue)})
	}
	c.JSON(http.StatusOK, resp)
}

func getUserPreference(c *gin.Context) {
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

	key := c.Param("key")
	if !prefKeyRe.MatchString(key) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid key"})
		return
	}

	it, err := models.GetUserPreference(userID, key)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "preference not found"})
		return
	}
	c.JSON(http.StatusOK, preferenceResponse{Key: it.PreferenceKey, Value: parsePrefValue(it.PreferenceValue)})
}

func upsertUserPreference(c *gin.Context) {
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

	key := c.Param("key")
	if !prefKeyRe.MatchString(key) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid key"})
		return
	}

	var req upsertPreferenceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	var storeVal string
	switch v := req.Value.(type) {
	case string:
		storeVal = v
	default:
		b, err := json.Marshal(req.Value)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "value must be JSON-serializable"})
			return
		}
		storeVal = string(b)
	}

	item, err := models.UpsertUserPreference(userID, key, storeVal)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Server error"})
		return
	}
	c.JSON(http.StatusOK, preferenceResponse{Key: item.PreferenceKey, Value: parsePrefValue(item.PreferenceValue)})
}

func bulkUpsertUserPreferences(c *gin.Context) {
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

	var req bulkUpsertPreferencesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	if len(req.Preferences) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "preferences array cannot be empty"})
		return
	}

	// Start transaction for bulk upsert
	tx, err := db.DB.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Server error"})
		return
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
	}()

	for _, pref := range req.Preferences {
		if !prefKeyRe.MatchString(pref.Key) {
			_ = tx.Rollback()
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid key: " + pref.Key})
			return
		}
		var storeVal string
		switch v := pref.Value.(type) {
		case string:
			storeVal = v
		default:
			b, err := json.Marshal(pref.Value)
			if err != nil {
				_ = tx.Rollback()
				c.JSON(http.StatusBadRequest, gin.H{"error": "value must be JSON-serializable for key: " + pref.Key})
				return
			}
			storeVal = string(b)
		}

		if _, err := models.UpsertUserPreferenceTx(tx, userID, pref.Key, storeVal); err != nil {
			_ = tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Server error"})
			return
		}
	}

	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Server error"})
		return
	}

	// Return updated list
	listUserPreferences(c)
}

func deleteUserPreference(c *gin.Context) {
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

	key := c.Param("key")
	if !prefKeyRe.MatchString(key) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid key"})
		return
	}

	if err := models.DeleteUserPreference(userID, key); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Server error"})
		return
	}
	c.Status(http.StatusNoContent)
}

// parsePrefValue attempts to parse JSON; falls back to string when parsing fails
func parsePrefValue(s string) interface{} {
	var v interface{}
	if err := json.Unmarshal([]byte(s), &v); err == nil {
		return v
	}
	return s
}
