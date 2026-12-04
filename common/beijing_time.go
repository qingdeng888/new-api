package common

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// BeijingTime is the calendar the gateway bills and limits by. The windows a
// quota resets on must follow this zone wherever the process runs, so they are
// computed from an explicit location instead of time.Local.
const BeijingTimeZone = "Asia/Shanghai"

// DefaultWindowStartHour is the Beijing hour usage windows open at before an
// administrator changes it.
const DefaultWindowStartHour = 8

// windowStartHour is the live value. It is read on the request path, so it is
// atomic: the console can change it at any moment while requests are being
// served. One value drives both channel token limits and check-in rewards, so
// the two always reset together.
var windowStartHour atomic.Int32

func init() {
	windowStartHour.Store(DefaultWindowStartHour)
}

// WindowStartHour returns the Beijing hour usage windows currently open at.
func WindowStartHour() int {
	return int(windowStartHour.Load())
}

// SetWindowStartHour changes the hour usage windows open at. An out-of-range
// value is ignored rather than stored, so a bad option can never make the
// windows unresolvable.
func SetWindowStartHour(hour int) {
	if hour < 0 || hour > 23 {
		return
	}
	windowStartHour.Store(int32(hour))
}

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

// BeijingWindowStart returns the most recent instant at hour:00 Beijing time
// that is not after t. An instant before that hour belongs to the window that
// opened the previous day, which is what keeps a 08:00 boundary from moving at
// midnight.
func BeijingWindowStart(t time.Time, hour int) time.Time {
	local := t.In(BeijingLocation())
	start := time.Date(local.Year(), local.Month(), local.Day(), hour, 0, 0, 0, BeijingLocation())
	if local.Before(start) {
		return start.AddDate(0, 0, -1)
	}
	return start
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
// before now, all measured in Beijing time and all anchored to the same start
// hour so the three windows never disagree about which day it is.
func channelQuotaWindows(now time.Time) map[string]WindowStart {
	hour := WindowStartHour()
	day := BeijingWindowStart(now, hour)
	// The week and month are the ones holding the day window, so a request at
	// 03:00 on a Monday still belongs to the week that opened last Monday.
	weekOffset := (int(day.Weekday()) + 6) % 7
	week := day.AddDate(0, 0, -weekOffset)
	month := time.Date(day.Year(), day.Month(), 1, hour, 0, 0, 0, BeijingLocation())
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
	// ChannelQuotaWindowDay resets every Beijing 08:00.
	ChannelQuotaWindowDay = "day"
	// ChannelQuotaWindowWeek resets every Monday 08:00 Beijing time.
	ChannelQuotaWindowWeek = "week"
	// ChannelQuotaWindowMonth resets on the first day of every Beijing month
	// at 08:00.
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

// BeijingCheckinWindowStart returns the start of the check-in reward day that
// holds t. It shares the quota window boundary, so check-in rewards and channel
// limits reset at the same instant.
func BeijingCheckinWindowStart(t time.Time) time.Time {
	return BeijingWindowStart(t, WindowStartHour())
}

// BeijingCheckinWindowName renders the reward day holding t as the date it
// opened, so a stored or reported value matches the window it describes.
func BeijingCheckinWindowName(t time.Time) string {
	return BeijingCheckinWindowStart(t).Format("2006-01-02")
}
