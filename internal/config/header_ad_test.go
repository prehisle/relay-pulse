package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestHeaderAdNormalize(t *testing.T) {
	valid := HeaderAdConfig{
		Enabled:  true,
		ImageURL: "/ads/demo.png",
		LinkURL:  "https://example.com/path?q=1",
		Alt:      "Demo",
	}

	tests := []struct {
		name        string
		mutate      func(*HeaderAdConfig)
		wantEnabled bool
	}{
		{"valid local image", func(*HeaderAdConfig) {}, true},
		{"valid https image", func(c *HeaderAdConfig) { c.ImageURL = "https://cdn.example.com/a.webp" }, true},
		{"valid expiry", func(c *HeaderAdConfig) { c.ExpiresAt = "2027-01-31" }, true},
		{"uppercase https scheme", func(c *HeaderAdConfig) { c.LinkURL = "HTTPS://example.com" }, true},
		{"surrounding spaces trimmed", func(c *HeaderAdConfig) { c.LinkURL = "  https://example.com  " }, true},
		{"missing image", func(c *HeaderAdConfig) { c.ImageURL = "" }, false},
		{"missing link", func(c *HeaderAdConfig) { c.LinkURL = "" }, false},
		{"http link", func(c *HeaderAdConfig) { c.LinkURL = "http://example.com" }, false},
		{"javascript link", func(c *HeaderAdConfig) { c.LinkURL = "javascript:alert(1)" }, false},
		{"javascript link with https word", func(c *HeaderAdConfig) { c.LinkURL = "javascript://https://example.com/%0aalert(1)" }, false},
		{"data link", func(c *HeaderAdConfig) { c.LinkURL = "data:text/html,hi" }, false},
		{"hostless https link", func(c *HeaderAdConfig) { c.LinkURL = "https:example.com" }, false},
		{"userinfo link", func(c *HeaderAdConfig) { c.LinkURL = "https://user@evil.example" }, false},
		{"link with inner whitespace", func(c *HeaderAdConfig) { c.LinkURL = "https://exa mple.com" }, false},
		{"link with backslash", func(c *HeaderAdConfig) { c.LinkURL = `https:\\evil.example` }, false},
		{"link with space in path", func(c *HeaderAdConfig) { c.LinkURL = "https://example.com/a b" }, false},
		{"link with backslash in path", func(c *HeaderAdConfig) { c.LinkURL = `https://example.com/a\b` }, false},
		{"protocol relative image", func(c *HeaderAdConfig) { c.ImageURL = "//evil.example/a.png" }, false},
		{"backslash image", func(c *HeaderAdConfig) { c.ImageURL = `/\evil.example/a.png` }, false},
		{"http image", func(c *HeaderAdConfig) { c.ImageURL = "http://cdn.example.com/a.png" }, false},
		{"relative image", func(c *HeaderAdConfig) { c.ImageURL = "ads/a.png" }, false},
		{"webp local image", func(c *HeaderAdConfig) { c.ImageURL = "/ads/yizu-04.webp" }, true},
		{"uppercase jpg local image", func(c *HeaderAdConfig) { c.ImageURL = "/ads/A_1.JPG" }, true},
		{"svg local image", func(c *HeaderAdConfig) { c.ImageURL = "/ads/a.svg" }, false},
		{"gif local image", func(c *HeaderAdConfig) { c.ImageURL = "/ads/a.gif" }, false},
		{"nested local image", func(c *HeaderAdConfig) { c.ImageURL = "/ads/sub/a.png" }, false},
		{"local image outside ads dir", func(c *HeaderAdConfig) { c.ImageURL = "/assets/a.png" }, false},
		{"hidden local image name", func(c *HeaderAdConfig) { c.ImageURL = "/ads/.a.png" }, false},
		{"dotdot local image", func(c *HeaderAdConfig) { c.ImageURL = "/ads/../config.yaml" }, false},
		{"tab in local image path", func(c *HeaderAdConfig) { c.ImageURL = "/\t/evil.example/a.png" }, false},
		{"unicode space in local image path", func(c *HeaderAdConfig) { c.ImageURL = "/ads/a\u3000b.png" }, false},
		{"percent-encoded host link", func(c *HeaderAdConfig) { c.LinkURL = "https://%65xample.com/a" }, false},
		{"valid IDN link", func(c *HeaderAdConfig) { c.LinkURL = "https://例子.测试/%E4%B8%AD" }, true},
		{"port only link", func(c *HeaderAdConfig) { c.LinkURL = "https://:443" }, false},
		{"port out of range link", func(c *HeaderAdConfig) { c.LinkURL = "https://example.com:65536" }, false},
		{"port zero link", func(c *HeaderAdConfig) { c.LinkURL = "https://example.com:0" }, false},
		{"valid explicit port link", func(c *HeaderAdConfig) { c.LinkURL = "https://example.com:8443/x" }, true},
		{"C1 control in image path", func(c *HeaderAdConfig) { c.ImageURL = "/ads/a\u0081b.png" }, false},
		{"BOM in image path", func(c *HeaderAdConfig) { c.ImageURL = "/ads/a\ufeffb.png" }, false},
		{"C1 control in link path", func(c *HeaderAdConfig) { c.LinkURL = "https://example.com/a\u0081b" }, false},
		{"unicode space in link path", func(c *HeaderAdConfig) { c.LinkURL = "https://example.com/a\u3000b" }, false},
		{"zero width space in link host", func(c *HeaderAdConfig) { c.LinkURL = "https://exa\u200bmple.com" }, false},
		{"NEL in image path", func(c *HeaderAdConfig) { c.ImageURL = "/ads/a\u0085b.png" }, false},
		{"triple slash https link", func(c *HeaderAdConfig) { c.LinkURL = "https:///evil.example" }, false},
		{"empty userinfo link", func(c *HeaderAdConfig) { c.LinkURL = "https://@evil.example" }, false},
		{"valid local light image", func(c *HeaderAdConfig) { c.ImageURLLight = "/ads/demo-light.png" }, true},
		{"valid https light image", func(c *HeaderAdConfig) { c.ImageURLLight = "https://cdn.example.com/l.webp" }, true},
		{"light image spaces trimmed", func(c *HeaderAdConfig) { c.ImageURLLight = "  /ads/demo-light.png  " }, true},
		{"svg light image", func(c *HeaderAdConfig) { c.ImageURLLight = "/ads/l.svg" }, false},
		{"http light image", func(c *HeaderAdConfig) { c.ImageURLLight = "http://cdn.example.com/l.png" }, false},
		{"protocol relative light image", func(c *HeaderAdConfig) { c.ImageURLLight = "//evil.example/l.png" }, false},
		{"dotdot light image", func(c *HeaderAdConfig) { c.ImageURLLight = "/ads/../config.yaml" }, false},
		{"bad expiry format", func(c *HeaderAdConfig) { c.ExpiresAt = "2027/01/31" }, false},
		{"impossible expiry date", func(c *HeaderAdConfig) { c.ExpiresAt = "2027-02-30" }, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := valid
			tt.mutate(&c)
			c.normalize()
			if c.Enabled != tt.wantEnabled {
				t.Fatalf("Enabled = %v, want %v (cfg=%+v)", c.Enabled, tt.wantEnabled, c)
			}
		})
	}
}

func TestHeaderAdNormalizeDisabledSkipsValidation(t *testing.T) {
	c := HeaderAdConfig{Enabled: false, LinkURL: "javascript:alert(1)"}
	c.normalize()
	if c.Enabled {
		t.Fatal("disabled config must stay disabled")
	}
}

func TestHeaderAdNormalizeDefaultsAltToLinkHost(t *testing.T) {
	c := HeaderAdConfig{Enabled: true, ImageURL: "/ads/a.png", LinkURL: "https://yizu.example/x"}
	c.normalize()
	if c.Alt != "yizu.example" {
		t.Fatalf("Alt = %q, want link host", c.Alt)
	}
}

func TestHeaderAdActiveAt(t *testing.T) {
	cst := ExpiryTZ
	c := HeaderAdConfig{Enabled: true, ImageURL: "/ads/a.png", LinkURL: "https://example.com", ExpiresAt: "2027-01-31"}

	// 到期日当天最后一刻（CST）仍展示
	if !c.ActiveAt(time.Date(2027, 1, 31, 23, 59, 59, 0, cst).UTC()) {
		t.Error("should be active on the expiry day (CST)")
	}
	// 次日 00:00 CST（= 当天 16:00 UTC）起不展示
	if c.ActiveAt(time.Date(2027, 1, 31, 16, 0, 0, 0, time.UTC)) {
		t.Error("should be inactive from next day 00:00 CST")
	}
	// 关闭时永不展示
	off := c
	off.Enabled = false
	if off.ActiveAt(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Error("disabled ad must not be active")
	}
}

// TestCloneCopiesHeaderAd 守卫 clone() 的手写字段清单没漏抄 HeaderAd（漏抄=热更新后广告位静默消失）。
func TestCloneCopiesHeaderAd(t *testing.T) {
	cfg := &AppConfig{HeaderAd: HeaderAdConfig{
		Enabled: true, ImageURL: "/ads/a.png", LinkURL: "https://example.com", Alt: "A", ExpiresAt: "2027-01-31",
	}}
	if got := cfg.clone().HeaderAd; !reflect.DeepEqual(got, cfg.HeaderAd) {
		t.Fatalf("clone().HeaderAd = %+v, want %+v", got, cfg.HeaderAd)
	}
}

// TestAppConfigNormalizeDisablesInvalidHeaderAd 守卫整份配置的 normalize 真的调用了广告位校验，
// 且非法广告配置只关掉广告、不让整份配置加载失败。
func TestAppConfigNormalizeDisablesInvalidHeaderAd(t *testing.T) {
	cfg := &AppConfig{
		Monitors: []ServiceConfig{{
			Provider: "test", Service: "test", BaseURL: "https://example.com",
			URLPattern: "{{BASE_URL}}", Method: "POST", Category: "public", Sponsor: "test",
		}},
		HeaderAd: HeaderAdConfig{Enabled: true, ImageURL: "/ads/a.png", LinkURL: "javascript:alert(1)"},
	}
	if err := cfg.normalize(); err != nil {
		t.Fatalf("invalid header_ad must not fail config load: %v", err)
	}
	if cfg.HeaderAd.Enabled {
		t.Fatal("invalid header_ad must be disabled after AppConfig.normalize()")
	}
}

// pngBytes 返回一个以 PNG 魔数开头、总长 size 的字节串（内容是否是完整 PNG 不影响校验）。
func pngBytes(size int) []byte {
	b := make([]byte, size)
	copy(b, "\x89PNG\r\n\x1a\n")
	return b
}

// writeAdAsset 在 <dir>/ads/ 下写一个素材文件，返回配置目录。
func writeAdAsset(t *testing.T, name string, data []byte) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, AdsDirName), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, AdsDirName, name), data, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestHeaderAdResolveAsset(t *testing.T) {
	base := HeaderAdConfig{Enabled: true, ImageURL: "/ads/a.png", LinkURL: "https://example.com"}
	resolve := func(dir string, mutate func(*HeaderAdConfig)) HeaderAdConfig {
		c := base
		if mutate != nil {
			mutate(&c)
		}
		c.resolveAsset(dir)
		return c
	}

	t.Run("existing png", func(t *testing.T) {
		dir := writeAdAsset(t, "a.png", pngBytes(64))
		c := resolve(dir, nil)
		if !c.Enabled || c.AssetDir != filepath.Join(dir, AdsDirName) {
			t.Fatalf("got Enabled=%v AssetDir=%q", c.Enabled, c.AssetDir)
		}
	})
	t.Run("missing file disables", func(t *testing.T) {
		if c := resolve(t.TempDir(), nil); c.Enabled || c.AssetDir != "" {
			t.Fatalf("got Enabled=%v AssetDir=%q", c.Enabled, c.AssetDir)
		}
	})
	t.Run("oversize file disables", func(t *testing.T) {
		if c := resolve(writeAdAsset(t, "a.png", pngBytes(maxAdAssetBytes+1)), nil); c.Enabled {
			t.Fatal("oversize asset must disable the ad")
		}
	})
	t.Run("exactly max size is accepted", func(t *testing.T) {
		if c := resolve(writeAdAsset(t, "a.png", pngBytes(maxAdAssetBytes)), nil); !c.Enabled {
			t.Fatal("asset at the size limit must be accepted")
		}
	})
	t.Run("gif renamed to png disables", func(t *testing.T) {
		if c := resolve(writeAdAsset(t, "a.png", []byte("GIF89a....")), nil); c.Enabled {
			t.Fatal("content not matching the extension must disable the ad")
		}
	})
	t.Run("svg renamed to webp disables", func(t *testing.T) {
		dir := writeAdAsset(t, "a.webp", []byte("<svg xmlns='http://www.w3.org/2000/svg'><script/></svg>"))
		if c := resolve(dir, func(c *HeaderAdConfig) { c.ImageURL = "/ads/a.webp" }); c.Enabled {
			t.Fatal("svg disguised as webp must disable the ad")
		}
	})
	t.Run("real jpeg and webp accepted", func(t *testing.T) {
		jpg := writeAdAsset(t, "a.jpg", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0})
		if c := resolve(jpg, func(c *HeaderAdConfig) { c.ImageURL = "/ads/a.jpg" }); !c.Enabled {
			t.Fatal("jpeg must be accepted")
		}
		webp := writeAdAsset(t, "a.webp", []byte("RIFF\x00\x00\x00\x00WEBPVP8 "))
		if c := resolve(webp, func(c *HeaderAdConfig) { c.ImageURL = "/ads/a.webp" }); !c.Enabled {
			t.Fatal("webp must be accepted")
		}
	})
	t.Run("symlink disables", func(t *testing.T) {
		dir := writeAdAsset(t, "real.png", pngBytes(64))
		if err := os.Symlink("real.png", filepath.Join(dir, AdsDirName, "a.png")); err != nil {
			t.Skip("symlink unsupported:", err)
		}
		if c := resolve(dir, nil); c.Enabled {
			t.Fatal("symlinked asset must disable the ad")
		}
	})
	t.Run("ads dir symlink disables", func(t *testing.T) {
		real := writeAdAsset(t, "a.png", pngBytes(64))
		dir := t.TempDir()
		if err := os.Symlink(filepath.Join(real, AdsDirName), filepath.Join(dir, AdsDirName)); err != nil {
			t.Skip("symlink unsupported:", err)
		}
		if c := resolve(dir, nil); c.Enabled {
			t.Fatal("symlinked ads dir must disable the ad")
		}
	})
	t.Run("directory disables", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, AdsDirName, "a.png"), 0o755); err != nil {
			t.Fatal(err)
		}
		if c := resolve(dir, nil); c.Enabled {
			t.Fatal("directory asset must disable the ad")
		}
	})
	t.Run("https image needs no local file", func(t *testing.T) {
		c := resolve(t.TempDir(), func(c *HeaderAdConfig) { c.ImageURL = "https://cdn.example.com/a.png" })
		if !c.Enabled || c.AssetDir != "" {
			t.Fatalf("got Enabled=%v AssetDir=%q", c.Enabled, c.AssetDir)
		}
	})
	t.Run("light image resolved too", func(t *testing.T) {
		dir := writeAdAsset(t, "a.png", pngBytes(64))
		if err := os.WriteFile(filepath.Join(dir, AdsDirName, "l.png"), pngBytes(64), 0o644); err != nil {
			t.Fatal(err)
		}
		c := resolve(dir, func(c *HeaderAdConfig) { c.ImageURLLight = "/ads/l.png" })
		if !c.Enabled || c.AssetDir != filepath.Join(dir, AdsDirName) {
			t.Fatalf("got Enabled=%v AssetDir=%q", c.Enabled, c.AssetDir)
		}
	})
	t.Run("missing light image disables", func(t *testing.T) {
		dir := writeAdAsset(t, "a.png", pngBytes(64))
		if c := resolve(dir, func(c *HeaderAdConfig) { c.ImageURLLight = "/ads/l.png" }); c.Enabled || c.AssetDir != "" {
			t.Fatalf("got Enabled=%v AssetDir=%q", c.Enabled, c.AssetDir)
		}
	})
	t.Run("bad light image content disables", func(t *testing.T) {
		dir := writeAdAsset(t, "a.png", pngBytes(64))
		if err := os.WriteFile(filepath.Join(dir, AdsDirName, "l.png"), []byte("GIF89a...."), 0o644); err != nil {
			t.Fatal(err)
		}
		if c := resolve(dir, func(c *HeaderAdConfig) { c.ImageURLLight = "/ads/l.png" }); c.Enabled {
			t.Fatal("invalid light asset must disable the ad")
		}
	})
	t.Run("https main image with local light image", func(t *testing.T) {
		dir := writeAdAsset(t, "l.png", pngBytes(64))
		c := resolve(dir, func(c *HeaderAdConfig) {
			c.ImageURL = "https://cdn.example.com/a.png"
			c.ImageURLLight = "/ads/l.png"
		})
		if !c.Enabled || c.AssetDir != filepath.Join(dir, AdsDirName) {
			t.Fatalf("got Enabled=%v AssetDir=%q", c.Enabled, c.AssetDir)
		}
	})
	t.Run("disabled config clears AssetDir", func(t *testing.T) {
		c := resolve(t.TempDir(), func(c *HeaderAdConfig) { c.Enabled = false; c.AssetDir = "/stale" })
		if c.AssetDir != "" {
			t.Fatal("disabled config must clear AssetDir")
		}
	})
}

func TestHeaderAdOpenAsset(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	newAd := func(t *testing.T) (HeaderAdConfig, string) {
		dir := writeAdAsset(t, "a.png", pngBytes(64))
		c := HeaderAdConfig{Enabled: true, ImageURL: "/ads/a.png", LinkURL: "https://example.com"}
		c.resolveAsset(dir)
		if !c.Enabled {
			t.Fatal("setup: asset should resolve")
		}
		return c, filepath.Join(dir, AdsDirName)
	}
	open := func(c HeaderAdConfig, name string) bool {
		a, ok := c.OpenAsset(name, now)
		if ok {
			a.File.Close()
		}
		return ok
	}

	t.Run("configured file opens", func(t *testing.T) {
		c, _ := newAd(t)
		a, ok := c.OpenAsset("a.png", now)
		if !ok {
			t.Fatal("configured asset must open")
		}
		defer a.File.Close()
		if a.ContentType != "image/png" || a.Size != 64 {
			t.Fatalf("got %+v", a)
		}
	})
	t.Run("other names and states refused", func(t *testing.T) {
		c, _ := newAd(t)
		if open(c, "other.png") || open(c, "../a.png") {
			t.Fatal("only the configured file may be served")
		}
		off := c
		off.Enabled = false
		expired := c
		expired.ExpiresAt = "2026-12-31"
		unresolved := c
		unresolved.AssetDir = ""
		if open(off, "a.png") || open(expired, "a.png") || open(unresolved, "a.png") {
			t.Fatal("disabled/expired/unresolved ad must not serve its asset")
		}
	})
	t.Run("configured light file opens", func(t *testing.T) {
		c, adsDir := newAd(t)
		if open(c, "l.png") {
			t.Fatal("light asset must not be served before it is configured")
		}
		if err := os.WriteFile(filepath.Join(adsDir, "l.png"), pngBytes(32), 0o644); err != nil {
			t.Fatal(err)
		}
		c.ImageURLLight = "/ads/l.png"
		a, ok := c.OpenAsset("l.png", now)
		if !ok {
			t.Fatal("configured light asset must open")
		}
		defer a.File.Close()
		if a.Size != 32 || !open(c, "a.png") || open(c, "other.png") {
			t.Fatalf("got %+v; main asset must still open, others refused", a)
		}
		expired := c
		expired.ExpiresAt = "2026-12-31"
		if open(expired, "l.png") {
			t.Fatal("expired ad must not serve its light asset")
		}
	})
	t.Run("another real file in ads dir is not served", func(t *testing.T) {
		c, adsDir := newAd(t)
		if err := os.WriteFile(filepath.Join(adsDir, "b.png"), pngBytes(64), 0o644); err != nil {
			t.Fatal(err)
		}
		if open(c, "b.png") {
			t.Fatal("a file other than the configured asset must not be served, even if it exists")
		}
	})
	t.Run("replaced by symlink to outside file after load", func(t *testing.T) {
		c, adsDir := newAd(t)
		secret := filepath.Join(t.TempDir(), "secret.png")
		if err := os.WriteFile(secret, pngBytes(64), 0o644); err != nil {
			t.Fatal(err)
		}
		os.Remove(filepath.Join(adsDir, "a.png"))
		if err := os.Symlink(secret, filepath.Join(adsDir, "a.png")); err != nil {
			t.Skip("symlink unsupported:", err)
		}
		if open(c, "a.png") {
			t.Fatal("asset swapped to a symlink after load must not be served")
		}
	})
	t.Run("grown past limit after load", func(t *testing.T) {
		c, adsDir := newAd(t)
		if err := os.WriteFile(filepath.Join(adsDir, "a.png"), pngBytes(maxAdAssetBytes+1), 0o644); err != nil {
			t.Fatal(err)
		}
		if open(c, "a.png") {
			t.Fatal("asset grown past the limit after load must not be served")
		}
	})
	t.Run("replaced by other format after load", func(t *testing.T) {
		c, adsDir := newAd(t)
		if err := os.WriteFile(filepath.Join(adsDir, "a.png"), []byte("GIF89a...."), 0o644); err != nil {
			t.Fatal(err)
		}
		if open(c, "a.png") {
			t.Fatal("asset replaced by another format after load must not be served")
		}
	})
}

// TestLoadResolvesHeaderAdAsset 守卫 Loader.Load 真的调用了素材核对：文件在则开启，缺失则关闭但加载成功。
func TestLoadResolvesHeaderAdAsset(t *testing.T) {
	body := `monitors:
  - provider: acme
    service: cc
    channel: vip
    model: Haiku
    base_url: https://a.example.com
    method: POST
header_ad:
  enabled: true
  image_url: /ads/a.png
  link_url: https://example.com/
`
	path := writeInlineConfig(t, body)
	cfg, err := NewLoader().Load(path)
	if err != nil {
		t.Fatalf("load without asset must still succeed: %v", err)
	}
	if cfg.HeaderAd.Enabled {
		t.Fatal("missing asset must disable the ad")
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(filepath.Join(dir, AdsDirName), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, AdsDirName, "a.png"), pngBytes(64), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = NewLoader().Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !cfg.HeaderAd.Enabled || cfg.HeaderAd.AssetDir == "" {
		t.Fatalf("existing asset must keep the ad enabled, got %+v", cfg.HeaderAd)
	}
}
