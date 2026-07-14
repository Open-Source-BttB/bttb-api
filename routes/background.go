package routes

import (
	"bttb/integrations/email-reports/ingest"
	"context"
	"log"
	"os"

	"bttb/jobs"
)

// InitBackgroundServices initializes background services (job processor, cron scheduler)
// and registers production jobs. Test jobs are registered separately and only in dev.
func InitBackgroundServices() {
	go jobs.ProcessJobs()
	ingest.StartDefault()
	if err := jobs.InitTrackedInternalEmails(context.Background()); err != nil {
		log.Printf("Background: failed to seed internal tracked emails: %v", err)
	}

	jobs.RefreshWytPlaylistFn = refreshWytPlaylistForDay

	jobs.InitScheduler()
	scheduler := jobs.GetScheduler()

	scheduleProductionJobs(scheduler)
	scheduleTestJobs(scheduler)

	scheduler.Start()
}

// scheduleProductionJobs registers cron jobs that run in all environments.
func scheduleProductionJobs(scheduler *jobs.Scheduler) {
	if err := jobs.ScheduleSurveyMonkeySync(scheduler); err != nil {
		panic("Failed to schedule SurveyMonkey sync job: " + err.Error())
	}
	// Default daily email: always scheduled. At execute time the job no-ops if
	// APP_DISABLE_DEFAULT_DAILY is set, or if any admin email campaign flagged as
	// daily (`is_daily_email = TRUE`) fires today; in that case the campaign-driven
	// daily (via the dispatcher) takes its place. Multiple campaigns may be flagged
	// daily, and any one firing today suppresses this default.
	if err := jobs.ScheduleDailyUserEmail(scheduler); err != nil {
		panic("Failed to schedule daily user email job: " + err.Error())
	}
	if err := jobs.ScheduleDailyUserReportCSVEmail(scheduler); err != nil {
		panic("Failed to schedule daily user report CSV email job: " + err.Error())
	}

	if err := jobs.ScheduleEmailDispatcher(scheduler); err != nil {
		panic("Failed to schedule email dispatcher job: " + err.Error())
	}
	if err := jobs.ScheduleEmailOutbox(scheduler); err != nil {
		panic("Failed to schedule email outbox job: " + err.Error())
	}
	if err := jobs.ScheduleWytPlaylistRefresh(scheduler); err != nil {
		panic("Failed to schedule WYT playlist refresh job: " + err.Error())
	}
	// if err := jobs.ScheduleGuestDataCleanup(scheduler); err != nil {
	// 	panic("Failed to schedule guest data cleanup job: " + err.Error())
	// }

	// Optional production jobs (uncomment if needed)
	// if err := jobs.ScheduleAdminDigestEmail(scheduler); err != nil {
	// 	panic("Failed to schedule admin digest email job: " + err.Error())
	// }
}

// scheduleTestJobs registers test/dev-only scheduled jobs.
// Only runs when APP_ENV != "production". All entries are commented by default;
// uncomment the one you want to test, then restart the server.
func scheduleTestJobs(scheduler *jobs.Scheduler) {
	if os.Getenv("APP_ENV") == "production" {
		return
	}
	log.Println("Background: test jobs available (uncomment in scheduleTestJobs to run one); restart server after change.")

	// Uncomment one (or more) of the lines below to run that job on its test schedule (e.g. once in ~1 min). Restart server after changing.
	// if err := jobs.ScheduleDailyUserEmailTest(scheduler); err != nil {
	// 	log.Printf("Failed to schedule daily user email test job: %v", err)
	// }
	// if err := jobs.ScheduleDailyUserReportCSVEmailTest(scheduler); err != nil {
	// 	log.Printf("Failed to schedule daily user report CSV email test job: %v", err)
	// }
	// if err := jobs.ScheduleAdminDigestEmailTest(scheduler); err != nil {
	// 	log.Printf("Failed to schedule admin digest email test job: %v", err)
	// }
	// if err := jobs.ScheduleAdminDigestCSVEmailTest(scheduler); err != nil {
	// 	log.Printf("Failed to schedule admin digest CSV email test: %v", err)
	// }
	// if err := jobs.ScheduleWytPlaylistRefreshTest(scheduler); err != nil {
	// 	log.Printf("Failed to schedule WYT playlist refresh test job: %v", err)
	// }
}
