package config

import (
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"monitor/internal/logger"
)

// normalize 规整页头广告位配置：去除首尾空白、补默认 alt；
// 启用状态下任一字段非法则告警并置为关闭（见 HeaderAdConfig 注释）。
func (c *HeaderAdConfig) normalize() {
	c.ImageURL = strings.TrimSpace(c.ImageURL)
	c.LinkURL = strings.TrimSpace(c.LinkURL)
	c.Alt = strings.TrimSpace(c.Alt)
	c.ExpiresAt = strings.TrimSpace(c.ExpiresAt)

	if !c.Enabled {
		return
	}

	if reason := c.invalidReason(); reason != "" {
		logger.Warn("config", "header_ad 配置无效，广告位已按关闭处理", "reason", reason)
		c.Enabled = false
		return
	}

	if c.Alt == "" {
		if u, err := url.Parse(c.LinkURL); err == nil {
			c.Alt = u.Hostname()
		}
	}
}

// invalidReason 返回启用状态下配置不合法的原因；合法时返回空串。
func (c *HeaderAdConfig) invalidReason() string {
	if c.ImageURL == "" {
		return "image_url 不能为空"
	}
	if !isSafeAdImageURL(c.ImageURL) {
		return "image_url 只允许站内路径（以单个 / 开头）或 https 地址"
	}
	if c.LinkURL == "" {
		return "link_url 不能为空"
	}
	if !isHTTPSURL(c.LinkURL) {
		return "link_url 只允许 https 地址"
	}
	if !isValidExpiryDate(c.ExpiresAt) {
		return "expires_at 格式应为 YYYY-MM-DD"
	}
	return ""
}

// isSafeAdImageURL 允许站内绝对路径（"/x"，排除协议相对的 "//host" 与反斜杠变体）或 https 绝对地址。
func isSafeAdImageURL(raw string) bool {
	if strings.HasPrefix(raw, "/") {
		return !strings.HasPrefix(raw, "//") && !strings.Contains(raw, `\`) && !containsControlOrSpace(raw)
	}
	return isHTTPSURL(raw)
}

// isHTTPSURL 要求 scheme 为 https（大小写不敏感）、主机名非空、端口（若写了）为 1-65535、
// 不含不安全字符与用户信息。拦下 javascript:/data:/http: 等 scheme，以及 "https:evil"、
// "https://:443"、"https://example.com:65536" 这类浏览器打不开的写法。
func isHTTPSURL(raw string) bool {
	if containsControlOrSpace(raw) || strings.Contains(raw, `\`) {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if !strings.EqualFold(u.Scheme, "https") || u.Hostname() == "" || u.User != nil {
		return false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return false
		}
	}
	return true
}

// containsControlOrSpace 拒绝空白、控制字符（含 C1）与格式字符（零宽空格、BOM 等）。
// 前端 HeaderAd.tsx 的 hasUnsafeChars 按同一组 Unicode 类别判定，两边保持一致。
func containsControlOrSpace(s string) bool {
	for _, r := range s {
		if r <= 0x20 || unicode.IsControl(r) || unicode.IsSpace(r) ||
			unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Z, r) {
			return true
		}
	}
	return false
}
