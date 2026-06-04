package routes

import (
	"bttb/models"
	"bttb/utils"
	"log"
	"strings"

	"github.com/gin-gonic/gin"
)

// claimGuestTrialOnLogin migrates guest trial conversations to the authenticated user.
func claimGuestTrialOnLogin(c *gin.Context, userID string) {
	if strings.TrimSpace(userID) == "" {
		return
	}

	token := ""
	if cookie, err := c.Cookie(models.GuestTokenCookie()); err == nil {
		token = strings.TrimSpace(cookie)
	}
	if token == "" {
		token = strings.TrimSpace(c.Query("guest_id"))
	}
	if token == "" {
		return
	}

	guestID := ""
	if payload, err := utils.VerifyGuestToken(token); err == nil {
		guestID = payload.GuestID
	} else if _, err := models.GetGuestSessionByID(token); err == nil {
		guestID = token
	} else {
		return
	}

	n, err := models.MigrateGuestTrialToUser(guestID, userID)
	if err != nil {
		log.Printf("claimGuestTrialOnLogin: claim failed for guest %s user %s: %v", guestID, userID, err)
		return
	}
	if n > 0 {
		_ = models.ArchiveGuestSessionUsage(guestID, "claimed")
		_ = models.DeleteGuestSession(guestID)
		utils.SetCookie(c, models.GuestTokenCookie(), "", -1)
		log.Printf("claimGuestTrialOnLogin: claimed %d conversations for user %s", n, userID)
	}
}
