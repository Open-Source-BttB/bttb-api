package routes

import (
	"bttb/models"
	"database/sql"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
)

// getUserByToken gets a user by token
// @param c *gin.Context
// @return The user
// @return An error if the user is not found
func getAuthenticatedUser(c *gin.Context) {
	userIDValue, exists := c.Get("user_id")
	fmt.Println("userIDValue", userIDValue)
	fmt.Println("exists", exists)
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
		fmt.Println("-----------11 getAuthenticatedUser err", err)
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	} else if err != nil {
		fmt.Println("-----------22 getAuthenticatedUser err", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Server error"})
		return
	}

	c.JSON(http.StatusOK, user)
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

	c.JSON(http.StatusOK, user)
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

	_, err := models.GetUserById(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Server error"})
		return
	}

	var updatedUser models.User
	if err := c.ShouldBindJSON(&updatedUser); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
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
