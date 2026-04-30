package jobs

import (
	"bttb/models"
	"testing"
	"time"
)

func TestComputeNextFireUTC_OneTime(t *testing.T) {
	now := time.Date(2026, 4, 21, 12, 0, 0, 0, time.UTC)
	date := "2026-04-21"
	tm := "09:30"
	tz := "America/New_York"

	email := &models.EmailItem{
		IsDailyEmail: false,
		Schedule: models.EmailSchedule{
			Type:              models.ScheduleTypeOneTime,
			ScheduledDate:     &date,
			ScheduledTime:     &tm,
			ScheduledTimezone: &tz,
		},
	}
	fire, ok := computeNextFireUTC(now, email)
	if !ok {
		t.Fatalf("expected ok")
	}
	// 09:30 in NY on 2026-04-21 should be 13:30 UTC (DST).
	want := time.Date(2026, 4, 21, 13, 30, 0, 0, time.UTC)
	if !fire.Equal(want) {
		t.Fatalf("got %s want %s", fire, want)
	}
}

func TestNextDailyAt(t *testing.T) {
	loc, err := time.LoadLocation("UTC")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 4, 21, 8, 0, 0, 0, time.UTC)
	fire := nextDailyAt(now, loc, "09:00")
	want := time.Date(2026, 4, 21, 9, 0, 0, 0, time.UTC)
	if !fire.Equal(want) {
		t.Fatalf("got %s want %s", fire, want)
	}

	now2 := time.Date(2026, 4, 21, 10, 0, 0, 0, time.UTC)
	fire2 := nextDailyAt(now2, loc, "09:00")
	want2 := time.Date(2026, 4, 22, 9, 0, 0, 0, time.UTC)
	if !fire2.Equal(want2) {
		t.Fatalf("got %s want %s", fire2, want2)
	}
}

func TestNextWeekdayAt_DoesNotSkipWhenOnMinuteBoundary(t *testing.T) {
	loc, err := time.LoadLocation("UTC")
	if err != nil {
		t.Fatal(err)
	}
	// 2026-04-21 is a Tuesday (weekday=2, where Sunday=0).
	// Simulate cron jitter where now is slightly after :00 but still the same minute.
	now := time.Date(2026, 4, 21, 9, 0, 0, 200_000_000, time.UTC)
	fire := nextWeekdayAt(now, loc, []int{2}, "09:00")
	want := time.Date(2026, 4, 21, 9, 0, 0, 0, time.UTC)
	if !fire.Equal(want) {
		t.Fatalf("got %s want %s", fire, want)
	}
}
