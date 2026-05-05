// Package email_links provides shared helpers for building per-recipient magic
// links used by the daily email job and by email-campaign rendering. It exists to
// avoid duplicating link/redirect-path logic across packages and to keep both
// flows in sync (same redirect paths, same link shape).
package email_links

import (
	smmodels "bttb/integrations/survey-monkey/models"
	"bttb/models"
	"bttb/templates"
	"bttb/utils"
	"encoding/json"
	"net/url"
	"strings"
	"time"
)

// magicLinkHashLength is the byte length passed to utils.GenerateHash for
// magic-link tokens. Keep in sync across all email flows.
const magicLinkHashLength = 32

// NewMagicLinkHash builds a populated *models.EmailHash with a fresh random
// hash, the recipient email, and the standard magic-link expiry. It does NOT
// persist the row; the caller must call .Save() (directly, or via a
// test-injectable wrapper) after optionally setting AcquisitionSource /
// AcquisitionMetadata. Centralising this avoids drift between the daily email
// job and email-campaign rendering.
func NewMagicLinkHash(email string) (*models.EmailHash, error) {
	h, err := utils.GenerateHash(magicLinkHashLength)
	if err != nil {
		return nil, err
	}
	return &models.EmailHash{
		Email:     email,
		Hash:      h,
		ExpiresAt: time.Now().Add(time.Duration(templates.EXPIRATION_TIME_HOURS) * time.Hour),
	}, nil
}

// AgentRedirectPath returns the per-agent redirect path used in magic links
// (e.g. "/agents/<id>"). Falls back to "/agents" when id is empty.
func AgentRedirectPath(agentID string) string {
	id := strings.TrimSpace(agentID)
	if id == "" {
		return "/agents"
	}
	return "/agents/" + url.PathEscape(id)
}

// BuildAgentTemplateLinks builds magic-link buttons for the recipient's own agents.
// hash is a one-time magic-link hash; appUrlApi is the public API base URL.
func BuildAgentTemplateLinks(hash, appUrlApi string, agents []models.Agent) []templates.AgentLink {
	links := make([]templates.AgentLink, 0, len(agents))
	for _, a := range agents {
		links = append(links, templates.AgentLink{
			Name: a.Name,
			URL:  utils.GenerateMagicLinkWithRedirect(hash, appUrlApi, AgentRedirectPath(a.ID)),
		})
	}
	return links
}

// BuildInteractedAgentTemplateLinks builds magic-link buttons for the recipient's
// recent agent interactions.
func BuildInteractedAgentTemplateLinks(hash, appUrlApi string, interactions []models.AgentInteraction) []templates.AgentLink {
	links := make([]templates.AgentLink, 0, len(interactions))
	for _, ia := range interactions {
		links = append(links, templates.AgentLink{
			Name: ia.Agent.Name,
			URL:  utils.GenerateMagicLinkWithRedirect(hash, appUrlApi, AgentRedirectPath(ia.Agent.ID)),
		})
	}
	return links
}

const surveyRecommendationsPath = "/survey-recommendations"

// AcquisitionSourceSurveyMonkey matches the acquisition_source value used for
// SurveyMonkey-driven emails.
const AcquisitionSourceSurveyMonkey = "survey_monkey"

// SurveyRecommendationRedirectPath builds the redirect path for a survey
// recommendation (e.g. "/survey-recommendations?agent_id=<id>").
func SurveyRecommendationRedirectPath(agentID string) string {
	v := url.Values{}
	if id := strings.TrimSpace(agentID); id != "" {
		v.Set("agent_id", id)
	}
	q := v.Encode()
	if q == "" {
		return surveyRecommendationsPath
	}
	return surveyRecommendationsPath + "?" + q
}

// SurveyRecommendationLink holds a rendered survey link with the associated
// agent and survey IDs (the caller may need them for acquisition metadata).
type SurveyRecommendationLink struct {
	Label      string
	URL        string
	AgentID    string
	SurveyID   string
	ResponseID string
}

// BuildSurveyRecommendationLinks builds magic-link buttons for the recipient's
// survey recommendations. This is the shared equivalent of buildRecommendationLinks
// in the daily email job.
func BuildSurveyRecommendationLinks(hash, appUrlApi string, details []smmodels.SurveyResponseCandidate, surveyAgentLinks map[string][]smmodels.SurveyAgentLink) []SurveyRecommendationLink {
	links := make([]SurveyRecommendationLink, 0)
	for _, detail := range details {
		agentLinks := surveyAgentLinks[detail.SurveyID]
		for _, al := range agentLinks {
			label := strings.TrimSpace(al.ButtonLabel)
			if label == "" {
				label = "View Results"
			}
			links = append(links, SurveyRecommendationLink{
				Label:      label,
				URL:        utils.GenerateMagicLinkWithRedirect(hash, appUrlApi, SurveyRecommendationRedirectPath(al.AgentID)),
				AgentID:    al.AgentID,
				SurveyID:   detail.SurveyID,
				ResponseID: detail.ResponseID,
			})
		}
	}
	return links
}

// BuildSurveyMonkeyAcquisitionMetadata produces the canonical acquisition_metadata
// payload used when we attribute a magic-link hash or a pending user to a
// SurveyMonkey response.
func BuildSurveyMonkeyAcquisitionMetadata(surveyID string, responseID string, surveyName string, agentID string, capturedAt string) json.RawMessage {
	payload := map[string]string{}
	if strings.TrimSpace(surveyID) != "" {
		payload["survey_id"] = strings.TrimSpace(surveyID)
	}
	if strings.TrimSpace(responseID) != "" {
		payload["response_id"] = strings.TrimSpace(responseID)
	}
	if strings.TrimSpace(surveyName) != "" {
		payload["survey_name"] = strings.TrimSpace(surveyName)
	}
	if strings.TrimSpace(agentID) != "" {
		payload["agent_id"] = strings.TrimSpace(agentID)
	}
	if strings.TrimSpace(capturedAt) != "" {
		payload["captured_at"] = strings.TrimSpace(capturedAt)
	}
	if len(payload) == 0 {
		return nil
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return nil
	}
	return raw
}
