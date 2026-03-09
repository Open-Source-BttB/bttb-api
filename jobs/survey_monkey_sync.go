package jobs

import (
	"context"
	"log"
	"strings"
	"time"

	surveymonkey "bttb/integrations/survey-monkey"
	smmodels "bttb/integrations/survey-monkey/models"
)

// RunSurveyMonkeySyncOnDemand runs sync for a single survey using one credential.
func RunSurveyMonkeySyncOnDemand(ctx context.Context, credentialID int64, surveyID string, since time.Time, until *time.Time) (surveymonkey.SyncResult, error) {
	cfg, err := smmodels.GetCredentialByID(credentialID)
	if err != nil {
		return surveymonkey.SyncResult{}, err
	}
	if !cfg.IsActive || strings.TrimSpace(cfg.AccessToken) == "" || cfg.LastVerifiedAt == nil || strings.TrimSpace(cfg.LastVerifyErr) != "" {
		log.Printf("SurveyMonkey credential %d inactive/unverified/missing token, skipping sync", credentialID)
		return surveymonkey.SyncResult{}, nil
	}
	surveyID = strings.TrimSpace(surveyID)
	if surveyID == "" {
		return surveymonkey.SyncResult{}, nil
	}
	return surveymonkey.ProcessResponsesWithinPeriod(
		ctx,
		surveyID,
		cfg.AccessToken,
		cfg.APIBaseURL,
		since.UTC(),
		until,
	)
}

// RunSurveyMonkeySyncOnce runs the same logic as the cron: for each agent link that has credential_id, sync that survey (with advisory lock).
// Uses per-agent credentials from sm_credentials via sm_surveys_to_agent. Links without credential_id are skipped.
// Returns the number of surveys synced and any error from the lock or link list.
func RunSurveyMonkeySyncOnce(ctx context.Context) (synced int, err error) {
	err = WithPgAdvisoryLock(ctx, LockSurveyMonkeySync, func() error {
		links, err := smmodels.ListAgentSurveyLinksForSync()
		if err != nil {
			return err
		}
		if len(links) == 0 {
			log.Println("No agent links with active credentials, skipping sync")
			return nil
		}

		since := time.Now().UTC().Add(-24 * time.Hour)
		for _, link := range links {
			link.SurveyID = strings.TrimSpace(link.SurveyID)
			if link.SurveyID == "" {
				continue
			}
			log.Printf("Starting SurveyMonkey sync for agent %s survey %s since %s", link.AgentID, link.SurveyID, since.Format(time.RFC3339))
			_, jobErr := surveymonkey.ProcessResponsesWithinPeriod(
				ctx,
				link.SurveyID,
				link.AccessToken,
				link.APIBaseURL,
				since,
				nil,
			)
			if jobErr != nil {
				log.Printf("SurveyMonkey sync failed for agent %s survey %s: %v", link.AgentID, link.SurveyID, jobErr)
				continue
			}
			synced++
		}
		return nil
	})
	return synced, err
}

// ScheduleSurveyMonkeySync schedules daily sync one hour before daily emails.
// Uses per-agent credentials from sm_credentials (see RunSurveyMonkeySyncOnce).
func ScheduleSurveyMonkeySync(scheduler *Scheduler) error {
	// Run daily at 7 AM UTC (daily user email runs at 8 AM UTC)
	return scheduler.AddJob("0 0 7 * * *", func() {
		if _, err := RunSurveyMonkeySyncOnce(context.Background()); err != nil {
			log.Printf("SurveyMonkey sync job failed: %v", err)
		}
	})
}
