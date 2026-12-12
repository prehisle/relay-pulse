package config

import (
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
