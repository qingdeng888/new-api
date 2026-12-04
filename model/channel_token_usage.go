package model

import (
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
)

// Channel token limits are counted in tokens over the Beijing day, week and
// month, all of which open at 08:00 Beijing time. Both the counter and the
// window it belongs to are stored, so a request that lands in a later window
// resets the counter on the spot: no scheduled job has to run at the boundary,
// and a restart resumes the window that is in progress rather than handing out
// a fresh allowance.
//
// The counter is also kept in memory. Selection asks whether a channel is over
// its limit on every request, which must not read the database, so the mirror
// is the authority for the fast path and is seeded from the stored row when a
// channel enters the cache. A node that misses writes from another node can
// only under-count for one sync period, and the stored counter still resets the
// window correctly when it is read back.

type channelTokenUsage struct {
	day   int64
	week  int64
	month int64
}

var (
	channelTokenUsageLock sync.RWMutex
	channelTokenUsageByID = make(map[int]*channelTokenUsage)
	// channelTokenWindowsByID records the window each mirrored counter belongs
	// to, so the mirror resets in step with the stored row.
	channelTokenWindowsByID = make(map[int]map[string]string)
)

// ChannelTokenUsage returns the stored counters and limits for a channel.
// Callers use it for the console detail view; selection uses the mirror.
func ChannelTokenUsage(channelID int) (day, week, month int64) {
	channelTokenUsageLock.RLock()
	defer channelTokenUsageLock.RUnlock()
	usage, ok := channelTokenUsageByID[channelID]
	if !ok {
		return 0, 0, 0
	}
	return usage.day, usage.week, usage.month
}

// SeedChannelTokenUsage loads a channel's stored counters into the mirror,
// resetting a counter whose window has already passed. It runs when a channel
// enters the cache and after a stored update, so a restart or a config change
// starts from what the row says.
func SeedChannelTokenUsage(channel *Channel) {
	if channel == nil || channel.Id <= 0 {
		return
	}
	now := common.NowInBeijing()
	usage := channelTokenUsage{}
	windows := make(map[string]string, 3)

	for _, window := range common.AllChannelQuotaWindows() {
		start, ok := common.ChannelQuotaWindowStart(window, now)
		if !ok {
			continue
		}
		windows[window] = start.Name
	}

	// A stored window name that no longer matches the current one means the
	// counter belongs to a window that has ended, so it starts over.
	reset := func(storedWindow, currentWindow string) bool {
		return storedWindow != "" && storedWindow != currentWindow
	}
	if reset(channel.TokenWindowDay, windows[common.ChannelQuotaWindowDay]) {
		channel.TokenUsedDay = 0
		channel.TokenWindowDay = windows[common.ChannelQuotaWindowDay]
	}
	if reset(channel.TokenWindowWeek, windows[common.ChannelQuotaWindowWeek]) {
		channel.TokenUsedWeek = 0
		channel.TokenWindowWeek = windows[common.ChannelQuotaWindowWeek]
	}
	if reset(channel.TokenWindowMonth, windows[common.ChannelQuotaWindowMonth]) {
		channel.TokenUsedMonth = 0
		channel.TokenWindowMonth = windows[common.ChannelQuotaWindowMonth]
	}

	usage.day = channel.TokenUsedDay
	usage.week = channel.TokenUsedWeek
	usage.month = channel.TokenUsedMonth

	channelTokenUsageLock.Lock()
	channelTokenUsageByID[channel.Id] = &usage
	channelTokenWindowsByID[channel.Id] = windows
	channelTokenUsageLock.Unlock()
}

// ForgetChannelTokenUsage drops the mirror for a channel that left the cache.
func ForgetChannelTokenUsage(channelID int) {
	channelTokenUsageLock.Lock()
	delete(channelTokenUsageByID, channelID)
	delete(channelTokenWindowsByID, channelID)
	channelTokenUsageLock.Unlock()
}

// ChannelExceedsTokenLimit reports whether a channel has already used up one of
// its token windows. A limit of zero leaves that window unrestricted, and a
// channel with no limit at all is never filtered out.
func ChannelExceedsTokenLimit(channel *Channel) (bool, string) {
	if channel == nil {
		return false, ""
	}
	if channel.TokenLimitDay <= 0 && channel.TokenLimitWeek <= 0 && channel.TokenLimitMonth <= 0 {
		return false, ""
	}

	now := common.NowInBeijing()

	// A window that ended since the last accounting must not keep the channel
	// out, even before the next request writes the reset back.
	over := func(limit int64, used int64, windowKey string, storedWindow string) (bool, string) {
		if limit <= 0 {
			return false, ""
		}
		start, ok := common.ChannelQuotaWindowStart(windowKey, now)
		if !ok {
			return false, ""
		}
		if storedWindow != "" && storedWindow != start.Name {
			return false, ""
		}
		if used >= limit {
			return true, windowKey
		}
		return false, ""
	}

	day, week, month := ChannelTokenUsage(channel.Id)

	if exceeded, window := over(channel.TokenLimitDay, day, common.ChannelQuotaWindowDay, channel.TokenWindowDay); exceeded {
		return true, window
	}
	if exceeded, window := over(channel.TokenLimitWeek, week, common.ChannelQuotaWindowWeek, channel.TokenWindowWeek); exceeded {
		return true, window
	}
	if exceeded, window := over(channel.TokenLimitMonth, month, common.ChannelQuotaWindowMonth, channel.TokenWindowMonth); exceeded {
		return true, window
	}
	return false, ""
}

// ChannelExceedsTokenLimitFromRow reports whether a stored channel row has used
// up a token window, comparing the stored counters against the window open now.
// The database selection path loads rows straight from the table and has no
// cache mirror to consult, so it judges the row it already holds; a window that
// ended while the process was down therefore reads as empty here too.
func ChannelExceedsTokenLimitFromRow(channel *Channel, now time.Time) (bool, string) {
	if channel == nil {
		return false, ""
	}
	if channel.TokenLimitDay <= 0 && channel.TokenLimitWeek <= 0 && channel.TokenLimitMonth <= 0 {
		return false, ""
	}

	exceeded := func(limit int64, used int64, windowKey string, storedWindow string) (bool, string) {
		if limit <= 0 {
			return false, ""
		}
		start, ok := common.ChannelQuotaWindowStart(windowKey, now)
		if !ok {
			return false, ""
		}
		if storedWindow != "" && storedWindow != start.Name {
			return false, ""
		}
		if used >= limit {
			return true, windowKey
		}
		return false, ""
	}

	if hit, window := exceeded(channel.TokenLimitDay, channel.TokenUsedDay, common.ChannelQuotaWindowDay, channel.TokenWindowDay); hit {
		return true, window
	}
	if hit, window := exceeded(channel.TokenLimitWeek, channel.TokenUsedWeek, common.ChannelQuotaWindowWeek, channel.TokenWindowWeek); hit {
		return true, window
	}
	if hit, window := exceeded(channel.TokenLimitMonth, channel.TokenUsedMonth, common.ChannelQuotaWindowMonth, channel.TokenWindowMonth); hit {
		return true, window
	}
	return false, ""
}

// AddChannelTokenUsage records tokens a request consumed on a channel and rolls
// the window over when it has ended. The increment is applied to the mirror and
// to the stored row in one statement, so the window stamp and the counter it
// describes cannot disagree.
func AddChannelTokenUsage(channelID int, tokens int64) {
	if channelID <= 0 || tokens <= 0 {
		return
	}

	now := common.NowInBeijing()
	dayStart, _ := common.ChannelQuotaWindowStart(common.ChannelQuotaWindowDay, now)
	weekStart, _ := common.ChannelQuotaWindowStart(common.ChannelQuotaWindowWeek, now)
	monthStart, _ := common.ChannelQuotaWindowStart(common.ChannelQuotaWindowMonth, now)

	channelTokenUsageLock.Lock()
	usage, tracked := channelTokenUsageByID[channelID]
	if !tracked {
		usage = &channelTokenUsage{}
		channelTokenUsageByID[channelID] = usage
	}
	windows := channelTokenWindowsByID[channelID]
	if windows == nil {
		windows = make(map[string]string, 3)
		channelTokenWindowsByID[channelID] = windows
	}
	// Roll the mirror over before counting the new tokens so a window that
	// ended contributes nothing to the new one.
	if windows[common.ChannelQuotaWindowDay] != dayStart.Name {
		usage.day = 0
		windows[common.ChannelQuotaWindowDay] = dayStart.Name
	}
	if windows[common.ChannelQuotaWindowWeek] != weekStart.Name {
		usage.week = 0
		windows[common.ChannelQuotaWindowWeek] = weekStart.Name
	}
	if windows[common.ChannelQuotaWindowMonth] != monthStart.Name {
		usage.month = 0
		windows[common.ChannelQuotaWindowMonth] = monthStart.Name
	}
	usage.day += tokens
	usage.week += tokens
	usage.month += tokens
	mirroredDay, mirroredWeek, mirroredMonth := usage.day, usage.week, usage.month
	channelTokenUsageLock.Unlock()

	storeChannelTokenUsage(channelID, tokens, mirroredDay, mirroredWeek, mirroredMonth,
		dayStart.Name, weekStart.Name, monthStart.Name)
}

// storeChannelTokenUsage writes the increment with a CASE that restarts a
// counter whose stored window differs. GORM has no portable conditional
// increment, and the alternative — read then write — would lose a concurrent
// request from another node.
func storeChannelTokenUsage(channelID int, tokens, day, week, month int64, dayWindow, weekWindow, monthWindow string) {
	assignments := map[string]any{
		"token_used_day": gorm.Expr(
			"CASE WHEN token_window_day = ? THEN token_used_day + ? ELSE ? END", dayWindow, tokens, day),
		"token_used_week": gorm.Expr(
			"CASE WHEN token_window_week = ? THEN token_used_week + ? ELSE ? END", weekWindow, tokens, week),
		"token_used_month": gorm.Expr(
			"CASE WHEN token_window_month = ? THEN token_used_month + ? ELSE ? END", monthWindow, tokens, month),
		"token_window_day":   dayWindow,
		"token_window_week":  weekWindow,
		"token_window_month": monthWindow,
	}
	if err := DB.Model(&Channel{}).Where("id = ?", channelID).Updates(assignments).Error; err != nil {
		common.SysError(common.LogText("failed to update channel token usage: channel_id=%d, tokens=%d, error=%v", channelID, tokens, err))
	}
}

// ResetChannelTokenWindow clears a channel's counters in both the stored row
// and the mirror. The console calls it when a limit is removed, so lifting a
// restriction takes effect on the next request instead of at the next window.
func ResetChannelTokenWindow(channelID int) error {
	if channelID <= 0 {
		return nil
	}
	now := common.NowInBeijing()
	dayStart, _ := common.ChannelQuotaWindowStart(common.ChannelQuotaWindowDay, now)
	weekStart, _ := common.ChannelQuotaWindowStart(common.ChannelQuotaWindowWeek, now)
	monthStart, _ := common.ChannelQuotaWindowStart(common.ChannelQuotaWindowMonth, now)

	channelTokenUsageLock.Lock()
	channelTokenUsageByID[channelID] = &channelTokenUsage{}
	channelTokenWindowsByID[channelID] = map[string]string{
		common.ChannelQuotaWindowDay:   dayStart.Name,
		common.ChannelQuotaWindowWeek:  weekStart.Name,
		common.ChannelQuotaWindowMonth: monthStart.Name,
	}
	channelTokenUsageLock.Unlock()

	return DB.Model(&Channel{}).Where("id = ?", channelID).Updates(map[string]any{
		"token_used_day":     0,
		"token_used_week":    0,
		"token_used_month":   0,
		"token_window_day":   dayStart.Name,
		"token_window_week":  weekStart.Name,
		"token_window_month": monthStart.Name,
	}).Error
}
