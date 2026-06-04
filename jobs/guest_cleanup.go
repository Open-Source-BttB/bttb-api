package jobs

import (
	"bttb/models"
	"bttb/utils"
	"log"
	"time"
)

// RunGuestDataCleanup deletes expired guest sessions and old guest conversations.
func RunGuestDataCleanup() {
	cutoff := time.Now().UTC().Add(-utils.GuestPurgeAfter())
	sessions, conversations, err := models.PurgeExpiredGuestData(cutoff)
	if err != nil {
		log.Printf("Guest cleanup failed: %v", err)
		return
	}
	if sessions > 0 || conversations > 0 {
		log.Printf("Guest cleanup: removed %d sessions, %d conversations", sessions, conversations)
	}
}

// ScheduleGuestDataCleanup registers a daily cleanup job.
func ScheduleGuestDataCleanup(scheduler *Scheduler) error {
	return scheduler.AddJob("0 30 4 * * *", RunGuestDataCleanup)
}
