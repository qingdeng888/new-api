package operation_setting

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
)

// An hour that cannot open a window is rejected at save time, so the boundary
// can never be left in a state the request path cannot resolve.
func TestValidateUsageWindowOptionRejectsInvalidHours(t *testing.T) {
	assert.NoError(t, ValidateUsageWindowOption("usage_window_setting.reset_hour", "0"))
	assert.NoError(t, ValidateUsageWindowOption("usage_window_setting.reset_hour", "8"))
	assert.NoError(t, ValidateUsageWindowOption("usage_window_setting.reset_hour", "23"))

	assert.Error(t, ValidateUsageWindowOption("usage_window_setting.reset_hour", "-1"))
	assert.Error(t, ValidateUsageWindowOption("usage_window_setting.reset_hour", "24"))
	assert.Error(t, ValidateUsageWindowOption("usage_window_setting.reset_hour", "abc"))
	assert.Error(t, ValidateUsageWindowOption("usage_window_setting.reset_hour", "8.5"))

	// Other keys are not this validator's business.
	assert.NoError(t, ValidateUsageWindowOption("checkin_setting.min_quota", "not-a-number"))
}

// Applying the setting is what makes the change reach the request path, which
// reads the boundary from common.
func TestApplyUsageWindowStartHourPropagatesToCommon(t *testing.T) {
	previousHour := GetUsageWindowSetting().ResetHour
	previousCommon := common.WindowStartHour()
	t.Cleanup(func() {
		GetUsageWindowSetting().ResetHour = previousHour
		common.SetWindowStartHour(previousCommon)
	})

	for _, hour := range []int{0, 6, 8, 23} {
		GetUsageWindowSetting().ResetHour = hour
		ApplyUsageWindowStartHour()
		assert.Equal(t, hour, common.WindowStartHour())
	}

	// An out-of-range value is ignored rather than stored, so a bad option
	// cannot make the windows unresolvable.
	GetUsageWindowSetting().ResetHour = 42
	ApplyUsageWindowStartHour()
	assert.Equal(t, 23, common.WindowStartHour())
}

// A changed boundary moves the window a request falls into: at 03:00 an 08:00
// boundary still belongs to yesterday, while a midnight boundary has already
// opened today.
func TestChangingTheResetHourMovesTheDayWindow(t *testing.T) {
	previousHour := GetUsageWindowSetting().ResetHour
	previousCommon := common.WindowStartHour()
	t.Cleanup(func() {
		GetUsageWindowSetting().ResetHour = previousHour
		common.SetWindowStartHour(previousCommon)
	})

	instant := time.Date(2026, 12, 4, 3, 0, 0, 0, common.BeijingLocation())

	GetUsageWindowSetting().ResetHour = 8
	ApplyUsageWindowStartHour()
	day, ok := common.ChannelQuotaWindowStart(common.ChannelQuotaWindowDay, instant)
	assert.True(t, ok)
	assert.Equal(t, "2026-12-03", day.Name, "03:00 is before the 08:00 boundary")

	GetUsageWindowSetting().ResetHour = 0
	ApplyUsageWindowStartHour()
	day, ok = common.ChannelQuotaWindowStart(common.ChannelQuotaWindowDay, instant)
	assert.True(t, ok)
	assert.Equal(t, "2026-12-04", day.Name, "03:00 is after the midnight boundary")
}
