package jobs

import (
	"context"
	"database/sql"
	"log"
	"strings"
	"time"

	surveymonkey "bttb/integrations/survey-monkey"
	smmodels "bttb/integrations/survey-monkey/models"
)

// SurveyMonkeySyncJob fetches and persists survey definition and responses for a survey (survey ID from sm_surveys_to_agent).
// Config is passed in from the scheduler so the org config is loaded once; when nil, Execute uses default organization.
type SurveyMonkeySyncJob struct {
	SurveyID string
	Since    time.Time
	Until    *time.Time
	Config   *smmodels.OrganizationConfig
}

func (j SurveyMonkeySyncJob) Execute() error {
	cfg := j.Config
	if cfg == nil {
		return nil
	}
	surveyID := j.SurveyID
	if surveyID == "" || strings.TrimSpace(cfg.AccessToken) == "" {
		log.Printf("SurveyMonkey sync skipped: missing survey_id or access_token for '%s'", cfg.Organization)
		return nil
	}

	orgName := cfg.Organization
	log.Printf("Starting SurveyMonkey sync for '%s' survey %s since %s", orgName, surveyID, j.Since.UTC().Format(time.RFC3339))
	if j.Until != nil {
		log.Printf("SurveyMonkey sync job upper bound: %s", j.Until.UTC().Format(time.RFC3339))
	}

	result, err := surveymonkey.ProcessResponsesWithinPeriod(
		context.Background(),
		surveyID,
		cfg.AccessToken,
		cfg.APIBaseURL,
		j.Since.UTC(),
		j.Until,
	)
	if err != nil {
		return err
	}

	log.Printf("SurveyMonkey sync completed for '%s' survey %s: %d candidate emails", orgName, surveyID, len(result.NewUserEmailCandidates))
	return nil
}

// RunSurveyMonkeySyncOnDemand runs sync for a single survey immediately (survey_id from sm_surveys_to_agent or caller).
func RunSurveyMonkeySyncOnDemand(ctx context.Context, organization string, surveyID string, since time.Time, until *time.Time) (surveymonkey.SyncResult, error) {
	cfg, err := smmodels.GetOrganizationConfig(organization)
	if err == sql.ErrNoRows {
		log.Printf("No SurveyMonkey config for '%s', skipping sync", organization)
		return surveymonkey.SyncResult{}, err
	}
	if err != nil {
		return surveymonkey.SyncResult{}, err
	}
	if !cfg.IsActive || strings.TrimSpace(cfg.AccessToken) == "" {
		log.Printf("SurveyMonkey '%s' config inactive or missing token, skipping sync", organization)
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

// RunSurveyMonkeySyncOnce runs the same logic as the cron: default org config, all survey IDs from sm_surveys_to_agent, sync each (with advisory lock).
// Returns the number of surveys synced and any error from the lock or config/survey list.
func RunSurveyMonkeySyncOnce(ctx context.Context) (synced int, err error) {
	err = WithPgAdvisoryLock(ctx, LockSurveyMonkeySync, func() error {
		cfg, err := smmodels.GetOrganizationConfig("default")
		if err == sql.ErrNoRows {
			log.Println("No SurveyMonkey config for default, skipping sync")
			return nil
		}
		if err != nil {
			return err
		}
		if !cfg.IsActive || strings.TrimSpace(cfg.AccessToken) == "" {
			log.Println("SurveyMonkey default config inactive or missing token, skipping sync")
			return nil
		}

		surveyIDs, err := smmodels.ListSurveyIDsFromAgentAssociations()
		if err != nil {
			return err
		}
		if len(surveyIDs) == 0 {
			log.Println("No survey IDs in sm_surveys_to_agent, skipping SurveyMonkey sync")
			return nil
		}

		since := time.Now().UTC().Add(-24 * time.Hour)
		for _, surveyID := range surveyIDs {
			surveyID = strings.TrimSpace(surveyID)
			if surveyID == "" {
				continue
			}
			job := SurveyMonkeySyncJob{
				SurveyID: surveyID,
				Since:    since,
				Config:   cfg,
			}
			if jobErr := job.Execute(); jobErr != nil {
				log.Printf("SurveyMonkey sync failed for survey %s: %v", surveyID, jobErr)
				continue
			}
			synced++
		}
		return nil
	})
	return synced, err
}

// ScheduleSurveyMonkeySync schedules daily sync one hour before daily emails.
// Uses default organization config (loaded once). Survey IDs come only from sm_surveys_to_agent.
func ScheduleSurveyMonkeySync(scheduler *Scheduler) error {
	// Run daily at 7 AM UTC (daily user email runs at 8 AM UTC)
	return scheduler.AddJob("0 0 7 * * *", func() {
		if _, err := RunSurveyMonkeySyncOnce(context.Background()); err != nil {
			log.Printf("SurveyMonkey sync job failed: %v", err)
		}
	})
}
