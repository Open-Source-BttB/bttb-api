package email_render

import (
	smmodels "bttb/integrations/survey-monkey/models"
	"bttb/models"
	"bttb/services/email_links"
	"bttb/templates"
	"bttb/utils"
	"context"
	"errors"
	"html"
	"log"
	"strings"
	"sync"
	"time"
)

// renderState carries per-render shared state across blocks. It is created once
// in renderEmail and threaded through renderBlock/renderPredefined so multiple
// predefined blocks for the same recipient can reuse a single magic-link hash
// (one DB write) and a single own-agents fetch (one DB read).
type renderState struct {
	user           *models.User
	recipientEmail string // used for magic links when user is nil (e.g. manual campaign recipients)
	appUrlApi      string
	disableCache   bool

	hashOnce sync.Once
	emailHash *models.EmailHash
	hashErr   error

	hashSaveOnce sync.Once
	hashSaveErr  error

	ownAgentsOnce sync.Once
	ownAgents     []models.Agent
	ownAgentsErr  error

	surveyOnce       sync.Once
	surveyDetails    []smmodels.SurveyResponseCandidate
	surveyAgentLinks map[string][]smmodels.SurveyAgentLink
	surveyErr        error
}

func newRenderState(user *models.User, recipientEmail string, opts RenderOptions) *renderState {
	return &renderState{
		user:           user,
		recipientEmail: strings.TrimSpace(recipientEmail),
		appUrlApi:      strings.TrimSpace(utils.GetEnv("APP_URL_API", "")),
		disableCache:   opts.DisableCache,
	}
}

func (r *renderState) recipientEmailForMagicLink() string {
	if r.user != nil && strings.TrimSpace(r.user.Email) != "" {
		return strings.TrimSpace(r.user.Email)
	}
	return strings.TrimSpace(r.recipientEmail)
}

// EmailHash returns a not-yet-persisted EmailHash for this recipient (lazily generated).
// Hash creation is delegated to
// email_links.NewMagicLinkHash so the daily email job and campaign renderer
// stay in sync.
func (r *renderState) EmailHash() (*models.EmailHash, error) {
	r.hashOnce.Do(func() {
		emailAddr := r.recipientEmailForMagicLink()
		if emailAddr == "" {
			r.hashErr = errors.New("no recipient email for magic link hash")
			return
		}
		eh, err := email_links.NewMagicLinkHash(emailAddr)
		if err != nil {
			r.hashErr = err
			return
		}
		r.emailHash = eh
	})
	return r.emailHash, r.hashErr
}

// SaveEmailHash persists the EmailHash once. Callers may set AcquisitionSource /
// AcquisitionMetadata on the returned *models.EmailHash before saving.
func (r *renderState) SaveEmailHash() error {
	r.hashSaveOnce.Do(func() {
		if r.emailHash == nil {
			r.hashSaveErr = errors.New("no email hash to save")
			return
		}
		r.hashSaveErr = r.emailHash.Save()
	})
	return r.hashSaveErr
}

// MagicLinkHash returns the hash string for this recipient, ensuring it is persisted.
func (r *renderState) MagicLinkHash() (string, error) {
	eh, err := r.EmailHash()
	if err != nil {
		return "", err
	}
	if err := r.SaveEmailHash(); err != nil {
		return "", err
	}
	return eh.Hash, nil
}

// OwnAgents returns the recipient's own agents (cached for this render).
func (r *renderState) OwnAgents() ([]models.Agent, error) {
	r.ownAgentsOnce.Do(func() {
		if r.user == nil {
			return
		}
		agents, err := models.ListAgentsFiltered(r.user.ID, false, false, true, false, 50)
		if err != nil {
			r.ownAgentsErr = err
			return
		}
		r.ownAgents = agents
	})
	return r.ownAgents, r.ownAgentsErr
}

// SurveyData returns the recipient's survey responses and associated agent links
// (lazily loaded and cached for this render). The daily email loads this
// per-batch; campaign rendering loads per-user on demand.
func (r *renderState) SurveyData() ([]smmodels.SurveyResponseCandidate, map[string][]smmodels.SurveyAgentLink, error) {
	r.surveyOnce.Do(func() {
		if r.user == nil {
			return
		}
		email := strings.ToLower(strings.TrimSpace(r.user.Email))
		if email == "" {
			return
		}
		detailsMap, err := smmodels.GetSurveyResponsesByEmails([]string{email})
		if err != nil {
			r.surveyErr = err
			return
		}
		r.surveyDetails = detailsMap[email]
		if len(r.surveyDetails) == 0 {
			return
		}
		surveyIDs := make([]string, 0, len(r.surveyDetails))
		seen := map[string]bool{}
		for _, d := range r.surveyDetails {
			id := strings.TrimSpace(d.SurveyID)
			if id != "" && !seen[id] {
				seen[id] = true
				surveyIDs = append(surveyIDs, id)
			}
		}
		if len(surveyIDs) > 0 {
			r.surveyAgentLinks, r.surveyErr = smmodels.ListSurveyAgentLinksBySurveyIDs(surveyIDs)
		}
	})
	return r.surveyDetails, r.surveyAgentLinks, r.surveyErr
}

func renderSurveyRecommendations(_ context.Context, user *models.User, rs *renderState) string {
	if user == nil || rs == nil || rs.appUrlApi == "" {
		return ""
	}
	details, agentLinks, err := rs.SurveyData()
	if err != nil {
		log.Printf("renderSurveyRecommendations: survey data load failed for %s: %v", user.ID, err)
		return ""
	}
	if len(details) == 0 {
		return ""
	}
	eh, err := rs.EmailHash()
	if err != nil {
		log.Printf("renderSurveyRecommendations: magic link hash failed for %s: %v", user.ID, err)
		return ""
	}
	links := email_links.BuildSurveyRecommendationLinks(eh.Hash, rs.appUrlApi, details, agentLinks)
	if len(links) == 0 {
		return ""
	}

	// Ensure the persisted EmailHash carries SurveyMonkey attribution when the
	// rendered email contains SurveyMonkey recommendation links.
	source := email_links.AcquisitionSourceSurveyMonkey
	eh.AcquisitionSource = &source
	first := details[0]
	capturedAt := ""
	if !first.CapturedAt.IsZero() {
		capturedAt = first.CapturedAt.UTC().Format(time.RFC3339)
	}
	firstLink := links[0]
	eh.AcquisitionMetadata = email_links.BuildSurveyMonkeyAcquisitionMetadata(first.SurveyID, first.ResponseID, first.SurveyName, firstLink.AgentID, capturedAt)

	if err := rs.SaveEmailHash(); err != nil {
		log.Printf("renderSurveyRecommendations: failed to save email hash for %s: %v", user.ID, err)
		return ""
	}

	agentLinkSlice := make([]templates.AgentLink, 0, len(links))
	for _, l := range links {
		agentLinkSlice = append(agentLinkSlice, templates.AgentLink{Name: l.Label, URL: l.URL})
	}
	intro := "Click the links below to view recommendations from the Christian Analyst based on the survey data we have."
	if len(links) == 1 {
		intro = "Click the link below to view recommendations from the Christian Analyst based on the survey data we have."
	}
	return renderAgentsListHTML("", intro, agentLinkSlice)
}

func renderMyAgents(_ context.Context, user *models.User, rs *renderState) string {
	if user == nil || rs == nil || rs.appUrlApi == "" {
		return ""
	}
	agents, err := rs.OwnAgents()
	if err != nil {
		log.Printf("renderMyAgents: load own agents failed for %s: %v", user.ID, err)
		return ""
	}
	if len(agents) == 0 {
		return ""
	}
	hash, err := rs.MagicLinkHash()
	if err != nil {
		log.Printf("renderMyAgents: magic link hash failed for %s: %v", user.ID, err)
		return ""
	}
	return renderAgentsListHTML("Your Agents", "", email_links.BuildAgentTemplateLinks(hash, rs.appUrlApi, agents))
}

func renderInteractedAgents(_ context.Context, user *models.User, rs *renderState) string {
	if user == nil || rs == nil || rs.appUrlApi == "" {
		return ""
	}
	own, ownErr := rs.OwnAgents()
	if ownErr != nil {
		// Fall through with no own ids; we still try to fetch interactions.
		log.Printf("renderInteractedAgents: load own agents failed for %s: %v", user.ID, ownErr)
		own = nil
	}
	ownIDs := make([]string, 0, len(own))
	for _, a := range own {
		ownIDs = append(ownIDs, a.ID)
	}
	interactions, err := models.GetAgentInteractionsForUser(user.ID, ownIDs)
	if err != nil {
		log.Printf("renderInteractedAgents: GetAgentInteractionsForUser failed for %s: %v", user.ID, err)
		return ""
	}
	if len(interactions) == 0 {
		return ""
	}
	hash, err := rs.MagicLinkHash()
	if err != nil {
		log.Printf("renderInteractedAgents: magic link hash failed for %s: %v", user.ID, err)
		return ""
	}
	return renderAgentsListHTML("Agents You Interacted With", "", email_links.BuildInteractedAgentTemplateLinks(hash, rs.appUrlApi, interactions))
}

// renderAgentsListHTML mirrors the visual style of the daily email's agent
// sections (optional bold heading + optional intro paragraph + colored, underlined links).
// title and intro should be plain text (escaped); leave title empty to omit the heading.
func renderAgentsListHTML(title string, intro string, links []templates.AgentLink) string {
	if len(links) == 0 {
		return ""
	}
	primaryColor := utils.CurrentSiteProfile().PrimaryColor
	if strings.TrimSpace(primaryColor) == "" {
		primaryColor = "#2563eb"
	}

	var b strings.Builder
	b.WriteString(`<div style="margin:20px 0; text-align:left;">`)
	if strings.TrimSpace(title) != "" {
		b.WriteString(`<p style="margin:0 0 10px 0; font-size:16px; line-height:24px; color:#000000; font-weight:bold;">`)
		b.WriteString(html.EscapeString(strings.TrimSpace(title)))
		b.WriteString(`</p>`)
	}
	if strings.TrimSpace(intro) != "" {
		b.WriteString(`<p style="margin:0 0 16px 0; font-size:16px; line-height:24px; color:#000000; text-align:left;">`)
		b.WriteString(html.EscapeString(strings.TrimSpace(intro)))
		b.WriteString(`</p>`)
	}
	for _, l := range links {
		b.WriteString(`<div style="margin:8px 0 0 0;"><a href="`)
		b.WriteString(html.EscapeString(l.URL))
		b.WriteString(`" style="color:`)
		b.WriteString(primaryColor)
		b.WriteString(`; text-decoration:underline; font-weight:bold;">`)
		b.WriteString(html.EscapeString(l.Name))
		b.WriteString(`</a></div>`)
	}
	b.WriteString(`</div>`)
	return b.String()
}
