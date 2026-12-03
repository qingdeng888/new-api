package model

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// setupChannelTokenUsageDB gives each subtest an isolated channel table so the
// counters, which live in a process-wide mirror keyed by channel id, never see
// rows from another dialect.
func setupChannelTokenUsageDB(t *testing.T, dialect string) *gorm.DB {
	t.Helper()
	var driver gorm.Dialector
	switch dialect {
	case "sqlite":
		driver = sqlite.Open(":memory:")
	case "mysql":
		dsn := os.Getenv("TEST_MYSQL_DSN")
		if dsn == "" {
			t.Skip("TEST_MYSQL_DSN is not configured")
		}
		driver = mysql.Open(dsn)
	case "postgres":
		dsn := os.Getenv("TEST_POSTGRES_DSN")
		if dsn == "" {
			t.Skip("TEST_POSTGRES_DSN is not configured")
		}
		driver = postgres.Open(dsn)
	}

	db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: "channel_token_usage_test_"}})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)

	previousDB, previousType := DB, common.MainDatabaseType()
	DB = db
	common.SetMainDatabaseType(common.DatabaseType(dialect))
	t.Cleanup(func() {
		DB = previousDB
		common.SetMainDatabaseType(previousType)
		assert.NoError(t, db.Migrator().DropTable(&Channel{}, &Ability{}))
		assert.NoError(t, sqlDB.Close())
	})

	require.NoError(t, db.AutoMigrate(&Channel{}, &Ability{}))
	return db
}

func seedLimitedChannel(t *testing.T, db *gorm.DB, limits map[string]int64) *Channel {
	t.Helper()
	channel := &Channel{
		Name:            fmt.Sprintf("limited-%d", time.Now().UnixNano()),
		Key:             "sk-test",
		Status:          common.ChannelStatusEnabled,
		TokenLimitDay:   limits["day"],
		TokenLimitWeek:  limits["week"],
		TokenLimitMonth: limits["month"],
	}
	require.NoError(t, db.Create(channel).Error)
	SeedChannelTokenUsage(channel)
	t.Cleanup(func() { ForgetChannelTokenUsage(channel.Id) })
	return channel
}

// A channel with no limit is never filtered, which keeps the existing behaviour
// for every channel that does not opt in.
func TestChannelExceedsTokenLimitIgnoresChannelWithoutLimits(t *testing.T) {
	db := setupChannelTokenUsageDB(t, "sqlite")
	channel := seedLimitedChannel(t, db, map[string]int64{"day": 0, "week": 0, "month": 0})

	AddChannelTokenUsage(channel.Id, 10_000_000)
	exceeded, window := ChannelExceedsTokenLimit(channel)
	assert.False(t, exceeded)
	assert.Empty(t, window)
}

// Tokens accumulate across every window at once, because a request counts
// against all of them.
func TestAddChannelTokenUsageAccumulatesEveryWindow(t *testing.T) {
	db := setupChannelTokenUsageDB(t, "sqlite")
	channel := seedLimitedChannel(t, db, map[string]int64{"day": 100, "week": 500, "month": 900})

	AddChannelTokenUsage(channel.Id, 40)
	AddChannelTokenUsage(channel.Id, 60)

	day, week, month := ChannelTokenUsage(channel.Id)
	assert.EqualValues(t, 100, day)
	assert.EqualValues(t, 100, week)
	assert.EqualValues(t, 100, month)

	// The stored row carries the same counters, so a restart resumes them.
	var stored Channel
	require.NoError(t, db.First(&stored, channel.Id).Error)
	assert.EqualValues(t, 100, stored.TokenUsedDay)
	assert.EqualValues(t, 100, stored.TokenUsedWeek)
	assert.EqualValues(t, 100, stored.TokenUsedMonth)
	assert.NotEmpty(t, stored.TokenWindowDay, "the stored counter is stamped with its window")
}

// The daily window is the one that bites first when it is the tightest.
func TestChannelExceedsTokenLimitReportsTheExhaustedWindow(t *testing.T) {
	db := setupChannelTokenUsageDB(t, "sqlite")
	channel := seedLimitedChannel(t, db, map[string]int64{"day": 100, "week": 500, "month": 900})

	AddChannelTokenUsage(channel.Id, 100)
	exceeded, window := ChannelExceedsTokenLimit(channel)
	assert.True(t, exceeded)
	assert.Equal(t, common.ChannelQuotaWindowDay, window)

	// A weekly limit can still stop the channel while the day window is clear.
	weekly := seedLimitedChannel(t, db, map[string]int64{"day": 10_000, "week": 50, "month": 900})
	AddChannelTokenUsage(weekly.Id, 50)
	exceeded, window = ChannelExceedsTokenLimit(weekly)
	assert.True(t, exceeded)
	assert.Equal(t, common.ChannelQuotaWindowWeek, window)
}

// A counter stamped with an ended window reads as empty, so the channel comes
// back by itself at the next window without a scheduled job.
func TestChannelExceedsTokenLimitTreatsEndedWindowAsReset(t *testing.T) {
	db := setupChannelTokenUsageDB(t, "sqlite")
	channel := seedLimitedChannel(t, db, map[string]int64{"day": 100, "week": 0, "month": 0})
	AddChannelTokenUsage(channel.Id, 100)
	exceeded, _ := ChannelExceedsTokenLimit(channel)
	require.True(t, exceeded)

	// Simulate the day having rolled over: the stored stamp no longer matches
	// the window that is open now.
	channel.TokenWindowDay = "1999-01-01"
	exceeded, window := ChannelExceedsTokenLimit(channel)
	assert.False(t, exceeded, "an ended window must not keep the channel out")
	assert.Empty(t, window)
}

// Lifting a limit clears the counter immediately, which is what makes removing
// a restriction take effect on the next request.
func TestResetChannelTokenWindowClearsStoredAndMirroredCounters(t *testing.T) {
	db := setupChannelTokenUsageDB(t, "sqlite")
	channel := seedLimitedChannel(t, db, map[string]int64{"day": 100, "week": 0, "month": 0})
	AddChannelTokenUsage(channel.Id, 100)

	require.NoError(t, ResetChannelTokenWindow(channel.Id))

	day, week, month := ChannelTokenUsage(channel.Id)
	assert.Zero(t, day)
	assert.Zero(t, week)
	assert.Zero(t, month)

	var stored Channel
	require.NoError(t, db.First(&stored, channel.Id).Error)
	assert.Zero(t, stored.TokenUsedDay)
	assert.Zero(t, stored.TokenUsedWeek)
	assert.Zero(t, stored.TokenUsedMonth)
	assert.NotEmpty(t, stored.TokenWindowDay)

	exceeded, _ := ChannelExceedsTokenLimit(channel)
	assert.False(t, exceeded)
}

// A channel that enters the cache reads its stored counters, so a process that
// restarts mid-window does not hand out a fresh allowance.
func TestSeedChannelTokenUsageResumesStoredCounter(t *testing.T) {
	db := setupChannelTokenUsageDB(t, "sqlite")
	channel := seedLimitedChannel(t, db, map[string]int64{"day": 100, "week": 0, "month": 0})
	AddChannelTokenUsage(channel.Id, 80)

	// Drop the mirror as a restart would, then seed from the row again.
	ForgetChannelTokenUsage(channel.Id)
	day, _, _ := ChannelTokenUsage(channel.Id)
	assert.Zero(t, day)

	now := common.NowInBeijing()
	window, _ := common.ChannelQuotaWindowStart(common.ChannelQuotaWindowDay, now)
	require.NoError(t, db.Model(&Channel{}).Where("id = ?", channel.Id).
		Updates(map[string]any{"token_used_day": 80, "token_window_day": window.Name}).Error)

	var reloaded Channel
	require.NoError(t, db.First(&reloaded, channel.Id).Error)
	SeedChannelTokenUsage(&reloaded)
	t.Cleanup(func() { ForgetChannelTokenUsage(channel.Id) })

	day, _, _ = ChannelTokenUsage(channel.Id)
	assert.EqualValues(t, 80, day, "a restart resumes the window in progress")

	// Seeding a row whose stamp belongs to an ended window resets it.
	stale := *channel
	stale.TokenUsedDay = 100
	stale.TokenWindowDay = "1999-01-01"
	SeedChannelTokenUsage(&stale)
	day, _, _ = ChannelTokenUsage(channel.Id)
	assert.Zero(t, day)
}

// The increment runs against a real database for every supported engine, since
// the conditional SQL is the part that could differ between them.
func TestChannelTokenUsageDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			db := setupChannelTokenUsageDB(t, dialect)
			channel := seedLimitedChannel(t, db, map[string]int64{"day": 100, "week": 0, "month": 0})

			AddChannelTokenUsage(channel.Id, 30)
			AddChannelTokenUsage(channel.Id, 70)

			var stored Channel
			require.NoError(t, db.First(&stored, channel.Id).Error)
			assert.EqualValues(t, 100, stored.TokenUsedDay)
			assert.EqualValues(t, 100, stored.TokenUsedWeek)
			assert.EqualValues(t, 100, stored.TokenUsedMonth)

			exceeded, window := ChannelExceedsTokenLimit(&stored)
			assert.True(t, exceeded)
			assert.Equal(t, common.ChannelQuotaWindowDay, window)
		})
	}
}

// The new columns must be added by the same AutoMigrate the app runs at
// startup, twice, without a second ALTER, on every supported engine.
func TestChannelTokenLimitMigrationIsIdempotent(t *testing.T) {
	cases := map[string]gorm.Dialector{}
	if dsn := os.Getenv("TEST_MYSQL_DSN"); dsn != "" {
		cases["mysql"] = mysql.Open(dsn)
	}
	if dsn := os.Getenv("TEST_POSTGRES_DSN"); dsn != "" {
		cases["postgres"] = postgres.Open(dsn)
	}
	for name, driver := range cases {
		t.Run(name, func(t *testing.T) {
			db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: "ch_mig_test_"}})
			require.NoError(t, err)
			previousDB, previousType := DB, common.MainDatabaseType()
			DB = db
			common.SetMainDatabaseType(common.DatabaseType(name))
			t.Cleanup(func() {
				DB = previousDB
				common.SetMainDatabaseType(previousType)
				assert.NoError(t, db.Migrator().DropTable(&Channel{}))
			})
			assert.NoError(t, db.Migrator().DropTable(&Channel{}))

			require.NoError(t, db.AutoMigrate(&Channel{}))
			for _, col := range []string{
				"token_limit_day", "token_limit_week", "token_limit_month",
				"token_used_day", "token_used_week", "token_used_month",
				"token_window_day", "token_window_week", "token_window_month",
			} {
				assert.True(t, db.Migrator().HasColumn(&Channel{}, col), col)
			}

			// A second migrate must succeed without altering the columns it just
			// created, which is what makes a restart safe.
			require.NoError(t, db.AutoMigrate(&Channel{}))

			// Data written before the second migrate survives it.
			ch := Channel{Name: "mig", Key: "sk", TokenLimitDay: 500, TokenUsedDay: 120, TokenWindowDay: "2026-12-03"}
			require.NoError(t, db.Create(&ch).Error)
			require.NoError(t, db.AutoMigrate(&Channel{}))
			var reloaded Channel
			require.NoError(t, db.First(&reloaded, ch.Id).Error)
			assert.EqualValues(t, 500, reloaded.TokenLimitDay)
			assert.EqualValues(t, 120, reloaded.TokenUsedDay)
			assert.Equal(t, "2026-12-03", reloaded.TokenWindowDay)
		})
	}
}
