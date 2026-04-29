package models

import "testing"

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
