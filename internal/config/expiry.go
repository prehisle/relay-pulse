package config

import (
	"strings"
	"time"
)

// ExpiryTZ 是到期日判断使用的运营业务时区（中国 UTC+8，无夏令时）。
// 用固定偏移而非 time.LoadLocation("Asia/Shanghai")，避免精简 Alpine 镜像缺 tzdata 导致启动期解析失败；
// 与仓库既有先例一致（notifier/internal/notifier/channel_telegram.go 同样用 FixedZone 表示 CST）。
var ExpiryTZ = time.FixedZone("CST", 8*60*60)

// expiryDateLayout 是所有到期日字段（monitor.expires_at、header_ad.expires_at）的统一格式。
const expiryDateLayout = "2006-01-02"

// IsExpiredDate 判断到期日（格式 YYYY-MM-DD）相对 nowUTC 是否已过期。
// 到期日当天仍有效，次日 00:00（CST）起判定过期——这是运营对外承诺的口径（docs/user/sponsorship.md）。
// 赞助到期降级与页头广告位到期共用此函数，保证两处口径一致。
// 注意：不要用 UTC 天数截断实现这个判断——UTC 与 CST 相差 8 小时，会让"次日"晚触发最多 8 小时。
// 空值或解析失败一律视为未过期（不误伤未配置到期日的条目；格式错误应在配置加载期拦下）。
func IsExpiredDate(expiresAt string, nowUTC time.Time) bool {
	expiresAt = strings.TrimSpace(expiresAt)
	if expiresAt == "" {
		return false
	}

	expiresDate, err := time.ParseInLocation(expiryDateLayout, expiresAt, ExpiryTZ)
	if err != nil {
		return false
	}

	cutoff := expiresDate.AddDate(0, 0, 1) // 到期日次日 00:00 CST
	return !nowUTC.Before(cutoff)
}

// isValidExpiryDate 校验到期日字符串格式（空值视为合法 = 不设到期日）。
func isValidExpiryDate(expiresAt string) bool {
	expiresAt = strings.TrimSpace(expiresAt)
	if expiresAt == "" {
		return true
	}
	_, err := time.ParseInLocation(expiryDateLayout, expiresAt, ExpiryTZ)
	return err == nil
}
