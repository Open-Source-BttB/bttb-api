package models

import (
	"testing"
	"time"
)

func TestNormalizeAndValidateEmails(t *testing.T) {
	in := []string{"Test@Example.com", " test@example.com ", "ok@a.co"}
	out, err := NormalizeAndValidateEmails(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 {
		t.Fatalf("expected 2 unique emails, got %d", len(out))
	}
	if out[0] != "ok@a.co" || out[1] != "test@example.com" {
		t.Fatalf("unexpected normalized list: %#v", out)
	}
}

func TestDeriveEmailStatus(t *testing.T) {
	if DeriveEmailStatus(true, EmailSchedule{Type: ScheduleTypeNone}) != EmailStatusActive {
		t.Fatalf("daily should be active")
	}
	if DeriveEmailStatus(false, EmailSchedule{Type: ScheduleTypeRecurring}) != EmailStatusScheduled {
		t.Fatalf("recurring should be scheduled")
	}
	if DeriveEmailStatus(false, EmailSchedule{Type: ScheduleTypeNone}) != EmailStatusDraft {
		t.Fatalf("none should be draft")
	}
}

func TestDailyCampaignFiresOnDay(t *testing.T) {
	tz := "America/New_York"

	mustParse := func(s string) time.Time {
		t.Helper()
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatalf("bad time %q: %v", s, err)
		}
		return v
	}

	t.Run("none always fires", func(t *testing.T) {
		s := EmailSchedule{Type: ScheduleTypeNone}
		if !dailyCampaignFiresOnDay(s, time.Now()) {
			t.Fatalf("expected fire on any day for ScheduleTypeNone")
		}
	})

	t.Run("recurring fires only on configured weekdays", func(t *testing.T) {
		mon, wed, fri := 1, 3, 5
		recurringTime := "09:00"
		s := EmailSchedule{
			Type:              ScheduleTypeRecurring,
			RecurringDays:     []int{mon, wed, fri},
			RecurringTime:     &recurringTime,
			RecurringTimezone: &tz,
		}

		// 2026-04-29 is a Wednesday in NY (weekday=3) -> fires
		if !dailyCampaignFiresOnDay(s, mustParse("2026-04-29T15:00:00Z")) {
			t.Fatalf("expected to fire on Wednesday")
		}
		// 2026-04-30 is a Thursday in NY (weekday=4) -> does not fire
		if dailyCampaignFiresOnDay(s, mustParse("2026-04-30T15:00:00Z")) {
			t.Fatalf("expected NOT to fire on Thursday")
		}
	})

	t.Run("recurring with no days never fires", func(t *testing.T) {
		recurringTime := "09:00"
		s := EmailSchedule{
			Type:              ScheduleTypeRecurring,
			RecurringDays:     []int{},
			RecurringTime:     &recurringTime,
			RecurringTimezone: &tz,
		}
		if dailyCampaignFiresOnDay(s, time.Now()) {
			t.Fatalf("expected not to fire when RecurringDays empty")
		}
	})

	t.Run("one-time fires only on the scheduled date in tz", func(t *testing.T) {
		date := "2026-04-30"
		tm := "10:00"
		s := EmailSchedule{
			Type:              ScheduleTypeOneTime,
			ScheduledDate:     &date,
			ScheduledTime:     &tm,
			ScheduledTimezone: &tz,
		}
		// 2026-04-30T15:00Z is 11:00 in NY on 2026-04-30 -> fires today
		if !dailyCampaignFiresOnDay(s, mustParse("2026-04-30T15:00:00Z")) {
			t.Fatalf("expected to fire on the scheduled date")
		}
		// 2026-05-01T15:00Z is the next day in NY -> does not fire
		if dailyCampaignFiresOnDay(s, mustParse("2026-05-01T15:00:00Z")) {
			t.Fatalf("expected NOT to fire on the day after the scheduled date")
		}
	})
}
