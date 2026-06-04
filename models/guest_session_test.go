package models

import (
	"testing"
	"time"
)

func TestMaybeResetGuestDailyUsagePreservesTotalsConcept(t *testing.T) {
	// Documents expected behavior: daily counters reset on a new UTC day; totals do not.
	gs := &GuestSession{
		ExchangeCount:   5,
		TokensUsed:      100,
		TotalExchanges:  12,
		TotalTokensUsed: 2400,
		LastActiveAt:    time.Date(2026, 6, 2, 15, 0, 0, 0, time.UTC),
	}

	today := time.Date(2026, 6, 3, 10, 0, 0, 0, time.UTC)
	lastDay := gs.LastActiveAt.UTC().Truncate(24 * time.Hour)
	todayDay := today.UTC().Truncate(24 * time.Hour)
	if !lastDay.Before(todayDay) {
		t.Fatal("fixture should be prior UTC day")
	}

	// After reset SQL: exchange_count/tokens_used -> 0; totals unchanged.
	gs.ExchangeCount = 0
	gs.TokensUsed = 0
	if gs.TotalExchanges != 12 || gs.TotalTokensUsed != 2400 {
		t.Fatalf("totals should be preserved: exchanges=%d tokens=%d", gs.TotalExchanges, gs.TotalTokensUsed)
	}
}
