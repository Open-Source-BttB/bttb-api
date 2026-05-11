package email_render

import (
	"bttb/models"
	"testing"
)

func TestStripToText(t *testing.T) {
	in := "<html><body><h1>Hello</h1><p>World</p></body></html>"
	out := StripToText(in)
	if out != "Hello World" {
		t.Fatalf("got %q", out)
	}
}

func TestRenderPreview_DoesNotError(t *testing.T) {
	p := models.EmailItemPayload{
		Name:    "Test",
		Subject: "Subject",
		Recipients: models.EmailRecipients{
			Mode:   models.RecipientModeManual,
			Emails: []string{"a@b.co"},
		},
		Blocks: []models.EmailBlock{
			[]byte(`{"type":"text","id":"b1","content":"Hi"}`),
			[]byte(`{"type":"predefined","id":"b2","templateKey":"` + TemplateKeyAIPersonalizedGreeting + `"}`),
		},
		Schedule: models.EmailSchedule{Type: models.ScheduleTypeNone},
	}
	html, err := RenderPreview(p)
	if err != nil {
		t.Fatal(err)
	}
	if html == "" {
		t.Fatalf("expected html")
	}
}
