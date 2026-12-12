package config

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	"monitor/internal/logger"
)

// normalize 规整页头广告位配置：去除首尾空白、补默认 alt；
// 启用状态下任一字段非法则告警并置为关闭（见 HeaderAdConfig 注释）。
func (c *HeaderAdConfig) normalize() {
	c.ImageURL = strings.TrimSpace(c.ImageURL)
	c.ImageURLLight = strings.TrimSpace(c.ImageURLLight)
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
	if c.ImageURLLight != "" && !isSafeAdImageURL(c.ImageURLLight) {
		return "image_url_light 只允许站内素材 /ads/<文件名>（png/jpg/webp）或 https 地址"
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

// adAssetSignatures 按扩展名给出文件头魔数校验：扩展名对、内容不对（如改名的 GIF/SVG）一律拒绝。
var adAssetSignatures = map[string]func([]byte) bool{
	".png":  func(b []byte) bool { return bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")) },
	".jpg":  func(b []byte) bool { return bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}) },
	".jpeg": func(b []byte) bool { return bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}) },
	".webp": func(b []byte) bool { return len(b) >= 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP" },
}

// openAdFile 安全地打开 adsDir 下的素材，加载配置时的核对与 HTTP 请求时的读取共用这一个函数，
// 保证「检查过的文件」就是「发出去的文件」：
//   - adsDir 本身必须是真实目录（不是符号链接）；
//   - 经 os.Root 打开，路径无法逃出 adsDir；目标本身也不能是符号链接；
//   - O_NONBLOCK 打开，遇到被换成 FIFO 的条目不会卡住；
//   - 对实际打开的描述符检查普通文件、大小上限与文件头魔数。
//
// 承诺范围：HTTP 访客只能拿到 adsDir 内、通过上述检查的静态图，拿不到目录外的任何文件。
// 不防御已对 config 目录或 ads 目录有写权限的人——他们本来就能改 config.yaml 或直接换素材内容。
// 因此以下两个检查与打开之间的时间窗口是已接受的：adsDir 在 Lstat 与 OpenRoot 之间被换成符号链接
// （需要 config 目录写权限）；素材在 root.Lstat 与 root.OpenFile 之间被换成 ads 内的相对符号链接
// （os.Root 保证目标仍在 ads 内，结果至多是 ads 里另一张通过检查的图）。
//
// 返回的文件由调用方关闭；HTTP 侧只应读取前 info.Size() 字节。
func openAdFile(adsDir, name string) (*os.File, os.FileInfo, error) {
	dirInfo, err := os.Lstat(adsDir)
	if err != nil {
		return nil, nil, fmt.Errorf("素材目录不可用: %w", err)
	}
	if !dirInfo.IsDir() {
		return nil, nil, errors.New("素材目录必须是真实目录（不支持符号链接）")
	}
	root, err := os.OpenRoot(adsDir)
	if err != nil {
		return nil, nil, fmt.Errorf("打开素材目录失败: %w", err)
	}
	defer root.Close()

	if li, err := root.Lstat(name); err != nil {
		return nil, nil, fmt.Errorf("素材文件不存在或不可读: %w", err)
	} else if !li.Mode().IsRegular() {
		return nil, nil, errors.New("素材必须是普通文件（不支持目录或符号链接）")
	}
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("素材文件不可读: %w", err)
	}
	info, err := f.Stat()
	reason := ""
	switch {
	case err != nil:
		reason = "读取素材信息失败: " + err.Error()
	case !info.Mode().IsRegular():
		reason = "素材必须是普通文件"
	case info.Size() > maxAdAssetBytes:
		reason = "素材文件超过 1MB"
	default:
		head := make([]byte, 12)
		n, _ := f.ReadAt(head, 0)
		check := adAssetSignatures[strings.ToLower(filepath.Ext(name))]
		if check == nil || !check(head[:n]) {
			reason = "素材内容与扩展名不符（只接受真实的 PNG/JPG/WebP）"
		}
	}
	if reason != "" {
		f.Close()
		return nil, nil, errors.New(reason)
	}
	return f, info, nil
}

// imageURLs 返回已配置的广告图地址（image_url 与可选的 image_url_light）。
func (c *HeaderAdConfig) imageURLs() []string {
	if c.ImageURLLight == "" {
		return []string{c.ImageURL}
	}
	return []string{c.ImageURL, c.ImageURLLight}
}

// resolveAsset 在加载配置时核对每张站内素材（openAdFile 的全部条件），任一张不满足就告警并关闭广告——
// 与值校验同一取舍，不让整份配置失败；浅色图坏了也整体关闭，免得浅色主题下露出未审核的回退效果。
// 通过时记下素材目录供 /ads/ 路由读取。https 素材不涉及本地文件。
func (c *HeaderAdConfig) resolveAsset(configDir string) {
	c.AssetDir = ""
	if !c.Enabled {
		return
	}
	adsDir := filepath.Join(configDir, AdsDirName)
	anyLocal := false
	for _, u := range c.imageURLs() {
		name, local := strings.CutPrefix(u, adsURLPrefix)
		if !local {
			continue
		}
		f, _, err := openAdFile(adsDir, name)
		if err != nil {
			logger.Warn("config", "header_ad 素材无效，广告位已按关闭处理", "image_url", u, "reason", err.Error())
			c.Enabled = false
			return
		}
		f.Close()
		anyLocal = true
	}
	if anyLocal {
		c.AssetDir = adsDir
	}
}

// AdAsset 是一次 HTTP 请求要发送的素材；File 由调用方关闭，只读取前 Size 字节。
type AdAsset struct {
	File        *os.File
	Size        int64
	ModTime     time.Time
	ContentType string
}

// OpenAsset 打开当前正在投放的站内素材：只有请求的文件名恰好是配置里的 image_url 或 image_url_light、
// 且广告在 nowUTC 有效时才打开，其余一律视为不存在——/ads/ 路由因此最多只暴露这两个文件。
// 打开时重新执行 openAdFile 的全部检查，加载之后文件被替换（符号链接、超限、换了格式）同样拒绝。
func (c *HeaderAdConfig) OpenAsset(name string, nowUTC time.Time) (*AdAsset, bool) {
	if c.AssetDir == "" || !c.ActiveAt(nowUTC) || !slices.Contains(c.imageURLs(), adsURLPrefix+name) {
		return nil, false
	}
	ct, known := adAssetContentTypes[strings.ToLower(filepath.Ext(name))]
	if !known {
		return nil, false
	}
	f, info, err := openAdFile(c.AssetDir, name)
	if err != nil {
		return nil, false
	}
	return &AdAsset{File: f, Size: info.Size(), ModTime: info.ModTime(), ContentType: ct}, true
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
