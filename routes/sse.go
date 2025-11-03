package routes

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
)

// WriteSSE writes a single Server-Sent Event data frame following the
// application's convention: a single data line containing JSON with
// { "event": string, "data": any } and a trailing blank line.
func WriteSSE(c *gin.Context, event string, payload any) {
	sseJSON, _ := json.Marshal(map[string]any{
		"event": event,
		"data":  payload,
	})
	fmt.Fprintf(c.Writer, "data: %s\n\n", string(sseJSON))
	if f, ok := c.Writer.(http.Flusher); ok {
		f.Flush()
	}
}
