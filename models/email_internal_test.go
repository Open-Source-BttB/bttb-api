package models

import "testing"

func TestIsSystemInternalEmailName(t *testing.T) {
	if !isSystemInternalEmailName(InternalEmailNameLegacyDailyReminder) {
		t.Fatal("expected legacy daily reminder to be a system internal email")
	}
	if !isSystemInternalEmailName("_system:custom") {
		t.Fatal("expected _system: prefix to match")
	}
	if isSystemInternalEmailName("My Campaign") {
		t.Fatal("regular campaign names should not match")
	}
}
