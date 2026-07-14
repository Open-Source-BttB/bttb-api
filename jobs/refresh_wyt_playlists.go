package jobs

import (
	"context"
	"fmt"
	"log"
	"time"
)

// RefreshWytPlaylistFn is set by the routes package to avoid an import cycle
// (jobs -> services -> jobs). It refreshes the YouTube playlist for the workout
// on the given day.
var RefreshWytPlaylistFn func(day time.Time) error

// runWytPlaylistRefresh resolves the active day in Central Time and invokes the
// registered refresh function under an advisory lock. Shared by the production
// and test schedulers.
func runWytPlaylistRefresh() {
	if err := WithPgAdvisoryLock(context.Background(), LockWytPlaylistRefresh, func() error {
		if RefreshWytPlaylistFn == nil {
			log.Println("[WYT-REFRESH] refresh function not registered, skipping")
			return nil
		}
		loc, err := time.LoadLocation("America/Chicago")
		if err != nil {
			return fmt.Errorf("load timezone: %w", err)
		}
		// Midnight-UTC of the current CT calendar date, matching how workout days
		// are stored and queried elsewhere (see routes.getWorkoutForDay).
		day, err := time.Parse("2006-01-02", time.Now().In(loc).Format("2006-01-02"))
		if err != nil {
			return fmt.Errorf("parse day: %w", err)
		}
		return RefreshWytPlaylistFn(day)
	}); err != nil {
		log.Printf("[WYT-REFRESH] job failed: %v", err)
	}
}

// ScheduleWytPlaylistRefresh registers the hourly playlist refresh job.
// Runs at 1 minute past every hour in America/Chicago (first run 00:01 CT).
func ScheduleWytPlaylistRefresh(scheduler *Scheduler) error {
	return scheduler.AddJob("CRON_TZ=America/Chicago 0 1 * * * *", runWytPlaylistRefresh)
}

// ScheduleWytPlaylistRefreshTest registers a one-shot test run ~1 minute from now.
func ScheduleWytPlaylistRefreshTest(scheduler *Scheduler) error {
	runTime := time.Now().Add(1 * time.Minute)
	cronExpr := fmt.Sprintf("0 %d %d %d %d *", runTime.Minute(), runTime.Hour(), runTime.Day(), int(runTime.Month()))
	return scheduler.AddJob(cronExpr, runWytPlaylistRefresh)
}
