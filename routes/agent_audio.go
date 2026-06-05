package routes

import (
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"bttb/models"

	"github.com/gin-gonic/gin"
)

type createAgentVibeRequest struct {
	Name     string  `json:"name"`
	Prompt   *string `json:"prompt"`
	IsActive *bool   `json:"is_active"`
}

type updateAgentVibeRequest struct {
	Name     *string `json:"name"`
	Prompt   *string `json:"prompt"`
	IsActive *bool   `json:"is_active"`
}

type upsertAgentAudioProfileRequest struct {
	ProviderName string  `json:"provider_name"`
	Voice        string  `json:"voice"`
	VibeText     *string `json:"vibe_text"`
}

func listAgentVoices(c *gin.Context) {
	providerName := strings.TrimSpace(c.Query("provider_name"))
	if providerName == "" {
		providerName = models.DefaultVoiceProvider
	}
	includeInactive := c.Query("include_inactive") == "true"
	items, err := models.ListAgentVoices(providerName, !includeInactive)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

func getAgentVoiceSample(c *gin.Context) {
	code := strings.TrimSpace(c.Param("code"))
	if code == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "voice code is required"})
		return
	}
	providerName := strings.TrimSpace(c.Query("provider_name"))
	if providerName == "" {
		providerName = models.DefaultVoiceProvider
	}
	voice, err := models.GetAgentVoiceByProviderAndCode(providerName, code)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "voice not found"})
		return
	}
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	if voice.SampleAudioPath == nil || strings.TrimSpace(*voice.SampleAudioPath) == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "sample audio not available"})
		return
	}
	rel := strings.TrimSpace(*voice.SampleAudioPath)
	cleanPath := filepath.Clean(rel)
	if strings.HasPrefix(cleanPath, "..") || filepath.IsAbs(cleanPath) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid sample path"})
		return
	}
	if _, err := os.Stat(cleanPath); err != nil {
		if os.IsNotExist(err) {
			c.JSON(http.StatusNotFound, gin.H{"error": "sample audio not found"})
			return
		}
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.File(cleanPath)
}

func listAgentVibes(c *gin.Context) {
	includeInactive := c.Query("include_inactive") == "true"
	items, err := models.ListAgentVibes(!includeInactive)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

func getAgentVibe(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	v, err := models.GetAgentVibeByID(id)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "vibe not found"})
		return
	}
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, v)
}

func createAgentVibe(c *gin.Context) {
	var req createAgentVibeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	vibe := &models.AgentVibe{
		Name:     name,
		Prompt:   req.Prompt,
		IsActive: isActive,
	}
	if err := vibe.Save(); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusCreated, vibe)
}

func updateAgentVibe(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	var req updateAgentVibeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	out, err := models.UpdateAgentVibe(id, models.AgentVibeUpdate{
		Name:     req.Name,
		Prompt:   req.Prompt,
		IsActive: req.IsActive,
	})
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "vibe not found"})
		return
	}
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func deleteAgentVibe(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	v := &models.AgentVibe{ID: id}
	if err := v.Delete(); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// getPublicAgentAudioProfile is the guest-trial alias for agent audio profile (demo agent only).
func getPublicAgentAudioProfile(c *gin.Context) {
	agentID := strings.TrimSpace(c.Param("id"))
	if agentID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid agent id"})
		return
	}
	if !models.IsDemoAgent(agentID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Agent not available for trial"})
		return
	}
	getAgentAudioProfile(c)
}

func getAgentAudioProfile(c *gin.Context) {
	agentID := strings.TrimSpace(c.Param("id"))
	profile, err := models.GetAgentAudioProfile(agentID)
	if err == sql.ErrNoRows {
		// return resolved defaults even if no assignment exists yet
		response, rerr := models.ResolveAgentAudioSettings(agentID, models.DefaultVoiceProvider, models.AgentAudioModeResponse)
		stt, serr := models.ResolveAgentAudioSettings(agentID, models.DefaultVoiceProvider, models.AgentAudioModeSTT)
		if rerr != nil || serr != nil {
			if rerr != nil {
				c.AbortWithError(http.StatusInternalServerError, rerr)
				return
			}
			c.AbortWithError(http.StatusInternalServerError, serr)
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"agent_id":          agentID,
			"profile":           nil,
			"resolved_response": response,
			"resolved_stt":      stt,
		})
		return
	}
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	response, rerr := models.ResolveAgentAudioSettings(agentID, models.DefaultVoiceProvider, models.AgentAudioModeResponse)
	stt, serr := models.ResolveAgentAudioSettings(agentID, models.DefaultVoiceProvider, models.AgentAudioModeSTT)
	if rerr != nil || serr != nil {
		if rerr != nil {
			c.AbortWithError(http.StatusInternalServerError, rerr)
			return
		}
		c.AbortWithError(http.StatusInternalServerError, serr)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"agent_id":          agentID,
		"profile":           profile,
		"resolved_response": response,
		"resolved_stt":      stt,
	})
}

func upsertAgentAudioProfile(c *gin.Context) {
	agentID := strings.TrimSpace(c.Param("id"))
	if _, err := models.GetAgentByID(agentID); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "agent not found"})
		return
	}
	var req upsertAgentAudioProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	provider := strings.TrimSpace(req.ProviderName)
	if provider == "" {
		provider = models.DefaultVoiceProvider
	}
	voiceCode := strings.TrimSpace(req.Voice)
	var voiceID *string
	if voiceCode != "" {
		voice, err := models.GetAgentVoiceByProviderAndCode(provider, voiceCode)
		if err == sql.ErrNoRows {
			fallback, ferr := models.GetFallbackAgentVoice(provider)
			if ferr != nil {
				c.AbortWithError(http.StatusInternalServerError, ferr)
				return
			}
			voiceID = &fallback.ID
		} else if err != nil {
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		} else {
			voiceID = &voice.ID
		}
	}

	vibeText := req.VibeText
	if vibeText == nil {
		if existing, err := models.GetAgentAudioProfile(agentID); err == nil && existing != nil {
			vibeText = existing.VibeText
		}
	}

	out, err := models.UpsertAgentAudioProfile(models.UpsertAgentAudioProfileInput{
		AgentID:         agentID,
		ResponseVoiceID: voiceID,
		STTVoiceID:      voiceID,
		VibeText:        vibeText,
	})
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func previewTTS(c *gin.Context) {
	runTTS(c, true)
}
