package model

import (
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CheckinDayLedger holds the total quota awarded in one check-in day. The row
// exists so the daily cap can be enforced with a single conditional UPDATE:
// reading the day's sum and then inserting would let two simultaneous
// check-ins both see room and overshoot the cap.
//
// Day is the window's opening date in Beijing time, so a new row appears when
// the 08:00 boundary passes and the old rows simply stop being referenced.
type CheckinDayLedger struct {
	Day       string `json:"day" gorm:"primaryKey;type:varchar(10)"`
	Awarded   int64  `json:"awarded" gorm:"not null;default:0"`
	UpdatedAt int64  `json:"updated_at" gorm:"bigint"`
}

func (CheckinDayLedger) TableName() string {
	return "checkin_day_ledgers"
}

// checkinDayBounds returns the Unix range of the check-in day holding now.
func checkinDayBounds(now time.Time) (start, end time.Time) {
	start = common.BeijingCheckinWindowStart(now)
	return start, start.AddDate(0, 0, 1)
}

// CheckinDailyAwarded reports the total quota awarded in the check-in day that
// holds now. It prefers the ledger row and falls back to summing the check-in
// records, which is what lets an upgrade pick up awards made before the ledger
// existed.
func CheckinDailyAwarded(now time.Time) (int64, error) {
	day := common.BeijingCheckinWindowName(now)

	var ledger CheckinDayLedger
	err := DB.Where("day = ?", day).Take(&ledger).Error
	if err == nil {
		return ledger.Awarded, nil
	}
	if err != gorm.ErrRecordNotFound {
		return 0, err
	}

	start, end := checkinDayBounds(now)
	var total int64
	err = DB.Model(&Checkin{}).
		Where("created_at >= ? AND created_at < ?", start.Unix(), end.Unix()).
		Select("COALESCE(SUM(quota_awarded), 0)").
		Scan(&total).Error
	return total, err
}

// reserveCheckinDailyQuota claims quota against the check-in day's cap inside
// the caller's transaction and reports whether the claim fit. A cap of zero
// always fits. The ledger row is created on first use, seeded with the awards
// already recorded for the day so an upgrade does not hand out a second full
// allowance.
func reserveCheckinDailyQuota(tx *gorm.DB, now time.Time, quota int) (bool, error) {
	limit := operation_setting.GetCheckinDailyQuotaLimit()
	if limit <= 0 {
		return true, nil
	}

	day := common.BeijingCheckinWindowName(now)
	start, end := checkinDayBounds(now)

	var seeded int64
	if err := tx.Model(&Checkin{}).
		Where("created_at >= ? AND created_at < ?", start.Unix(), end.Unix()).
		Select("COALESCE(SUM(quota_awarded), 0)").
		Scan(&seeded).Error; err != nil {
		return false, err
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).
		Create(&CheckinDayLedger{Day: day, Awarded: seeded, UpdatedAt: now.Unix()}).Error; err != nil {
		return false, err
	}

	// The condition is part of the UPDATE, so the row lock decides the winner
	// when two check-ins land at once.
	result := tx.Model(&CheckinDayLedger{}).
		Where("day = ? AND awarded + ? <= ?", day, quota, limit).
		Updates(map[string]any{
			"awarded":    gorm.Expr("awarded + ?", quota),
			"updated_at": now.Unix(),
		})
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected == 1, nil
}

// releaseCheckinDailyQuota returns a reservation that could not be completed,
// so a failed check-in does not consume part of the day's allowance.
func releaseCheckinDailyQuota(tx *gorm.DB, now time.Time, quota int) {
	limit := operation_setting.GetCheckinDailyQuotaLimit()
	if limit <= 0 || quota <= 0 {
		return
	}
	day := common.BeijingCheckinWindowName(now)
	if err := tx.Model(&CheckinDayLedger{}).
		Where("day = ? AND awarded >= ?", day, quota).
		Update("awarded", gorm.Expr("awarded - ?", quota)).Error; err != nil {
		common.SysError(common.LogText("failed to release check-in daily quota: day=%s, quota=%d, error=%v", day, quota, err))
	}
}
