package jobs

import (
	"bttb/utils"
	"log"
)

// Job represents a background job interface
type Job interface {
	Execute() error
}

// Global job queue channel
var JobQueue = make(chan Job, 500)

func InitJobQueue() {
	queueSize := utils.CurrentSiteProfile().JobQueueSize
	if queueSize < 1 {
		queueSize = 100
	}
	JobQueue = make(chan Job, queueSize)
}

// ProcessJobs processes jobs from the queue
// Supports different job types: EmailJob, NotificationJob, etc.
// To add a new job type:
// 1. Create a new job file (e.g., cleanup.go)
// 2. Define a struct that implements the Job interface
// 3. Implement the Execute() method
// 4. Add a helper function like SendEmailJob()
func ProcessJobs() {
	for job := range JobQueue {
		if err := job.Execute(); err != nil {
			log.Printf("Job execution failed: %v", err)
		}
	}
}

// SendEmailJob sends an email job to the background queue
func SendEmailJob(to, subject, body string) {
	job := EmailJob{
		To:          to,
		Subject:     subject,
		TextContent: body,
		HTMLContent: "", // No HTML content for simple text emails
	}
	select {
	case JobQueue <- job:
		// Job queued successfully
	default:
		// This log message indicates that the job queue (JobQueue) is full and cannot accept more jobs at the moment.
		// This situation can happen if jobs are being produced (queued) faster than they are being processed.
		// For example, if there are 1000 emails to be sent at the same time, but the JobQueue has a buffer size of only 100,
		// only the first 100 jobs will be queued. The rest (in this case, 900) will be dropped and not processed,
		// because the select's default case is executed when the channel is full.
		// This means some emails will not be sent if the queue is full.
		log.Printf("Job queue is full, dropping email job for: %s", to)
	}
}

// SendEmailJobWithTemplate sends an email job with both HTML and text content from templates
func SendEmailJobWithTemplate(to, subject, textContent, htmlContent string) {
	job := EmailJob{
		To:          to,
		Subject:     subject,
		TextContent: textContent,
		HTMLContent: htmlContent,
	}
	select {
	case JobQueue <- job:
		// Job queued successfully
	default:
		log.Printf("Job queue is full, dropping email job for: %s", to)
	}
}

// SendEmailJobWithAttachment sends an email job with attachments
func SendEmailJobWithAttachment(to, subject, textContent, htmlContent string, attachments []EmailAttachment) {
	job := EmailJob{
		To:          to,
		Subject:     subject,
		TextContent: textContent,
		HTMLContent: htmlContent,
		Attachments: attachments,
	}
	select {
	case JobQueue <- job:
		// Job queued successfully
	default:
		log.Printf("Job queue is full, dropping email job for: %s", to)
	}
}
