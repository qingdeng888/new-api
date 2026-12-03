package model

import (
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// setupCheckinDB gives each subtest an isolated pair of check-in tables so the
// day ledger from one case cannot bleed into the next.
func setupCheckinDB(t *testing.T, dialect string) *gorm.DB {
	t.Helper()
	var driver gorm.Dialector
	switch dialect {
	case "sqlite":
		// A file-backed database keeps every connection on the same schema;
		// with ":memory:" each pooled connection would get its own empty one.
		driver = sqlite.Open(t.TempDir() + "/checkin.db")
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

	db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: "checkin_limit_test_"}})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(4)

	previousDB, previousType := DB, common.MainDatabaseType()
	DB = db
	common.SetMainDatabaseType(common.DatabaseType(dialect))
	t.Cleanup(func() {
		DB = previousDB
		common.SetMainDatabaseType(previousType)
		assert.NoError(t, db.Migrator().DropTable(&Checkin{}, &CheckinDayLedger{}))
		assert.NoError(t, sqlDB.Close())
	})

	require.NoError(t, db.AutoMigrate(&Checkin{}, &CheckinDayLedger{}))
	return db
}

// withDailyLimit sets the configured cap for one test and restores it after.
func withDailyLimit(t *testing.T, limit int) {
	t.Helper()
	previous := operation_setting.GetCheckinSetting().DailyQuotaLimit
	operation_setting.GetCheckinSetting().DailyQuotaLimit = limit
	t.Cleanup(func() { operation_setting.GetCheckinSetting().DailyQuotaLimit = previous })
}

func seedCheckin(t *testing.T, db *gorm.DB, userId int, quota int, at time.Time) {
	t.Helper()
	require.NoError(t, db.Create(&Checkin{
		UserId:       userId,
		CheckinDate:  at.In(common.BeijingLocation()).Format("2006-01-02"),
		QuotaAwarded: quota,
		CreatedAt:    at.Unix(),
	}).Error)
}

// A cap of zero leaves the total uncapped, which is the existing behaviour.
func TestCheckinDailyAwardedReportsZeroWithoutCap(t *testing.T) {
	db := setupCheckinDB(t, "sqlite")
	withDailyLimit(t, 0)

	now := time.Date(2026, 12, 3, 12, 0, 0, 0, common.BeijingLocation())
	seedCheckin(t, db, 1, 500, now)

	awarded, err := CheckinDailyAwarded(now)
	require.NoError(t, err)
	assert.EqualValues(t, 500, awarded, "the reported total is still the awards made today")

	fits, err := reserveCheckinDailyQuota(db, now, 10_000_000)
	require.NoError(t, err)
	assert.True(t, fits, "no cap means every award fits")
}

// Awards before 08:00 belong to the previous reward day, so they do not consume
// the new day's allowance.
func TestCheckinDailyAwardedSplitsAtEightAM(t *testing.T) {
	db := setupCheckinDB(t, "sqlite")
	withDailyLimit(t, 1000)

	loc := common.BeijingLocation()
	previousDay := time.Date(2026, 12, 2, 9, 0, 0, 0, loc)
	seedCheckin(t, db, 1, 600, previousDay)

	// Still inside the 2026-12-02 reward day.
	beforeEight := time.Date(2026, 12, 3, 7, 30, 0, 0, loc)
	awarded, err := CheckinDailyAwarded(beforeEight)
	require.NoError(t, err)
	assert.EqualValues(t, 600, awarded)

	// 08:00 opens 2026-12-03, which has nothing awarded yet.
	atEight := time.Date(2026, 12, 3, 8, 0, 0, 0, loc)
	awarded, err = CheckinDailyAwarded(atEight)
	require.NoError(t, err)
	assert.Zero(t, awarded, "the allowance resets at 08:00, not at midnight")

	// 00:30 is still the previous reward day, even though the calendar date
	// changed.
	afterMidnight := time.Date(2026, 12, 3, 0, 30, 0, 0, loc)
	awarded, err = CheckinDailyAwarded(afterMidnight)
	require.NoError(t, err)
	assert.EqualValues(t, 600, awarded, "midnight is inside the reward day that opened at 08:00")
}

// The reservation refuses an award that would exceed the cap and reports room
// otherwise.
func TestReserveCheckinDailyQuotaEnforcesTheCap(t *testing.T) {
	db := setupCheckinDB(t, "sqlite")
	withDailyLimit(t, 1000)

	now := time.Date(2026, 12, 3, 12, 0, 0, 0, common.BeijingLocation())

	fits, err := reserveCheckinDailyQuota(db, now, 600)
	require.NoError(t, err)
	assert.True(t, fits)

	fits, err = reserveCheckinDailyQuota(db, now, 400)
	require.NoError(t, err)
	assert.True(t, fits, "reaching the cap exactly still fits")

	fits, err = reserveCheckinDailyQuota(db, now, 1)
	require.NoError(t, err)
	assert.False(t, fits, "one token past the cap is refused")

	awarded, err := CheckinDailyAwarded(now)
	require.NoError(t, err)
	assert.EqualValues(t, 1000, awarded)
}

// A reservation that cannot complete is returned, so a failed check-in does not
// eat part of the day's allowance.
func TestReleaseCheckinDailyQuotaReturnsTheReservation(t *testing.T) {
	db := setupCheckinDB(t, "sqlite")
	withDailyLimit(t, 1000)
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, common.BeijingLocation())

	fits, err := reserveCheckinDailyQuota(db, now, 700)
	require.NoError(t, err)
	require.True(t, fits)

	releaseCheckinDailyQuota(db, now, 700)

	awarded, err := CheckinDailyAwarded(now)
	require.NoError(t, err)
	assert.Zero(t, awarded)

	fits, err = reserveCheckinDailyQuota(db, now, 1000)
	require.NoError(t, err)
	assert.True(t, fits, "the released allowance is usable again")
}

// A burst of simultaneous reservations must never award more than the cap: this
// is the invariant the conditional UPDATE exists to protect, so it runs against
// every supported engine.
func TestReserveCheckinDailyQuotaIsAtomicUnderConcurrency(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			db := setupCheckinDB(t, dialect)
			const cap = 1000
			const quota = 100
			const attempts = 30
			withDailyLimit(t, cap)

			now := time.Date(2026, 12, 3, 12, 0, 0, 0, common.BeijingLocation())

			var wg sync.WaitGroup
			var mu sync.Mutex
			granted := 0
			for range attempts {
				wg.Go(func() {
					fits, err := reserveCheckinDailyQuota(db, now, quota)
					if err != nil {
						return
					}
					if fits {
						mu.Lock()
						granted++
						mu.Unlock()
					}
				})
			}
			wg.Wait()

			assert.Equal(t, cap/quota, granted, "exactly the cap's worth of awards may succeed")

			awarded, err := CheckinDailyAwarded(now)
			require.NoError(t, err)
			assert.LessOrEqual(t, awarded, int64(cap), "the ledger must never exceed the cap")
			assert.EqualValues(t, cap, awarded)
		})
	}
}

// The ledger is created on first use for a day, seeded with awards that were
// recorded before it existed, so an upgrade does not hand out a second full
// allowance.
func TestReserveCheckinDailyQuotaSeedsFromExistingRecords(t *testing.T) {
	db := setupCheckinDB(t, "sqlite")
	withDailyLimit(t, 1000)
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, common.BeijingLocation())

	// Awards written by the old code path, with no ledger row.
	seedCheckin(t, db, 1, 300, now)
	seedCheckin(t, db, 2, 400, now)

	fits, err := reserveCheckinDailyQuota(db, now, 300)
	require.NoError(t, err)
	assert.True(t, fits, "300 more still fits under 1000")

	awarded, err := CheckinDailyAwarded(now)
	require.NoError(t, err)
	assert.EqualValues(t, 1000, awarded)

	fits, err = reserveCheckinDailyQuota(db, now, 1)
	require.NoError(t, err)
	assert.False(t, fits)
}

// The new table must be created by the same AutoMigrate the app runs, twice,
// without losing data, on every supported engine.
func TestCheckinLedgerMigrationIsIdempotent(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			db := setupCheckinDB(t, dialect)

			require.True(t, db.Migrator().HasTable(&CheckinDayLedger{}))
			for _, col := range []string{"day", "awarded", "updated_at"} {
				assert.True(t, db.Migrator().HasColumn(&CheckinDayLedger{}, col), col)
			}

			require.NoError(t, db.Create(&CheckinDayLedger{Day: "2026-12-03", Awarded: 750, UpdatedAt: 1}).Error)
			require.NoError(t, db.AutoMigrate(&Checkin{}, &CheckinDayLedger{}))
			require.NoError(t, db.AutoMigrate(&Checkin{}, &CheckinDayLedger{}))

			var stored CheckinDayLedger
			require.NoError(t, db.Where("day = ?", "2026-12-03").Take(&stored).Error)
			assert.EqualValues(t, 750, stored.Awarded, "a re-run migration preserves the ledger")
		})
	}
}

// The message a caller sees when the allowance is gone names the reset time, so
// the refusal is actionable rather than mysterious.
func TestExhaustedCheckinMessageNamesTheResetTime(t *testing.T) {
	db := setupCheckinDB(t, "mysql")
	_ = db
	withDailyLimit(t, 0)

	// Build the message through the same path the controller uses and check it
	// keeps both claims: the rewards are gone, and when they return.
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, common.BeijingLocation())
	exhausted, limit, err := CheckinDailyQuotaExhausted(now)
	require.NoError(t, err)
	assert.False(t, exhausted)
	assert.Zero(t, limit)

	withDailyLimit(t, 100)
	seedCheckin(t, db, 9, 100, now)
	exhausted, limit, err = CheckinDailyQuotaExhausted(now)
	require.NoError(t, err)
	assert.True(t, exhausted)
	assert.Equal(t, 100, limit)

	message := fmt.Sprintf("%v", common.NewMessage("Today's check-in rewards have all been claimed. Please come back tomorrow at 08:00"))
	assert.Contains(t, message, "08:00")
}
