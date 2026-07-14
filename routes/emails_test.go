package routes

import (
	"bttb/models"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestParseDuplicateExclusions(t *testing.T) {
	t.Run("accepts supported values", func(t *testing.T) {
		got, err := parseDuplicateExclusions([]string{"recipients", "schedule", "dailyFlag"})
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"recipients", "schedule", "dailyFlag"} {
			if _, ok := got[key]; !ok {
				t.Fatalf("expected %q in exclusions", key)
			}
		}
	})

	t.Run("rejects unsupported values", func(t *testing.T) {
		_, err := parseDuplicateExclusions([]string{"blocks"})
		if err == nil {
			t.Fatal("expected error")
		}
		if !strings.Contains(err.Error(), "unsupported exclude value") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestCloneEmailBlocks(t *testing.T) {
	blocks := []models.EmailBlock{
		[]byte(`{"type":"text","id":"b1","content":"Hello {{username}}"}`),
		[]byte(`{"type":"link","id":"b2","url":"https://example.com","label":"Example","auth":false,"renderAsButton":true}`),
		[]byte(`{"type":"image","id":"b3","src":"https://cdn.example.com/a.png","alt":"Alt text","linkUrl":"/profile","auth":true,"extra":"keep-me"}`),
		[]byte(`{"type":"predefined","id":"b4","templateKey":"ai_greeting"}`),
	}

	cloned, err := cloneEmailBlocks(blocks)
	if err != nil {
		t.Fatal(err)
	}
	if len(cloned) != len(blocks) {
		t.Fatalf("expected %d blocks, got %d", len(blocks), len(cloned))
	}

	var text map[string]any
	if err := json.Unmarshal(cloned[0], &text); err != nil {
		t.Fatal(err)
	}
	if text["content"] != "Hello {{username}}" {
		t.Fatalf("text content changed: %#v", text["content"])
	}

	var link map[string]any
	if err := json.Unmarshal(cloned[1], &link); err != nil {
		t.Fatal(err)
	}
	if link["url"] != "https://example.com" || link["label"] != "Example" {
		t.Fatalf("link block changed: %#v", link)
	}
	if link["renderAsButton"] != true {
		t.Fatalf("expected renderAsButton preserved")
	}

	var image map[string]any
	if err := json.Unmarshal(cloned[2], &image); err != nil {
		t.Fatal(err)
	}
	if image["src"] != "" {
		t.Fatalf("expected empty src, got %#v", image["src"])
	}
	if image["alt"] != "Alt text" || image["linkUrl"] != "/profile" || image["auth"] != true {
		t.Fatalf("image metadata changed: %#v", image)
	}
	if image["extra"] != "keep-me" {
		t.Fatalf("expected arbitrary metadata preserved")
	}

	var predefined map[string]any
	if err := json.Unmarshal(cloned[3], &predefined); err != nil {
		t.Fatal(err)
	}
	if predefined["templateKey"] != "ai_greeting" {
		t.Fatalf("predefined block changed: %#v", predefined)
	}
}

func TestBuildDuplicateEmailPayload(t *testing.T) {
	recurringTime := "09:00"
	tz := "America/New_York"
	source := &models.EmailItem{
		Name:        "Weekly Update",
		Description: strPtr("desc"),
		Subject:     "Subject line",
		Recipients: models.EmailRecipients{
			Mode:   models.RecipientModeManual,
			Emails: []string{"a@example.com"},
		},
		Blocks: []models.EmailBlock{
			[]byte(`{"type":"text","id":"b1","content":"Hi"}`),
		},
		Schedule: models.EmailSchedule{
			Type:              models.ScheduleTypeRecurring,
			RecurringDays:     []int{1, 3, 5},
			RecurringTime:     &recurringTime,
			RecurringTimezone: &tz,
		},
		IsDailyEmail: true,
	}

	t.Run("copies all fields by default with prefixed name", func(t *testing.T) {
		payload, err := buildDuplicateEmailPayload(source, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if payload.Name != "Copy of "+source.Name {
			t.Fatalf("expected prefixed name, got %q", payload.Name)
		}
		if payload.Subject != source.Subject {
			t.Fatalf("unexpected subject: %#v", payload)
		}
		if payload.Description == nil || *payload.Description != "desc" {
			t.Fatalf("expected description copied")
		}
		if payload.Recipients.Mode != models.RecipientModeManual || len(payload.Recipients.Emails) != 1 {
			t.Fatalf("expected recipients copied: %#v", payload.Recipients)
		}
		if payload.Schedule.Type != models.ScheduleTypeRecurring {
			t.Fatalf("expected schedule copied: %#v", payload.Schedule)
		}
		if !payload.IsDailyEmail {
			t.Fatal("expected daily flag copied")
		}
		if len(payload.Blocks) != 1 {
			t.Fatalf("expected blocks copied")
		}
	})

	t.Run("uses custom name when provided", func(t *testing.T) {
		custom := "My Custom Name"
		payload, err := buildDuplicateEmailPayload(source, &custom, nil)
		if err != nil {
			t.Fatal(err)
		}
		if payload.Name != custom {
			t.Fatalf("expected custom name %q, got %q", custom, payload.Name)
		}
	})

	t.Run("ignores blank custom name", func(t *testing.T) {
		blank := "   "
		payload, err := buildDuplicateEmailPayload(source, &blank, nil)
		if err != nil {
			t.Fatal(err)
		}
		if payload.Name != "Copy of "+source.Name {
			t.Fatalf("expected prefixed name for blank override, got %q", payload.Name)
		}
	})

	t.Run("excludes recipients", func(t *testing.T) {
		payload, err := buildDuplicateEmailPayload(source, nil, map[string]struct{}{"recipients": {}})
		if err != nil {
			t.Fatal(err)
		}
		if payload.Recipients.Mode != models.RecipientModeManual || len(payload.Recipients.Emails) != 0 {
			t.Fatalf("expected empty manual recipients, got %#v", payload.Recipients)
		}
	})

	t.Run("excludes schedule", func(t *testing.T) {
		payload, err := buildDuplicateEmailPayload(source, nil, map[string]struct{}{"schedule": {}})
		if err != nil {
			t.Fatal(err)
		}
		if payload.Schedule.Type != models.ScheduleTypeNone {
			t.Fatalf("expected schedule reset, got %#v", payload.Schedule)
		}
	})

	t.Run("excludes daily flag", func(t *testing.T) {
		payload, err := buildDuplicateEmailPayload(source, nil, map[string]struct{}{"dailyFlag": {}})
		if err != nil {
			t.Fatal(err)
		}
		if payload.IsDailyEmail {
			t.Fatal("expected daily flag reset")
		}
	})

	t.Run("resets past one-time schedule to none", func(t *testing.T) {
		date := "2000-01-01"
		tm := "09:00"
		past := &models.EmailItem{
			Name:    "Past one-time",
			Subject: "Subject line",
			Recipients: models.EmailRecipients{
				Mode:   models.RecipientModeManual,
				Emails: []string{"a@example.com"},
			},
			Schedule: models.EmailSchedule{
				Type:              models.ScheduleTypeOneTime,
				ScheduledDate:     &date,
				ScheduledTime:     &tm,
				ScheduledTimezone: &tz,
			},
		}
		payload, err := buildDuplicateEmailPayload(past, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if payload.Schedule.Type != models.ScheduleTypeNone {
			t.Fatalf("expected past one-time schedule reset to none, got %#v", payload.Schedule)
		}
	})

	t.Run("keeps future one-time schedule", func(t *testing.T) {
		date := "2099-01-01"
		tm := "09:00"
		future := &models.EmailItem{
			Name:    "Future one-time",
			Subject: "Subject line",
			Recipients: models.EmailRecipients{
				Mode:   models.RecipientModeManual,
				Emails: []string{"a@example.com"},
			},
			Schedule: models.EmailSchedule{
				Type:              models.ScheduleTypeOneTime,
				ScheduledDate:     &date,
				ScheduledTime:     &tm,
				ScheduledTimezone: &tz,
			},
		}
		payload, err := buildDuplicateEmailPayload(future, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if payload.Schedule.Type != models.ScheduleTypeOneTime {
			t.Fatalf("expected future one-time schedule preserved, got %#v", payload.Schedule)
		}
	})
}

func TestOneTimeScheduleInPast(t *testing.T) {
	tz := "America/New_York"
	pastDate := "2000-01-01"
	futureDate := "2099-01-01"
	tm := "09:00"

	cases := []struct {
		name string
		s    models.EmailSchedule
		want bool
	}{
		{
			name: "non one-time returns false",
			s:    models.EmailSchedule{Type: models.ScheduleTypeRecurring},
			want: false,
		},
		{
			name: "past one-time returns true",
			s:    models.EmailSchedule{Type: models.ScheduleTypeOneTime, ScheduledDate: &pastDate, ScheduledTime: &tm, ScheduledTimezone: &tz},
			want: true,
		},
		{
			name: "future one-time returns false",
			s:    models.EmailSchedule{Type: models.ScheduleTypeOneTime, ScheduledDate: &futureDate, ScheduledTime: &tm, ScheduledTimezone: &tz},
			want: false,
		},
		{
			name: "malformed one-time returns true",
			s:    models.EmailSchedule{Type: models.ScheduleTypeOneTime},
			want: true,
		},
	}

	now := time.Now()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := oneTimeScheduleInPast(tc.s, now); got != tc.want {
				t.Fatalf("oneTimeScheduleInPast = %v, want %v", got, tc.want)
			}
		})
	}
}

func strPtr(v string) *string {
	return &v
}
