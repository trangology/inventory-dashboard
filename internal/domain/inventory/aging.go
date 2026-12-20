package inventory

import "time"

// AgingThresholdDays is the number of days a vehicle can stay in stock before
// it counts as aging. A vehicle is aging from day AgingThresholdDays+1.
const AgingThresholdDays = 90

// Date returns t's calendar date in UTC, as midnight UTC.
// All age arithmetic works on dates so the time of day never matters.
func Date(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// AgeDays returns the number of whole days between stockedOn and today.
// A vehicle stocked today is 0 days old.
func AgeDays(stockedOn, today time.Time) int {
	return int(Date(today).Sub(Date(stockedOn)).Hours() / 24)
}

// IsAging reports whether a vehicle that has been in stock for ageDays is aging.
func IsAging(ageDays int) bool {
	return ageDays > AgingThresholdDays
}

// AgingCutoff returns the latest stocked-on date at which a vehicle is aging
// today. Vehicles stocked on or before it are aging.
func AgingCutoff(today time.Time) time.Time {
	return daysBefore(today, AgingThresholdDays+1)
}

// stockedOnRange turns age bounds (in days, both inclusive) into the range of
// stocked-on dates that satisfy them, so the database can filter on the
// indexed column instead of computing an age for every row.
// A nil bound means unbounded.
func stockedOnRange(today time.Time, minAgeDays, maxAgeDays *int, agingOnly bool) (earliest, latest *time.Time) {
	if minAgeDays != nil {
		t := daysBefore(today, *minAgeDays)
		latest = &t
	}
	if agingOnly {
		cutoff := AgingCutoff(today)
		if latest == nil || cutoff.Before(*latest) {
			latest = &cutoff
		}
	}
	if maxAgeDays != nil {
		t := daysBefore(today, *maxAgeDays)
		earliest = &t
	}
	return earliest, latest
}

func daysBefore(today time.Time, days int) time.Time {
	return Date(today).AddDate(0, 0, -days)
}
