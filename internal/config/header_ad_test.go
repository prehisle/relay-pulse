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

// writeAdAsset 在 <dir>/ads/ 下写一个素材文件，返回配置目录。
func writeAdAsset(t *testing.T, name string, size int) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, AdsDirName), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, AdsDirName, name), make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestHeaderAdResolveAsset(t *testing.T) {
	base := HeaderAdConfig{Enabled: true, ImageURL: "/ads/a.png", LinkURL: "https://example.com"}

	t.Run("existing file", func(t *testing.T) {
		dir := writeAdAsset(t, "a.png", 10)
		c := base
		c.resolveAsset(dir)
		if !c.Enabled || c.AssetPath != filepath.Join(dir, AdsDirName, "a.png") {
			t.Fatalf("got Enabled=%v AssetPath=%q", c.Enabled, c.AssetPath)
		}
	})

	t.Run("missing file disables", func(t *testing.T) {
		c := base
		c.resolveAsset(t.TempDir())
		if c.Enabled || c.AssetPath != "" {
			t.Fatalf("got Enabled=%v AssetPath=%q", c.Enabled, c.AssetPath)
		}
	})

	t.Run("oversize file disables", func(t *testing.T) {
		dir := writeAdAsset(t, "a.png", maxAdAssetBytes+1)
		c := base
		c.resolveAsset(dir)
		if c.Enabled {
			t.Fatal("oversize asset must disable the ad")
		}
	})

	t.Run("exactly max size is accepted", func(t *testing.T) {
		dir := writeAdAsset(t, "a.png", maxAdAssetBytes)
		c := base
		c.resolveAsset(dir)
		if !c.Enabled {
			t.Fatal("asset at the size limit must be accepted")
		}
	})

	t.Run("symlink disables", func(t *testing.T) {
		dir := writeAdAsset(t, "real.png", 10)
		if err := os.Symlink(filepath.Join(dir, AdsDirName, "real.png"), filepath.Join(dir, AdsDirName, "a.png")); err != nil {
			t.Skip("symlink unsupported:", err)
		}
		c := base
		c.resolveAsset(dir)
		if c.Enabled {
			t.Fatal("symlinked asset must disable the ad")
		}
	})

	t.Run("directory disables", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, AdsDirName, "a.png"), 0o755); err != nil {
			t.Fatal(err)
		}
		c := base
		c.resolveAsset(dir)
		if c.Enabled {
			t.Fatal("directory asset must disable the ad")
		}
	})

	t.Run("https image needs no local file", func(t *testing.T) {
		c := base
		c.ImageURL = "https://cdn.example.com/a.png"
		c.resolveAsset(t.TempDir())
		if !c.Enabled || c.AssetPath != "" {
			t.Fatalf("got Enabled=%v AssetPath=%q", c.Enabled, c.AssetPath)
		}
	})

	t.Run("disabled config skips check", func(t *testing.T) {
		c := base
		c.Enabled = false
		c.AssetPath = "/stale"
		c.resolveAsset(t.TempDir())
		if c.AssetPath != "" {
			t.Fatal("disabled config must clear AssetPath")
		}
	})
}

func TestHeaderAdAssetFor(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	c := HeaderAdConfig{Enabled: true, ImageURL: "/ads/a.webp", LinkURL: "https://example.com", AssetPath: "/cfg/ads/a.webp"}

	if path, ct, ok := c.AssetFor("a.webp", now); !ok || path != "/cfg/ads/a.webp" || ct != "image/webp" {
		t.Fatalf("AssetFor(match) = %q %q %v", path, ct, ok)
	}
	if _, _, ok := c.AssetFor("other.webp", now); ok {
		t.Fatal("only the configured file may be served")
	}
	if _, _, ok := c.AssetFor("../a.webp", now); ok {
		t.Fatal("path-like names must not match")
	}
	off := c
	off.Enabled = false
	if _, _, ok := off.AssetFor("a.webp", now); ok {
		t.Fatal("disabled ad must not serve its asset")
	}
	expired := c
	expired.ExpiresAt = "2026-12-31"
	if _, _, ok := expired.AssetFor("a.webp", now); ok {
		t.Fatal("expired ad must not serve its asset")
	}
	remote := c
	remote.AssetPath = ""
	if _, _, ok := remote.AssetFor("a.webp", now); ok {
		t.Fatal("unresolved asset must not be served")
	}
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
	if err := os.WriteFile(filepath.Join(dir, AdsDirName, "a.png"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = NewLoader().Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !cfg.HeaderAd.Enabled || cfg.HeaderAd.AssetPath == "" {
		t.Fatalf("existing asset must keep the ad enabled, got %+v", cfg.HeaderAd)
	}
}
