package automove

import (
	"time"

	"monitor/internal/config"
)

// sponsorExpiryTZ 是赞助到期判断的业务时区，与 config.ExpiryTZ 同一对象（测试按它计算"今天"）。
var sponsorExpiryTZ = config.ExpiryTZ

// isSponsorExpired 判断赞助到期日（monitor.ExpiresAt，格式 YYYY-MM-DD）相对 nowUTC 是否已过期。
// 口径（到期日当天有效、次日 00:00 CST 起过期）统一由 config.IsExpiredDate 定义，
// 页头广告位到期也用同一函数，避免两套标准。
func isSponsorExpired(expiresAt string, nowUTC time.Time) bool {
	return config.IsExpiredDate(expiresAt, nowUTC)
}
