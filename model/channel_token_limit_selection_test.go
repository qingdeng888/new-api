package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// resetChannelCaches isolates one test from the process-wide channel cache.
func resetChannelCaches(t *testing.T) {
	t.Helper()
	channelSyncLock.Lock()
	previousByID := channelsIDM
	previousGroups := group2model2channels
	channelsIDM = map[int]*Channel{}
	group2model2channels = map[string]map[string][]int{}
	channelSyncLock.Unlock()
	t.Cleanup(func() {
		channelSyncLock.Lock()
		channelsIDM = previousByID
		group2model2channels = previousGroups
		channelSyncLock.Unlock()
	})
}

// This is the end-to-end path a real request follows: a channel is stored, the
// cache is built the way startup builds it, the relay adds the tokens it spent,
// and the selector then refuses the channel. Nothing here calls the internal
// helpers directly except the two public entry points the relay and the cache
// use.
func TestExhaustedChannelIsNotSelected(t *testing.T) {
	db := setupChannelTokenUsageDB(t, "sqlite")
	resetChannelCaches(t)

	previousCache := common.MemoryCacheEnabled
	common.MemoryCacheEnabled = true
	t.Cleanup(func() { common.MemoryCacheEnabled = previousCache })

	const modelName = "gpt-4o"
	channel := &Channel{
		Name:          "limited-channel",
		Key:           "sk-test",
		Status:        common.ChannelStatusEnabled,
		Group:         "default",
		Models:        modelName,
		TokenLimitDay: 1000,
	}
	require.NoError(t, db.Create(channel).Error)
	// The ability row is what maps a model to the channel in the cache.
	require.NoError(t, db.Create(&Ability{
		Group:     "default",
		Model:     modelName,
		ChannelId: channel.Id,
		Enabled:   true,
	}).Error)

	InitChannelCache()
	t.Cleanup(func() { ForgetChannelTokenUsage(channel.Id) })

	selectChannel := func() (*Channel, error) {
		return GetRandomSatisfiedChannel("default", modelName, 0, nil)
	}

	// Before any usage the channel is selectable.
	selected, err := selectChannel()
	require.NoError(t, err)
	require.NotNil(t, selected, "a channel under its limit must be selectable")
	assert.Equal(t, channel.Id, selected.Id)

	// The relay records 999 tokens: still under the cap.
	AddChannelTokenUsage(channel.Id, 999)
	selected, err = selectChannel()
	require.NoError(t, err)
	require.NotNil(t, selected, "999 of 1000 is still selectable")

	// One more token reaches the cap, and the channel must drop out.
	AddChannelTokenUsage(channel.Id, 1)
	selected, err = selectChannel()
	require.NoError(t, err)
	assert.Nil(t, selected, "a channel at its daily limit must not be selected")

	// The selector is what reports the model as unavailable, so a model served
	// only by this channel now has nowhere to go.
	assert.True(t, func() bool {
		exceeded, window := ChannelExceedsTokenLimit(channel)
		return exceeded && window == common.ChannelQuotaWindowDay
	}())
}

// A weekly or monthly cap must stop selection on its own, even when the daily
// window still has room.
func TestChannelStopsOnTheTightestConfiguredWindow(t *testing.T) {
	db := setupChannelTokenUsageDB(t, "sqlite")
	resetChannelCaches(t)

	previousCache := common.MemoryCacheEnabled
	common.MemoryCacheEnabled = true
	t.Cleanup(func() { common.MemoryCacheEnabled = previousCache })

	const modelName = "claude-3-5-sonnet"
	channel := &Channel{
		Name:           "weekly-limited",
		Key:            "sk-test",
		Status:         common.ChannelStatusEnabled,
		Group:          "default",
		Models:         modelName,
		TokenLimitDay:  100_000,
		TokenLimitWeek: 500,
	}
	require.NoError(t, db.Create(channel).Error)
	require.NoError(t, db.Create(&Ability{
		Group: "default", Model: modelName, ChannelId: channel.Id, Enabled: true,
	}).Error)

	InitChannelCache()
	t.Cleanup(func() { ForgetChannelTokenUsage(channel.Id) })

	selected, err := GetRandomSatisfiedChannel("default", modelName, 0, nil)
	require.NoError(t, err)
	require.NotNil(t, selected)

	// The weekly budget runs out while the daily one is barely touched.
	AddChannelTokenUsage(channel.Id, 500)

	selected, err = GetRandomSatisfiedChannel("default", modelName, 0, nil)
	require.NoError(t, err)
	assert.Nil(t, selected, "the weekly limit must stop the channel on its own")

	exceeded, window := ChannelExceedsTokenLimit(channel)
	assert.True(t, exceeded)
	assert.Equal(t, common.ChannelQuotaWindowWeek, window)
}

// Lifting the limit brings the channel back on the very next selection, which is
// what "cancelling the limit takes effect immediately" has to mean.
func TestChannelReturnsWhenTheLimitIsLifted(t *testing.T) {
	db := setupChannelTokenUsageDB(t, "sqlite")
	resetChannelCaches(t)

	previousCache := common.MemoryCacheEnabled
	common.MemoryCacheEnabled = true
	t.Cleanup(func() { common.MemoryCacheEnabled = previousCache })

	const modelName = "gpt-4o-mini"
	channel := &Channel{
		Name:          "limit-then-lift",
		Key:           "sk-test",
		Status:        common.ChannelStatusEnabled,
		Group:         "default",
		Models:        modelName,
		TokenLimitDay: 100,
	}
	require.NoError(t, db.Create(channel).Error)
	require.NoError(t, db.Create(&Ability{
		Group: "default", Model: modelName, ChannelId: channel.Id, Enabled: true,
	}).Error)

	InitChannelCache()
	t.Cleanup(func() { ForgetChannelTokenUsage(channel.Id) })

	AddChannelTokenUsage(channel.Id, 100)
	selected, err := GetRandomSatisfiedChannel("default", modelName, 0, nil)
	require.NoError(t, err)
	assert.Nil(t, selected)

	// The administrator clears the limit; the counter is reset and the cache is
	// rebuilt, exactly as the update handler does.
	require.NoError(t, db.Model(&Channel{}).Where("id = ?", channel.Id).
		Updates(map[string]any{"token_limit_day": 0}).Error)
	require.NoError(t, ResetChannelTokenWindow(channel.Id))
	InitChannelCache()

	selected, err = GetRandomSatisfiedChannel("default", modelName, 0, nil)
	require.NoError(t, err)
	assert.NotNil(t, selected, "clearing the limit must restore the channel immediately")
}

// The stored row is what the cache reads after a restart, so a channel that was
// at its limit before the restart must still be refused afterwards.
func TestExhaustedChannelStaysExhaustedAfterRestart(t *testing.T) {
	db := setupChannelTokenUsageDB(t, "sqlite")
	resetChannelCaches(t)

	previousCache := common.MemoryCacheEnabled
	common.MemoryCacheEnabled = true
	t.Cleanup(func() { common.MemoryCacheEnabled = previousCache })

	const modelName = "deepseek-chat"
	channel := &Channel{
		Name:          "restart-limited",
		Key:           "sk-test",
		Status:        common.ChannelStatusEnabled,
		Group:         "default",
		Models:        modelName,
		TokenLimitDay: 200,
	}
	require.NoError(t, db.Create(channel).Error)
	require.NoError(t, db.Create(&Ability{
		Group: "default", Model: modelName, ChannelId: channel.Id, Enabled: true,
	}).Error)

	InitChannelCache()
	AddChannelTokenUsage(channel.Id, 200)

	selected, err := GetRandomSatisfiedChannel("default", modelName, 0, nil)
	require.NoError(t, err)
	assert.Nil(t, selected)

	// Drop the in-memory mirror and rebuild from the database, as a restart does.
	ForgetChannelTokenUsage(channel.Id)
	InitChannelCache()
	t.Cleanup(func() { ForgetChannelTokenUsage(channel.Id) })

	selected, err = GetRandomSatisfiedChannel("default", modelName, 0, nil)
	require.NoError(t, err)
	assert.Nil(t, selected, "the counter survives a restart, so the channel stays out")
}

// The default deployment runs without the memory cache, so selection reads the
// database directly. This path must honour the limit too: it was the one the
// live test found broken while the cached path already worked.
func TestExhaustedChannelIsNotSelectedWithoutMemoryCache(t *testing.T) {
	db := setupChannelTokenUsageDB(t, "sqlite")
	resetChannelCaches(t)

	previousCache := common.MemoryCacheEnabled
	common.MemoryCacheEnabled = false
	t.Cleanup(func() { common.MemoryCacheEnabled = previousCache })

	const modelName = "gpt-4o"
	channel := &Channel{
		Name:          "db-path-limited",
		Key:           "sk-test",
		Status:        common.ChannelStatusEnabled,
		Group:         "default",
		Models:        modelName,
		TokenLimitDay: 500,
	}
	require.NoError(t, db.Create(channel).Error)
	require.NoError(t, db.Create(&Ability{
		Group: "default", Model: modelName, ChannelId: channel.Id, Enabled: true,
	}).Error)
	t.Cleanup(func() { ForgetChannelTokenUsage(channel.Id) })

	// With the cache disabled the selector goes through GetChannel, which reads
	// the channel rows from the database.
	selected, err := GetChannel("default", modelName, 0, nil)
	require.NoError(t, err)
	require.NotNil(t, selected, "a channel under its limit must be selectable")

	AddChannelTokenUsage(channel.Id, 500)

	selected, err = GetChannel("default", modelName, 0, nil)
	require.NoError(t, err)
	assert.Nil(t, selected, "the database path must also refuse an exhausted channel")
}

// Clearing a limit is written through a map because the struct update skips
// zero values; this proves the helper actually stores a zero.
func TestUpdateChannelTokenLimitsStoresZero(t *testing.T) {
	db := setupChannelTokenUsageDB(t, "sqlite")
	channel := seedLimitedChannel(t, db, map[string]int64{"day": 900, "week": 0, "month": 0})
	require.NoError(t, db.Model(&Channel{}).Where("id = ?", channel.Id).
		Updates(map[string]any{"token_used_day": 900}).Error)

	require.NoError(t, UpdateChannelTokenLimits(channel.Id, map[string]any{
		"token_limit_day": 0,
	}))

	var stored Channel
	require.NoError(t, db.First(&stored, channel.Id).Error)
	assert.Zero(t, stored.TokenLimitDay, "clearing a limit must persist a zero")

	// A value the caller did not name is left alone.
	require.NoError(t, UpdateChannelTokenLimits(channel.Id, map[string]any{
		"token_limit_day": 250,
	}))
	require.NoError(t, db.First(&stored, channel.Id).Error)
	assert.EqualValues(t, 250, stored.TokenLimitDay)

	// Only the three limit columns may be written through this helper.
	require.NoError(t, UpdateChannelTokenLimits(channel.Id, map[string]any{
		"used_quota": 12345,
	}))
	require.NoError(t, db.First(&stored, channel.Id).Error)
	assert.Zero(t, stored.UsedQuota, "unrelated columns are rejected")
}
