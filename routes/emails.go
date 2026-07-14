package routes

import (
	"bttb/jobs"
	"bttb/middlewares"
	"bttb/models"
	"bttb/services/email_render"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func listEmails(c *gin.Context) {
	role, _ := middlewares.GetUserRoleFromContext(c)
	includeInternal := role == models.RoleDeveloper

	items, err := models.ListEmails(c.Request.Context(), includeInternal)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

func getEmail(c *gin.Context) {
	item, ok := loadEmailOrRespond(c, c.Param("id"))
	if !ok {
		return
	}
	c.JSON(http.StatusOK, item)
}

func createEmail(c *gin.Context) {
	userID, ok := getUserIDFromContext(c)
	if !ok {
		return
	}

	var payload models.EmailItemPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}
	if err := validateEmailPayload(c.Request.Context(), payload, emailPayloadValidationOptions{}); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	item, err := models.CreateEmail(c.Request.Context(), userID, payload)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusCreated, item)
}

type patchEmailRequest struct {
	Name         optionalString `json:"name"`
	Description  optionalString `json:"description"`
	Subject      optionalString `json:"subject"`
	Recipients   optionalJSON   `json:"recipients"`
	Blocks       optionalJSON   `json:"blocks"`
	Schedule     optionalJSON   `json:"schedule"`
	IsDailyEmail optionalBool   `json:"isDailyEmail"`
}

func patchEmail(c *gin.Context) {
	id := c.Param("id")
	existing, ok := loadEmailOrRespond(c, id)
	if !ok {
		return
	}

	var req patchEmailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	// Build full payload as required by models.UpdateEmail
	payload := models.EmailItemPayload{
		Name:         existing.Name,
		Description:  existing.Description,
		Subject:      existing.Subject,
		Recipients:   existing.Recipients,
		Blocks:       existing.Blocks,
		Schedule:     existing.Schedule,
		IsDailyEmail: existing.IsDailyEmail,
	}

	if req.Name.Present {
		payload.Name = ""
		if req.Name.Value != nil {
			payload.Name = *req.Name.Value
		}
	}
	if req.Description.Present {
		payload.Description = req.Description.Value
	}
	if req.Subject.Present {
		payload.Subject = ""
		if req.Subject.Value != nil {
			payload.Subject = *req.Subject.Value
		}
	}
	if req.Recipients.Present {
		if req.Recipients.Value == nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "recipients cannot be null"})
			return
		}
		var r models.EmailRecipients
		if err := json.Unmarshal(*req.Recipients.Value, &r); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "recipients must be an object"})
			return
		}
		payload.Recipients = r
	}
	if req.Blocks.Present {
		if req.Blocks.Value == nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "blocks cannot be null"})
			return
		}
		var b []models.EmailBlock
		if err := json.Unmarshal(*req.Blocks.Value, &b); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "blocks must be an array"})
			return
		}
		payload.Blocks = b
	}
	if req.Schedule.Present {
		if req.Schedule.Value == nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "schedule cannot be null"})
			return
		}
		var s models.EmailSchedule
		if err := json.Unmarshal(*req.Schedule.Value, &s); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "schedule must be an object"})
			return
		}
		payload.Schedule = s
	}
	if req.IsDailyEmail.Present {
		payload.IsDailyEmail = req.IsDailyEmail.Value
	}

	if err := validateEmailPayload(c.Request.Context(), payload, emailPayloadValidationOptions{}); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updated, err := models.UpdateEmail(c.Request.Context(), id, payload)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, updated)
}

func deleteEmail(c *gin.Context) {
	id := c.Param("id")
	if err := models.DeleteEmail(c.Request.Context(), id); err != nil {
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "Email not found"})
			return
		}
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func previewEmail(c *gin.Context) {
	var payload models.EmailItemPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}
	if err := validateEmailPayload(c.Request.Context(), payload, emailPayloadValidationOptions{SkipScheduleValidation: true}); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	html, err := email_render.RenderPreview(payload)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}

	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(html))
}

func sendEmailTest(c *gin.Context) {
	userID, ok := getUserIDFromContext(c)
	if !ok {
		return
	}

	email, ok := loadEmailOrRespond(c, c.Param("id"))
	if !ok {
		return
	}

	u, err := models.GetUserById(userID)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}

	subject := strings.TrimSpace(email.Subject)
	if subject == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "subject is required"})
		return
	}

	rendered, err := email_render.RenderForUserWithOptions(c.Request.Context(), email, u, u.Email, email_render.RenderOptions{
		DisableCache: true,
	})
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}

	jobs.SendEmailJobWithTemplate(u.Email, subject, email_render.StripToText(rendered), rendered)
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func sendEmailNow(c *gin.Context) {
	id := c.Param("id")
	item, ok := loadEmailOrRespond(c, id)
	if !ok {
		return
	}

	fireAt := time.Now().UTC()
	if err := jobs.MaterializeEmailSendNow(c.Request.Context(), item, fireAt); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}

	updated, err := models.GetEmailByID(c.Request.Context(), id)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, updated)
}

type duplicateEmailRequest struct {
	Name    *string  `json:"name"`
	Exclude []string `json:"exclude"`
}

var allowedDuplicateExclusions = map[string]struct{}{
	"recipients": {},
	"schedule":   {},
	"dailyFlag":  {},
}

func parseDuplicateExclusions(exclude []string) (map[string]struct{}, error) {
	out := make(map[string]struct{}, len(exclude))
	for _, raw := range exclude {
		e := strings.TrimSpace(raw)
		if e == "" {
			continue
		}
		if _, ok := allowedDuplicateExclusions[e]; !ok {
			return nil, fmt.Errorf("unsupported exclude value: %s", e)
		}
		out[e] = struct{}{}
	}
	return out, nil
}

func cloneEmailBlocks(blocks []models.EmailBlock) ([]models.EmailBlock, error) {
	out := make([]models.EmailBlock, 0, len(blocks))
	for _, raw := range blocks {
		var obj map[string]any
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, err
		}
		if blockType, _ := obj["type"].(string); blockType == "image" {
			obj["src"] = ""
		}
		cloned, err := json.Marshal(obj)
		if err != nil {
			return nil, err
		}
		out = append(out, cloned)
	}
	return out, nil
}

func buildDuplicateEmailPayload(source *models.EmailItem, name *string, exclude map[string]struct{}) (models.EmailItemPayload, error) {
	blocks, err := cloneEmailBlocks(source.Blocks)
	if err != nil {
		return models.EmailItemPayload{}, err
	}

	clonedName := "Copy of " + source.Name
	if name != nil && strings.TrimSpace(*name) != "" {
		clonedName = strings.TrimSpace(*name)
	}

	payload := models.EmailItemPayload{
		Name:         clonedName,
		Description:  source.Description,
		Subject:      source.Subject,
		Blocks:       blocks,
		Recipients:   source.Recipients,
		Schedule:     source.Schedule,
		IsDailyEmail: source.IsDailyEmail,
	}

	if _, ok := exclude["recipients"]; ok {
		payload.Recipients = models.EmailRecipients{
			Mode:   models.RecipientModeManual,
			Emails: []string{},
		}
	}
	if _, ok := exclude["schedule"]; ok {
		payload.Schedule = models.EmailSchedule{Type: models.ScheduleTypeNone}
	}
	if _, ok := exclude["dailyFlag"]; ok {
		payload.IsDailyEmail = false
	}

	// A one-time schedule that has already fired can't pass validation
	// ("scheduled time cannot be in the past"), so reset it to none rather
	// than blocking the duplicate.
	if oneTimeScheduleInPast(payload.Schedule, time.Now()) {
		payload.Schedule = models.EmailSchedule{Type: models.ScheduleTypeNone}
	}

	return payload, nil
}

func duplicateEmail(c *gin.Context) {
	userID, ok := getUserIDFromContext(c)
	if !ok {
		return
	}

	source, ok := loadEmailOrRespond(c, c.Param("id"))
	if !ok {
		return
	}

	var req duplicateEmailRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	exclude, err := parseDuplicateExclusions(req.Exclude)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	payload, err := buildDuplicateEmailPayload(source, req.Name, exclude)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}

	if err := validateEmailPayload(c.Request.Context(), payload, emailPayloadValidationOptions{}); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	item, err := models.CreateEmail(c.Request.Context(), userID, payload)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusCreated, item)
}

// loadEmailOrRespond fetches an email by ID, writing the appropriate error
// response (404 when missing, 500 otherwise) and returning ok=false on failure.
func loadEmailOrRespond(c *gin.Context, id string) (*models.EmailItem, bool) {
	item, err := models.GetEmailByID(c.Request.Context(), id)
	if err != nil {
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "Email not found"})
			return nil, false
		}
		c.AbortWithError(http.StatusInternalServerError, err)
		return nil, false
	}
	return item, true
}

func getUserIDFromContext(c *gin.Context) (string, bool) {
	userIDValue, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID not found in context"})
		return "", false
	}
	userID, ok := userIDValue.(string)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID is not a string"})
		return "", false
	}
	return userID, true
}
