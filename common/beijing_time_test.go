package common

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every usage window opens at 08:00 Beijing time, so an instant before 08:00
// belongs to the window that opened the previous day. Midnight must not move
// the window: that is the behaviour this guards.
func TestBeijingWindowStartOpensAtEightAM(t *testing.T) {
	loc := BeijingLocation()

	atEight := time.Date(2026, 12, 3, 8, 0, 0, 0, loc)
	assert.Equal(t, atEight, BeijingWindowStart(atEight, WindowStartHour()))

	// 07:59 still belongs to yesterday's window.
	beforeEight := time.Date(2026, 12, 3, 7, 59, 59, 0, loc)
	assert.Equal(t, time.Date(2026, 12, 2, 8, 0, 0, 0, loc),
		BeijingWindowStart(beforeEight, WindowStartHour()))

	// Midnight does not open a new window; only 08:00 does.
	midnight := time.Date(2026, 12, 4, 0, 0, 0, 0, loc)
	assert.Equal(t, time.Date(2026, 12, 3, 8, 0, 0, 0, loc),
		BeijingWindowStart(midnight, WindowStartHour()))

	// The same instants expressed in UTC resolve to the same window, which is
	// the case that breaks if the window is computed from time.Local.
	assert.Equal(t, atEight, BeijingWindowStart(atEight.UTC(), WindowStartHour()))
	assert.Equal(t, time.Date(2026, 12, 2, 8, 0, 0, 0, loc),
		BeijingWindowStart(beforeEight.UTC(), WindowStartHour()))
}

// The three windows share one start hour, so they never disagree about which
// day it is: at 03:00 every window still belongs to the one that opened
// yesterday at 08:00.
func TestChannelQuotaWindowsShareTheEightAMBoundary(t *testing.T) {
	loc := BeijingLocation()

	// Thursday 2026-12-03, 03:00 — before 08:00, so the day window is Dec 2.
	beforeEight := time.Date(2026, 12, 3, 3, 0, 0, 0, loc)
	day, _ := ChannelQuotaWindowStart(ChannelQuotaWindowDay, beforeEight)
	assert.Equal(t, "2026-12-02", day.Name)
	assert.Equal(t, time.Date(2026, 12, 2, 8, 0, 0, 0, loc).Unix(), day.Unix)

	week, _ := ChannelQuotaWindowStart(ChannelQuotaWindowWeek, beforeEight)
	// 2026-12-02 is a Wednesday; its week opened Monday 2026-11-30 at 08:00.
	assert.Equal(t, "W2026-11-30", week.Name)
	assert.Equal(t, time.Date(2026, 11, 30, 8, 0, 0, 0, loc).Unix(), week.Unix)

	month, _ := ChannelQuotaWindowStart(ChannelQuotaWindowMonth, beforeEight)
	assert.Equal(t, "2026-12", month.Name)
	assert.Equal(t, time.Date(2026, 12, 1, 8, 0, 0, 0, loc).Unix(), month.Unix)

	// A Monday 03:00 still belongs to the previous week, because the new one
	// only opens at 08:00.
	mondayBeforeEight := time.Date(2026, 12, 7, 3, 0, 0, 0, loc)
	require.Equal(t, time.Monday, mondayBeforeEight.Weekday())
	week, _ = ChannelQuotaWindowStart(ChannelQuotaWindowWeek, mondayBeforeEight)
	assert.Equal(t, "W2026-11-30", week.Name)

	// One hour later the new week opens.
	week, _ = ChannelQuotaWindowStart(ChannelQuotaWindowWeek, mondayBeforeEight.Add(5*time.Hour))
	assert.Equal(t, "W2026-12-07", week.Name)

	// The first day of a month likewise opens at 08:00, not midnight.
	firstBeforeEight := time.Date(2027, 1, 1, 3, 0, 0, 0, loc)
	month, _ = ChannelQuotaWindowStart(ChannelQuotaWindowMonth, firstBeforeEight)
	assert.Equal(t, "2026-12", month.Name)
	month, _ = ChannelQuotaWindowStart(ChannelQuotaWindowMonth, firstBeforeEight.Add(5*time.Hour))
	assert.Equal(t, "2027-01", month.Name)
}

// A window name is stable within a window and changes when a new one opens, so
// a stored stamp can tell whether a counter is still current.
func TestChannelQuotaWindowNamesFitTheirStoredColumns(t *testing.T) {
	now := time.Date(2026, 12, 3, 13, 45, 0, 0, BeijingLocation())

	day, ok := ChannelQuotaWindowStart(ChannelQuotaWindowDay, now)
	require.True(t, ok)
	assert.Equal(t, "2026-12-03", day.Name)
	assert.LessOrEqual(t, len(day.Name), 10, "the day stamp must fit varchar(10)")

	week, ok := ChannelQuotaWindowStart(ChannelQuotaWindowWeek, now)
	require.True(t, ok)
	assert.Equal(t, "W2026-11-30", week.Name, "2026-12-03 is a Thursday, in the week of Nov 30")
	assert.LessOrEqual(t, len(week.Name), 12, "the week stamp must fit varchar(12)")

	month, ok := ChannelQuotaWindowStart(ChannelQuotaWindowMonth, now)
	require.True(t, ok)
	assert.Equal(t, "2026-12", month.Name)
	assert.LessOrEqual(t, len(month.Name), 7, "the month stamp must fit varchar(7)")

	_, ok = ChannelQuotaWindowStart("year", now)
	assert.False(t, ok, "an unknown window has no start")
}

// A rolling clock is what makes the reset self-healing: the same stored stamp
// stops matching once the calendar moves on, without a scheduled job. The roll
// happens at 08:00, not at midnight.
func TestChannelQuotaWindowStampsRollOverAtEightAM(t *testing.T) {
	loc := BeijingLocation()
	before := time.Date(2026, 12, 3, 7, 59, 0, 0, loc)
	after := before.Add(2 * time.Minute)

	beforeDay, _ := ChannelQuotaWindowStart(ChannelQuotaWindowDay, before)
	afterDay, _ := ChannelQuotaWindowStart(ChannelQuotaWindowDay, after)
	assert.NotEqual(t, beforeDay.Name, afterDay.Name, "08:00 opens a new day window")

	// Crossing midnight must NOT roll the day window.
	lateNight := time.Date(2026, 12, 3, 23, 59, 0, 0, loc)
	afterMidnight := time.Date(2026, 12, 4, 0, 1, 0, 0, loc)
	lateNightDay, _ := ChannelQuotaWindowStart(ChannelQuotaWindowDay, lateNight)
	afterMidnightDay, _ := ChannelQuotaWindowStart(ChannelQuotaWindowDay, afterMidnight)
	assert.Equal(t, lateNightDay.Name, afterMidnightDay.Name, "midnight must not roll the day window")

	// Two instants inside the same 08:00-to-08:00 day share a stamp.
	sameDayLater := before.Add(30 * time.Second)
	stillDay, _ := ChannelQuotaWindowStart(ChannelQuotaWindowDay, sameDayLater)
	assert.Equal(t, beforeDay.Name, stillDay.Name)

	// The month rolls at 08:00 on the 1st, not at midnight.
	endOfMonth := time.Date(2027, 1, 1, 7, 59, 0, 0, loc)
	nextMonth := endOfMonth.Add(2 * time.Minute)
	beforeMonth, _ := ChannelQuotaWindowStart(ChannelQuotaWindowMonth, endOfMonth)
	afterMonth, _ := ChannelQuotaWindowStart(ChannelQuotaWindowMonth, nextMonth)
	assert.Equal(t, "2026-12", beforeMonth.Name)
	assert.Equal(t, "2027-01", afterMonth.Name)
}

func TestIsChannelQuotaWindowAcceptsOnlySupportedWindows(t *testing.T) {
	for _, window := range AllChannelQuotaWindows() {
		assert.True(t, IsChannelQuotaWindow(window), window)
	}
	assert.False(t, IsChannelQuotaWindow(""))
	assert.False(t, IsChannelQuotaWindow("year"))
	assert.False(t, IsChannelQuotaWindow("DAY"))
}

// Check-in rewards share the quota window boundary, so both reset together.
func TestBeijingCheckinWindowStartsAtEightAM(t *testing.T) {
	loc := BeijingLocation()

	atEight := time.Date(2026, 12, 3, 8, 0, 0, 0, loc)
	assert.Equal(t, atEight, BeijingCheckinWindowStart(atEight))
	assert.Equal(t, "2026-12-03", BeijingCheckinWindowName(atEight))

	beforeEight := time.Date(2026, 12, 3, 7, 59, 59, 0, loc)
	assert.Equal(t, time.Date(2026, 12, 2, 8, 0, 0, 0, loc), BeijingCheckinWindowStart(beforeEight))
	assert.Equal(t, "2026-12-02", BeijingCheckinWindowName(beforeEight))

	lateNight := time.Date(2026, 12, 3, 23, 59, 0, 0, loc)
	assert.Equal(t, "2026-12-03", BeijingCheckinWindowName(lateNight))
	afterMidnight := time.Date(2026, 12, 4, 0, 30, 0, 0, loc)
	assert.Equal(t, "2026-12-03", BeijingCheckinWindowName(afterMidnight), "midnight does not open a new reward day")

	assert.Equal(t, "2026-12-03", BeijingCheckinWindowName(lateNight.UTC()))
	assert.Equal(t, "2026-12-02", BeijingCheckinWindowName(beforeEight.UTC()))

	// The reward day and the channel day window agree on which day it is.
	window, _ := ChannelQuotaWindowStart(ChannelQuotaWindowDay, afterMidnight)
	assert.Equal(t, window.Name, BeijingCheckinWindowName(afterMidnight))
}
