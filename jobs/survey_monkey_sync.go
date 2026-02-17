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

// SurveyMonkeySyncJob fetches and persists survey responses for a time period.
type SurveyMonkeySyncJob struct {
	Organization string
	Since        time.Time
	Until        *time.Time
}

func (j SurveyMonkeySyncJob) Execute() error {
	organization := strings.TrimSpace(strings.ToLower(j.Organization))
	if organization == "" {
		organization = "default"
	}
	cfg, err := smmodels.GetOrganizationConfig(organization)
	if err == sql.ErrNoRows {
		log.Printf("No SurveyMonkey config found for organization '%s', skipping sync", organization)
		return nil
	}
	if err != nil {
		return err
	}
	if !cfg.IsActive {
		log.Printf("SurveyMonkey config for organization '%s' is inactive, skipping sync", organization)
		return nil
	}

	surveyID := strings.TrimSpace(cfg.SurveyID)
	if surveyID == "" || strings.TrimSpace(cfg.AccessToken) == "" {
		log.Printf("SurveyMonkey config for organization '%s' is incomplete, skipping sync", organization)
		return nil
	}

	since := j.Since
	if since.IsZero() {
		since = time.Now().UTC().Add(-24 * time.Hour)
	}

	log.Printf("Starting SurveyMonkey sync for organization '%s' survey %s since %s", organization, surveyID, since.UTC().Format(time.RFC3339))
	if j.Until != nil {
		log.Printf("SurveyMonkey sync job upper bound: %s", j.Until.UTC().Format(time.RFC3339))
	}

	result, err := surveymonkey.ProcessResponsesWithinPeriod(
		context.Background(),
		surveyID,
		cfg.AccessToken,
		cfg.APIBaseURL,
		since.UTC(),
		j.Until,
	)
	if err != nil {
		return err
	}

	log.Printf("SurveyMonkey sync completed for organization '%s': %d candidate emails", organization, len(result.NewUserEmailCandidates))
	return nil
}

// RunSurveyMonkeySyncOnDemand runs sync immediately and allows custom period.
func RunSurveyMonkeySyncOnDemand(ctx context.Context, organization string, since time.Time, until *time.Time) (surveymonkey.SyncResult, error) {
	organization = strings.TrimSpace(strings.ToLower(organization))
	if organization == "" {
		organization = "default"
	}
	cfg, err := smmodels.GetOrganizationConfig(organization)
	if err != nil {
		return surveymonkey.SyncResult{}, err
	}
	return surveymonkey.ProcessResponsesWithinPeriod(
		ctx,
		strings.TrimSpace(cfg.SurveyID),
		cfg.AccessToken,
		cfg.APIBaseURL,
		since.UTC(),
		until,
	)
}

// ScheduleSurveyMonkeySync schedules daily sync one hour before daily emails.
func ScheduleSurveyMonkeySync(scheduler *Scheduler) error {
	// Run daily at 7 AM UTC (daily user email runs at 8 AM UTC)
	return scheduler.AddJob("0 0 7 * * *", func() {
		if err := WithPgAdvisoryLock(context.Background(), LockSurveyMonkeySync, func() error {
			configs, err := smmodels.ListActiveOrganizationConfigs()
			if err == sql.ErrNoRows {
				log.Println("No active SurveyMonkey organization configs found")
				return nil
			}
			if err != nil {
				return err
			}
			for _, cfg := range configs {
				job := SurveyMonkeySyncJob{
					Organization: cfg.Organization,
					Since:        time.Now().UTC().Add(-24 * time.Hour),
				}
				if err := job.Execute(); err != nil {
					log.Printf("SurveyMonkey sync failed for organization '%s': %v", cfg.Organization, err)
				}
			}
			return nil
		}); err != nil {
			log.Printf("SurveyMonkey sync job failed: %v", err)
		}
	})
}
