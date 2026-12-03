package common

import (
	"fmt"
	"sync"
	"time"
)

// BeijingTime is the calendar the gateway bills and limits by. The windows a
// channel quota resets on must follow this zone wherever the process runs, so
// they are computed from an explicit location instead of time.Local.
const BeijingTimeZone = "Asia/Shanghai"

var (
	beijingTimeOnce sync.Once
	beijingTime     *time.Location
)

// BeijingLocation returns Asia/Shanghai, falling back to a fixed +08:00 offset
// when the zone database is unavailable. The fallback matters because the zone
// only carries a fixed offset, so the result is the same either way.
func BeijingLocation() *time.Location {
	beijingTimeOnce.Do(func() {
		loc, err := time.LoadLocation(BeijingTimeZone)
		if err != nil {
			SysError(LogText("failed to load time zone %s, falling back to a fixed offset: %s", BeijingTimeZone, err.Error()))
			loc = time.FixedZone("CST", 8*60*60)
		}
		beijingTime = loc
	})
	return beijingTime
}

// NowInBeijing returns the current instant in the Beijing calendar.
func NowInBeijing() time.Time {
	return time.Now().In(BeijingLocation())
}

// BeijingStartOfDay returns the start of the Beijing calendar day holding t.
func BeijingStartOfDay(t time.Time) time.Time {
	local := t.In(BeijingLocation())
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, BeijingLocation())
}

// BeijingStartOfWeek returns the start of the Beijing calendar week holding t.
// A week starts on Monday, so a weekly window begins at Monday 00:00 and a
// Sunday request still belongs to the week that opened six days earlier.
func BeijingStartOfWeek(t time.Time) time.Time {
	startOfDay := BeijingStartOfDay(t)
	offset := (int(startOfDay.Weekday()) + 6) % 7
	return startOfDay.AddDate(0, 0, -offset)
}

// BeijingStartOfMonth returns the start of the Beijing calendar month holding t.
func BeijingStartOfMonth(t time.Time) time.Time {
	local := t.In(BeijingLocation())
	return time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, BeijingLocation())
}

// WindowStart describes one channel quota window: the instant it opened and a
// stable name for it, so a stored counter can be stamped with the window it
// belongs to and reset when a later request falls in a new one.
type WindowStart struct {
	// Name identifies the window without ambiguity, e.g. "2026-12-03".
	Name string
	// Unix is the window's opening instant, used for reporting only.
	Unix int64
}

// channelQuotaWindows resolves a window key to the window that opens on or
// before now, all measured in Beijing time.
func channelQuotaWindows(now time.Time) map[string]WindowStart {
	day := BeijingStartOfDay(now)
	week := BeijingStartOfWeek(now)
	month := BeijingStartOfMonth(now)
	return map[string]WindowStart{
		ChannelQuotaWindowDay:   {Name: day.Format("2006-01-02"), Unix: day.Unix()},
		ChannelQuotaWindowWeek:  {Name: fmt.Sprintf("W%s", week.Format("2006-01-02")), Unix: week.Unix()},
		ChannelQuotaWindowMonth: {Name: month.Format("2006-01"), Unix: month.Unix()},
	}
}

// ChannelQuotaWindowStart returns the opening of a supported window, and false
// for an unknown key so a stale stored limit cannot silently disable a channel.
func ChannelQuotaWindowStart(window string, now time.Time) (WindowStart, bool) {
	start, ok := channelQuotaWindows(now)[window]
	return start, ok
}

const (
	// ChannelQuotaWindowDay resets every Beijing midnight.
	ChannelQuotaWindowDay = "day"
	// ChannelQuotaWindowWeek resets every Monday 00:00 Beijing time.
	ChannelQuotaWindowWeek = "week"
	// ChannelQuotaWindowMonth resets on the first day of every Beijing month.
	ChannelQuotaWindowMonth = "month"
)

// IsChannelQuotaWindow reports whether window names a supported window.
func IsChannelQuotaWindow(window string) bool {
	switch window {
	case ChannelQuotaWindowDay, ChannelQuotaWindowWeek, ChannelQuotaWindowMonth:
		return true
	}
	return false
}

// AllChannelQuotaWindows lists the supported windows in console order.
func AllChannelQuotaWindows() []string {
	return []string{ChannelQuotaWindowDay, ChannelQuotaWindowWeek, ChannelQuotaWindowMonth}
}

// CheckinDailyWindowStartHour is the Beijing hour a check-in reward day opens
// and closes. Rewards granted before 08:00 belong to the previous day, which
// keeps "come back tomorrow at 08:00" true whenever the allowance runs out.
const CheckinDailyWindowStartHour = 8

// BeijingCheckinWindowStart returns the start of the check-in reward day that
// holds t. A reward day runs from 08:00 Beijing time to 08:00 the next day, so
// an instant before 08:00 belongs to the window that opened the previous day.
func BeijingCheckinWindowStart(t time.Time) time.Time {
	local := t.In(BeijingLocation())
	startOfDay := time.Date(local.Year(), local.Month(), local.Day(),
		CheckinDailyWindowStartHour, 0, 0, 0, BeijingLocation())
	if local.Before(startOfDay) {
		return startOfDay.AddDate(0, 0, -1)
	}
	return startOfDay
}

// BeijingCheckinWindowName renders the reward day holding t as the date it
// opened, so a stored or reported value matches the window it describes.
func BeijingCheckinWindowName(t time.Time) string {
	return BeijingCheckinWindowStart(t).Format("2006-01-02")
}
