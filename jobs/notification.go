package jobs

import (
	"log"
)

// NotificationJob represents a notification to be sent in the background
type NotificationJob struct {
	UserID  int
	Message string
	Type    string // "email", "push", "sms", etc.
}

// Execute implements the Job interface for NotificationJob
func (j NotificationJob) Execute() error {
	log.Printf("Would send %s notification to user %d: %s", j.Type, j.UserID, j.Message)

	// TODO: Implement actual notification sending logic here
	// switch j.Type {
	// case "email":
	//     return SendEmail(EmailJob{To: getUserEmail(j.UserID), Subject: "Notification", Body: j.Message})
	// case "push":
	//     return SendPushNotification(j.UserID, j.Message)
	// case "sms":
	//     return SendSMS(getUserPhone(j.UserID), j.Message)
	// }

	return nil
}

// SendNotificationJob sends a notification job to the background queue
func SendNotificationJob(userID int, message, notificationType string) {
	job := NotificationJob{
		UserID:  userID,
		Message: message,
		Type:    notificationType,
	}
	JobQueue <- job
}
