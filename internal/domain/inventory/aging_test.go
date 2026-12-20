package inventory

import (
	"testing"
	"time"
)

var today = time.Date(2026, 12, 18, 15, 30, 0, 0, time.UTC)

func daysAgo(n int) time.Time { return Date(today).AddDate(0, 0, -n) }

func TestAgeDays(t *testing.T) {
	tests := []struct {
		name      string
		stockedOn time.Time
		want      int
	}{
		{"stocked today", daysAgo(0), 0},
		{"stocked yesterday", daysAgo(1), 1},
		{"day 90", daysAgo(90), 90},
		{"day 91", daysAgo(91), 91},
		{"time of day is ignored", daysAgo(10).Add(23 * time.Hour), 10},
		{"across a leap day", time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC), 1051},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := AgeDays(tt.stockedOn, today); got != tt.want {
				t.Errorf("AgeDays() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestAgeDaysUsesUTCDate(t *testing.T) {
	// 23:30 on Dec 17 in UTC-5 is already Dec 18 in UTC.
	est := time.FixedZone("EST", -5*60*60)
	stocked := time.Date(2026, 12, 17, 23, 30, 0, 0, est)
	if got := AgeDays(stocked, today); got != 0 {
		t.Errorf("AgeDays() = %d, want 0", got)
	}
}

func TestIsAging(t *testing.T) {
	tests := []struct {
		ageDays int
		want    bool
	}{
		{0, false},
		{89, false},
		{90, false},
		{91, true},
		{400, true},
	}
	for _, tt := range tests {
		if got := IsAging(tt.ageDays); got != tt.want {
			t.Errorf("IsAging(%d) = %v, want %v", tt.ageDays, got, tt.want)
		}
	}
}

func TestAgingCutoffMatchesIsAging(t *testing.T) {
	cutoff := AgingCutoff(today)
	if !IsAging(AgeDays(cutoff, today)) {
		t.Errorf("vehicle stocked on the cutoff %s should be aging", cutoff.Format(time.DateOnly))
	}
	if IsAging(AgeDays(cutoff.AddDate(0, 0, 1), today)) {
		t.Errorf("vehicle stocked the day after the cutoff should not be aging")
	}
}

func TestStockedOnRange(t *testing.T) {
	ptr := func(n int) *int { return &n }
	tests := []struct {
		name         string
		min, max     *int
		agingOnly    bool
		wantEarliest *time.Time
		wantLatest   *time.Time
	}{
		{name: "no bounds"},
		{name: "min age", min: ptr(30), wantLatest: ptr2(daysAgo(30))},
		{name: "max age", max: ptr(60), wantEarliest: ptr2(daysAgo(60))},
		{name: "both", min: ptr(10), max: ptr(20), wantEarliest: ptr2(daysAgo(20)), wantLatest: ptr2(daysAgo(10))},
		{name: "aging only", agingOnly: true, wantLatest: ptr2(daysAgo(91))},
		{name: "aging only wins over a smaller min", min: ptr(30), agingOnly: true, wantLatest: ptr2(daysAgo(91))},
		{name: "min wins over aging when larger", min: ptr(120), agingOnly: true, wantLatest: ptr2(daysAgo(120))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			earliest, latest := stockedOnRange(today, tt.min, tt.max, tt.agingOnly)
			assertDate(t, "earliest", earliest, tt.wantEarliest)
			assertDate(t, "latest", latest, tt.wantLatest)
		})
	}
}

func ptr2(t time.Time) *time.Time { return &t }

func assertDate(t *testing.T, name string, got, want *time.Time) {
	t.Helper()
	switch {
	case got == nil && want == nil:
	case got == nil || want == nil:
		t.Errorf("%s = %v, want %v", name, got, want)
	case !got.Equal(*want):
		t.Errorf("%s = %s, want %s", name, got.Format(time.DateOnly), want.Format(time.DateOnly))
	}
}
