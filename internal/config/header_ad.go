package config

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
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
		return "image_url 只允许站内素材 /ads/<文件名>（png/jpg/webp）或 https 地址"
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

// AdsDirName 是配置目录下存放页头广告素材的子目录名，对外路径为 /ads/<文件名>。
const AdsDirName = "ads"

// adsURLPrefix 是站内素材的对外路径前缀。
const adsURLPrefix = "/" + AdsDirName + "/"

// maxAdAssetBytes 是站内素材的大小上限（文档建议 200KB 以内，这里只挡明显放错的文件）。
const maxAdAssetBytes = 1 << 20

// adAssetNamePattern 限定站内素材文件名：单层文件名、只含字母数字与 ._-，扩展名为静态位图。
// 刻意不收 svg（同源直开时内嵌脚本会在本站域名下执行）与 gif（不接受动画广告）。
var adAssetNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.(?i:png|jpe?g|webp)$`)

// adAssetContentTypes 按扩展名给出响应 Content-Type（与 adAssetNamePattern 的扩展名一一对应）。
var adAssetContentTypes = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".webp": "image/webp",
}

// isSafeAdImageURL 允许站内素材 "/ads/<合法文件名>" 或 https 绝对地址。
func isSafeAdImageURL(raw string) bool {
	if name, ok := strings.CutPrefix(raw, adsURLPrefix); ok {
		return adAssetNamePattern.MatchString(name)
	}
	return isHTTPSURL(raw)
}

// resolveAsset 在加载配置时核对站内素材：文件必须存在于 <configDir>/ads/、是普通文件（不跟随符号链接）、
// 不超过 maxAdAssetBytes。不满足则告警并关闭广告——与值校验同一取舍，不让整份配置失败。
// 通过时记下绝对路径供 /ads/ 路由读取。https 素材不涉及本地文件。
func (c *HeaderAdConfig) resolveAsset(configDir string) {
	c.AssetPath = ""
	if !c.Enabled || !strings.HasPrefix(c.ImageURL, adsURLPrefix) {
		return
	}
	path := filepath.Join(configDir, AdsDirName, strings.TrimPrefix(c.ImageURL, adsURLPrefix))
	info, err := os.Lstat(path)
	reason := ""
	switch {
	case err != nil:
		reason = "素材文件不存在或不可读: " + err.Error()
	case !info.Mode().IsRegular():
		reason = "素材必须是普通文件（不支持目录或符号链接）"
	case info.Size() > maxAdAssetBytes:
		reason = "素材文件超过 1MB"
	}
	if reason != "" {
		logger.Warn("config", "header_ad 素材无效，广告位已按关闭处理", "image_url", c.ImageURL, "reason", reason)
		c.Enabled = false
		return
	}
	c.AssetPath = path
}

// AssetFor 返回当前正在投放的站内素材：只有请求的文件名恰好是配置里那一个、且广告在 nowUTC 有效时才返回，
// 其余一律视为不存在——/ads/ 路由因此只暴露一个文件，不需要做目录遍历防护或列目录处理。
func (c *HeaderAdConfig) AssetFor(name string, nowUTC time.Time) (path, contentType string, ok bool) {
	if c.AssetPath == "" || !c.ActiveAt(nowUTC) || adsURLPrefix+name != c.ImageURL {
		return "", "", false
	}
	ct, known := adAssetContentTypes[strings.ToLower(filepath.Ext(name))]
	if !known {
		return "", "", false
	}
	return c.AssetPath, ct, true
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
