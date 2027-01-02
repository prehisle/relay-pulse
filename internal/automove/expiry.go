package automove

import (
	"strings"
	"time"

	"monitor/internal/config"
	"monitor/internal/storage"
)

// sponsorExpiryTZ 是赞助到期判断的业务时区，与 config.ExpiryTZ 同一对象（测试按它计算"今天"）。
var sponsorExpiryTZ = config.ExpiryTZ

// isSponsorExpired 判断赞助到期日（monitor.ExpiresAt，格式 YYYY-MM-DD）相对 nowUTC 是否已过期。
// 口径（到期日当天有效、次日 00:00 CST 起过期）统一由 config.IsExpiredDate 定义，
// 页头广告位到期也用同一函数，避免两套标准。
func isSponsorExpired(expiresAt string, nowUTC time.Time) bool {
	return config.IsExpiredDate(expiresAt, nowUTC)
}

// expiredSponsorKeys 收集赞助已到期、需要降为 pulse 的根监测项，值为到期日（仅用于日志）。
// 到期日当天仍有效，次日起降级。只降等级、不涉及板位，所以配置为冷板的通道也算在内。
// 等级不高于 pulse 的跳过，避免把低等级「升级」成 pulse；子模型行由 ApplyOverrides 随父行继承。
func expiredSponsorKeys(monitors []config.ServiceConfig, nowUTC time.Time) map[storage.MonitorKey]string {
	keys := make(map[storage.MonitorKey]string)
	for _, m := range monitors {
		if m.Disabled || m.Hidden || strings.TrimSpace(m.Parent) != "" {
			continue
		}
		if m.SponsorLevel.Weight() <= config.SponsorLevelPulse.Weight() || !isSponsorExpired(m.ExpiresAt, nowUTC) {
			continue
		}
		keys[storage.MonitorKey{
			Provider: m.Provider,
			Service:  m.Service,
			Channel:  m.Channel,
			Model:    m.Model,
		}] = strings.TrimSpace(m.ExpiresAt)
	}
	return keys
}

// sponsorExpiryOverrides 生成只含赞助降级、不含任何板位的 override，供自动移板关闭时使用。
func sponsorExpiryOverrides(monitors []config.ServiceConfig, nowUTC time.Time) map[storage.MonitorKey]MonitorOverride {
	expired := expiredSponsorKeys(monitors, nowUTC)
	overrides := make(map[storage.MonitorKey]MonitorOverride, len(expired))
	for key := range expired {
		overrides[key] = MonitorOverride{SponsorLevel: config.SponsorLevelPulse}
	}
	return overrides
}
