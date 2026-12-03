package common

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A daily window must open at Beijing midnight regardless of the instant's own
// zone, because a request that arrives at 23:59 Beijing time still belongs to
// that day.
func TestBeijingStartOfDayFollowsBeijingCalendar(t *testing.T) {
	loc := BeijingLocation()

	// 2026-12-03 00:00:00 Beijing time.
	midnight := time.Date(2026, 12, 3, 0, 0, 0, 0, loc)
	assert.Equal(t, midnight, BeijingStartOfDay(midnight))

	// One minute before midnight still belongs to the previous day.
	beforeMidnight := midnight.Add(-time.Minute)
	assert.Equal(t, midnight.AddDate(0, 0, -1), BeijingStartOfDay(beforeMidnight))

	// The same instant expressed in UTC lands on the same Beijing day: this is
	// the case that breaks if the window is computed from time.Local.
	assert.Equal(t, midnight, BeijingStartOfDay(midnight.UTC()))

	// 2026-12-03 07:59 UTC is 15:59 Beijing, still the 3rd.
	inUTC := time.Date(2026, 12, 3, 7, 59, 0, 0, time.UTC)
	assert.Equal(t, midnight, BeijingStartOfDay(inUTC))

	// 2026-12-02 16:00 UTC is 2026-12-03 00:00 Beijing.
	assert.Equal(t, midnight, BeijingStartOfDay(time.Date(2026, 12, 2, 16, 0, 0, 0, time.UTC)))
}

// A weekly window opens on Monday 00:00 Beijing time, so a Sunday request is
// still in the week that opened six days earlier.
func TestBeijingStartOfWeekOpensOnMonday(t *testing.T) {
	loc := BeijingLocation()
	monday := time.Date(2026, 11, 30, 0, 0, 0, 0, loc) // Monday
	require.Equal(t, time.Monday, monday.Weekday())

	assert.Equal(t, monday, BeijingStartOfWeek(monday))

	sunday := monday.AddDate(0, 0, 6)
	require.Equal(t, time.Sunday, sunday.Weekday())
	assert.Equal(t, monday, BeijingStartOfWeek(sunday))

	// The next Monday starts a new week.
	assert.Equal(t, monday.AddDate(0, 0, 7), BeijingStartOfWeek(monday.AddDate(0, 0, 7)))

	// A moment late on Sunday is still the same week.
	assert.Equal(t, monday, BeijingStartOfWeek(sunday.Add(23*time.Hour)))
}

// A monthly window opens on the first day of the Beijing month.
func TestBeijingStartOfMonthOpensOnFirstDay(t *testing.T) {
	loc := BeijingLocation()
	first := time.Date(2026, 12, 1, 0, 0, 0, 0, loc)

	assert.Equal(t, first, BeijingStartOfMonth(first))
	assert.Equal(t, first, BeijingStartOfMonth(time.Date(2026, 12, 31, 23, 59, 0, 0, loc)))
	assert.Equal(t, first, BeijingStartOfMonth(first.UTC()))

	// The last instant of the previous month belongs to that month.
	previous := time.Date(2026, 11, 30, 23, 59, 59, 0, loc)
	assert.Equal(t, time.Date(2026, 11, 1, 0, 0, 0, 0, loc), BeijingStartOfMonth(previous))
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
// stops matching once the calendar moves on, without a scheduled job.
func TestChannelQuotaWindowStampsRollOver(t *testing.T) {
	before := time.Date(2026, 12, 3, 23, 59, 0, 0, BeijingLocation())
	after := before.Add(2 * time.Minute)

	beforeDay, _ := ChannelQuotaWindowStart(ChannelQuotaWindowDay, before)
	afterDay, _ := ChannelQuotaWindowStart(ChannelQuotaWindowDay, after)
	assert.NotEqual(t, beforeDay.Name, afterDay.Name, "a new Beijing day opens a new window")

	// Crossing a month boundary changes both the day and month windows.
	endOfMonth := time.Date(2026, 11, 30, 23, 59, 0, 0, BeijingLocation())
	nextMonth := endOfMonth.Add(2 * time.Minute)
	beforeMonth, _ := ChannelQuotaWindowStart(ChannelQuotaWindowMonth, endOfMonth)
	afterMonth, _ := ChannelQuotaWindowStart(ChannelQuotaWindowMonth, nextMonth)
	assert.NotEqual(t, beforeMonth.Name, afterMonth.Name)

	// Two instants in the same day share a stamp.
	sameDayLater := before.Add(30 * time.Second)
	stillDay, _ := ChannelQuotaWindowStart(ChannelQuotaWindowDay, sameDayLater)
	assert.Equal(t, beforeDay.Name, stillDay.Name)
}

func TestIsChannelQuotaWindowAcceptsOnlySupportedWindows(t *testing.T) {
	for _, window := range AllChannelQuotaWindows() {
		assert.True(t, IsChannelQuotaWindow(window), window)
	}
	assert.False(t, IsChannelQuotaWindow(""))
	assert.False(t, IsChannelQuotaWindow("year"))
	assert.False(t, IsChannelQuotaWindow("DAY"))
}

// A check-in reward day opens at 08:00 Beijing time, so an award before 08:00
// belongs to the window that opened the previous day. This is what makes
// "come back tomorrow at 08:00" true whenever the allowance runs out.
func TestBeijingCheckinWindowStartsAtEightAM(t *testing.T) {
	loc := BeijingLocation()

	atEight := time.Date(2026, 12, 3, 8, 0, 0, 0, loc)
	assert.Equal(t, atEight, BeijingCheckinWindowStart(atEight))
	assert.Equal(t, "2026-12-03", BeijingCheckinWindowName(atEight))

	// 07:59 is still the previous reward day.
	beforeEight := time.Date(2026, 12, 3, 7, 59, 59, 0, loc)
	assert.Equal(t, time.Date(2026, 12, 2, 8, 0, 0, 0, loc), BeijingCheckinWindowStart(beforeEight))
	assert.Equal(t, "2026-12-02", BeijingCheckinWindowName(beforeEight))

	// 23:59 and 00:30 both belong to the day that opened that morning: the
	// window does not move at midnight, only at 08:00.
	lateNight := time.Date(2026, 12, 3, 23, 59, 0, 0, loc)
	assert.Equal(t, "2026-12-03", BeijingCheckinWindowName(lateNight))
	afterMidnight := time.Date(2026, 12, 4, 0, 30, 0, 0, loc)
	assert.Equal(t, "2026-12-03", BeijingCheckinWindowName(afterMidnight), "midnight does not open a new reward day")

	// The same instants expressed in UTC resolve to the same reward day.
	assert.Equal(t, "2026-12-03", BeijingCheckinWindowName(lateNight.UTC()))
	assert.Equal(t, "2026-12-02", BeijingCheckinWindowName(beforeEight.UTC()))
}
