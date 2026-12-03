package operation_setting

import "github.com/QuantumNous/new-api/setting/config"

// CheckinSetting 签到功能配置
type CheckinSetting struct {
	Enabled  bool `json:"enabled"`   // 是否启用签到功能
	MinQuota int  `json:"min_quota"` // 签到最小额度奖励
	MaxQuota int  `json:"max_quota"` // 签到最大额度奖励
	// DailyQuotaLimit caps what all users together may be awarded in one
	// check-in day. Zero leaves the total uncapped. The day opens at 08:00
	// Beijing time, so the allowance also resets then.
	DailyQuotaLimit int `json:"daily_quota_limit"`
}

// 默认配置
var checkinSetting = CheckinSetting{
	Enabled:         false, // 默认关闭
	MinQuota:        1000,  // 默认最小额度 1000 (约 0.002 USD)
	MaxQuota:        10000, // 默认最大额度 10000 (约 0.02 USD)
	DailyQuotaLimit: 0,     // 默认不限总额度
}

func init() {
	// 注册到全局配置管理器
	config.GlobalConfig.Register("checkin_setting", &checkinSetting)
}

// GetCheckinSetting 获取签到配置
func GetCheckinSetting() *CheckinSetting {
	return &checkinSetting
}

// IsCheckinEnabled 是否启用签到功能
func IsCheckinEnabled() bool {
	return checkinSetting.Enabled
}

// GetCheckinQuotaRange 获取签到额度范围
func GetCheckinQuotaRange() (min, max int) {
	return checkinSetting.MinQuota, checkinSetting.MaxQuota
}

// GetCheckinDailyQuotaLimit returns the total quota all users may be awarded in
// one check-in day, or 0 when the total is uncapped.
func GetCheckinDailyQuotaLimit() int {
	return checkinSetting.DailyQuotaLimit
}
