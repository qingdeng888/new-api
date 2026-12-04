package operation_setting

import (
	"fmt"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

// UsageWindowSetting controls when usage windows roll over. Channel token
// limits and check-in rewards share it, so the two always reset at the same
// moment instead of drifting apart.
type UsageWindowSetting struct {
	// ResetHour is the Beijing hour the day, week and month windows open at.
	// A day then runs from that hour to the same hour the next day.
	ResetHour int `json:"reset_hour"`
}

var usageWindowSetting = UsageWindowSetting{
	ResetHour: common.DefaultWindowStartHour,
}

func init() {
	config.GlobalConfig.Register("usage_window_setting", &usageWindowSetting)
}

// GetUsageWindowSetting returns the configured window boundary.
func GetUsageWindowSetting() *UsageWindowSetting {
	return &usageWindowSetting
}

// ValidateUsageWindowOption rejects an hour that cannot open a window, so a bad
// save is reported instead of silently leaving the boundary unchanged.
func ValidateUsageWindowOption(key, value string) error {
	if key != "usage_window_setting.reset_hour" {
		return nil
	}
	hour, err := strconv.Atoi(value)
	if err != nil {
		return fmt.Errorf("%s must be an integer", key)
	}
	if hour < 0 || hour > 23 {
		return fmt.Errorf("%s must be between 0 and 23", key)
	}
	return nil
}

// ApplyUsageWindowStartHour pushes the configured hour into the shared clock.
// The request path reads it from common so it never has to import settings, and
// this keeps the two in step whenever the option loads or changes.
func ApplyUsageWindowStartHour() {
	common.SetWindowStartHour(usageWindowSetting.ResetHour)
}
