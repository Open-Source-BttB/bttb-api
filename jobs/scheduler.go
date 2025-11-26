package jobs

import (
	"log"

	"github.com/robfig/cron/v3"
)

// Global scheduler instance
var scheduler *Scheduler

// Scheduler wraps cron.Cron and manages scheduled jobs
type Scheduler struct {
	cron *cron.Cron
}

// NewScheduler creates a new scheduler instance
func NewScheduler() *Scheduler {
	return &Scheduler{
		cron: cron.New(cron.WithSeconds()),
	}
}

// Start begins the cron scheduler
func (s *Scheduler) Start() {
	log.Println("Starting cron scheduler...")
	s.cron.Start()
	log.Println("Cron scheduler started")
}

// Stop gracefully stops the cron scheduler
func (s *Scheduler) Stop() {
	log.Println("Stopping cron scheduler...")
	ctx := s.cron.Stop()
	<-ctx.Done()
	log.Println("Cron scheduler stopped")
}

// AddJob adds a cron job with the given schedule and function
func (s *Scheduler) AddJob(schedule string, job func()) error {
	_, err := s.cron.AddFunc(schedule, job)
	if err != nil {
		log.Printf("Failed to add cron job with schedule '%s': %v", schedule, err)
		return err
	}
	log.Printf("Added cron job with schedule: %s", schedule)
	return nil
}

// InitScheduler initializes the global scheduler instance
func InitScheduler() {
	if scheduler != nil {
		log.Println("Scheduler already initialized")
		return
	}
	scheduler = NewScheduler()
}

// GetScheduler returns the global scheduler instance
func GetScheduler() *Scheduler {
	return scheduler
}
