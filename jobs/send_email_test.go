package jobs

import (
	"testing"
)

// TestEmailConfig tests email configuration loading
func TestEmailConfig(t *testing.T) {
	config := GetEmailConfig()

	if config.Driver == "" {
		t.Error("Expected driver to be set")
	}

	if config.FromAddress == "" {
		t.Error("Expected from address to be set")
	}

	if config.FromName == "" {
		t.Error("Expected from name to be set")
	}
}

// TestEmailJobCreation tests that EmailJob struct is created correctly
func TestEmailJobCreation(t *testing.T) {
	job := EmailJob{
		To:          "test@example.com",
		Subject:     "Test Subject",
		TextContent: "Test body content",
		HTMLContent: "<h1>Test HTML</h1>",
	}

	if job.To != "test@example.com" {
		t.Errorf("Expected To to be 'test@example.com', got '%s'", job.To)
	}

	if job.Subject != "Test Subject" {
		t.Errorf("Expected Subject to be 'Test Subject', got '%s'", job.Subject)
	}

	if job.TextContent != "Test body content" {
		t.Errorf("Expected TextContent to be 'Test body content', got '%s'", job.TextContent)
	}

	if job.HTMLContent != "<h1>Test HTML</h1>" {
		t.Errorf("Expected HTMLContent to be '<h1>Test HTML</h1>', got '%s'", job.HTMLContent)
	}
}

// TestSendEmailJobQueue tests that jobs can be queued (without processing)
func TestSendEmailJobQueue(t *testing.T) {
	// Test that SendEmailJob doesn't panic and queues jobs properly
	// In a real scenario, you'd want to test the queue length or use a mock

	defer func() {
		if r := recover(); r != nil {
			t.Errorf("SendEmailJob panicked: %v", r)
		}
	}()

	// This should not panic
	SendEmailJob("test@example.com", "Test Email", "Test body")
}

// TestSendEmailJobWithTemplate tests template job queuing
func TestSendEmailJobWithTemplate(t *testing.T) {
	// Test that SendEmailJobWithTemplate doesn't panic and queues jobs properly

	defer func() {
		if r := recover(); r != nil {
			t.Errorf("SendEmailJobWithTemplate panicked: %v", r)
		}
	}()

	// This should not panic
	SendEmailJobWithTemplate("test@example.com", "Template Test", "Plain text", "<h1>HTML content</h1>")
}
