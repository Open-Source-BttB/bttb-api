package middlewares

import (
	"log"

	"github.com/gin-gonic/gin"
)

// ErrorHandler ensures errors added to the context are logged and a JSON response is returned
func ErrorHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()

		if len(c.Errors) > 0 {
			for _, e := range c.Errors {
				log.Printf("handler error: %v", e.Err)
			}
			// If status not set, default to 500
			status := c.Writer.Status()
			if status == 200 {
				status = 500
			}
			c.JSON(status, gin.H{"error": "Server error"})
		}
	}
}
