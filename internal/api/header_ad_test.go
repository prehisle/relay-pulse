package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"

	"monitor/internal/config"
)

// statusMeta 驱动 /api/status 的序列化路径，返回解码后的 meta。
func statusMeta(t *testing.T, ad config.HeaderAdConfig) map[string]any {
	t.Helper()
	h, _ := newStoreBackedHandler(t)
	h.config.HeaderAd = ad
	body, err := h.queryAndSerialize(context.Background(), "90m", "", nil, "", "", "", false)
	if err != nil {
		t.Fatalf("queryAndSerialize: %v", err)
	}
	var resp struct {
		Meta map[string]any `json:"meta"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.Meta == nil {
		t.Fatalf("meta missing in response: %s", body)
	}
	return resp.Meta
}

func TestStatusMetaHeaderAd(t *testing.T) {
	active := config.HeaderAdConfig{
		Enabled:  true,
		ImageURL: "/ads/demo.png",
		LinkURL:  "https://example.com/?from=relaypulse",
		Alt:      "Demo",
	}

	t.Run("enabled and not expired emits field", func(t *testing.T) {
		ad := active
		ad.ExpiresAt = "2999-12-31"
		meta := statusMeta(t, ad)
		got, ok := meta["header_ad"].(map[string]any)
		if !ok {
			t.Fatalf("header_ad missing or wrong type: %#v", meta["header_ad"])
		}
		want := map[string]string{"image_url": "/ads/demo.png", "link_url": "https://example.com/?from=relaypulse", "alt": "Demo"}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("header_ad.%s = %v, want %q", k, got[k], v)
			}
		}
		if len(got) != len(want) {
			t.Errorf("header_ad has unexpected keys: %#v", got)
		}
	})

	t.Run("light image emitted when configured", func(t *testing.T) {
		ad := active
		ad.ImageURLLight = "/ads/demo-light.png"
		got, ok := statusMeta(t, ad)["header_ad"].(map[string]any)
		if !ok || got["image_url_light"] != "/ads/demo-light.png" || got["image_url"] != "/ads/demo.png" {
			t.Fatalf("header_ad = %#v, want image_url_light alongside image_url", got)
		}
	})

	t.Run("no expiry date emits field", func(t *testing.T) {
		if _, ok := statusMeta(t, active)["header_ad"]; !ok {
			t.Fatal("header_ad should be present when expires_at is empty")
		}
	})

	t.Run("disabled omits field", func(t *testing.T) {
		ad := active
		ad.Enabled = false
		if v, ok := statusMeta(t, ad)["header_ad"]; ok {
			t.Fatalf("header_ad should be absent when disabled, got %#v", v)
		}
	})

	t.Run("expired omits field", func(t *testing.T) {
		ad := active
		ad.ExpiresAt = "2000-01-01"
		if v, ok := statusMeta(t, ad)["header_ad"]; ok {
			t.Fatalf("header_ad should be absent after expiry, got %#v", v)
		}
	})

	t.Run("zero config omits field", func(t *testing.T) {
		if v, ok := statusMeta(t, config.HeaderAdConfig{})["header_ad"]; ok {
			t.Fatalf("header_ad should be absent by default, got %#v", v)
		}
	})
}

// TestMissingAdAssetReturns404 守卫：/ads/ 下不存在的素材必须 404，不能回退成 200 的 index.html
// （否则 CDN 可能把 HTML 当 .png 缓存）；普通 SPA 路由仍回退 index.html。
func TestMissingAdAssetReturns404(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewHandler(nil, &config.AppConfig{}, nil)
	router := gin.New()
	setupStaticFiles(router, h)

	for _, tc := range []struct {
		path string
		want int
	}{
		{"/ads/sub/definitely-missing-202612.png", http.StatusNotFound},
		{"/contact", http.StatusOK},
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if w.Code != tc.want {
			t.Errorf("GET %s = %d, want %d", tc.path, w.Code, tc.want)
		}
	}
}

// TestHeaderAdAssetRoute 走完整路由（含 gzip 中间件）：只放行当前投放的素材，类型/缓存头正确，不被 gzip。
func TestHeaderAdAssetRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	asset := filepath.Join(dir, "a.webp") // dir 充当 ads 目录（AssetDir）
	body := []byte("RIFF\x00\x00\x00\x00WEBPfake")
	if err := os.WriteFile(asset, body, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &config.AppConfig{HeaderAd: config.HeaderAdConfig{
		Enabled: true, ImageURL: "/ads/a.webp", LinkURL: "https://example.com", AssetDir: dir,
	}}
	// 用生产同款 NewServer 搭路由：漏注册 /ads/ 路由或漏排除 gzip 都会在这里暴露
	srv := NewServer(nil, cfg, "0", nil, nil, nil)
	router := srv.router
	h := srv.GetHandler()

	// 用 webp：gzip 中间件默认只跳过 png/jpg/gif，webp 全靠 /ads/ 路径排除
	req := httptest.NewRequest(http.MethodGet, "/ads/a.webp", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET configured asset = %d", w.Code)
	}
	if got := w.Header().Get("Content-Type"); got != "image/webp" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q", got)
	}
	if got := w.Header().Get("Content-Encoding"); got != "" {
		t.Errorf("asset must not be gzipped, Content-Encoding = %q", got)
	}
	if w.Body.String() != string(body) {
		t.Errorf("body mismatch")
	}

	head := httptest.NewRecorder()
	router.ServeHTTP(head, httptest.NewRequest(http.MethodHead, "/ads/a.webp", nil))
	if head.Code != http.StatusOK {
		t.Errorf("HEAD configured asset = %d", head.Code)
	}

	for _, p := range []string{"/ads/other.webp", "/ads/a.WEBP"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, p, nil))
		if w.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", p, w.Code)
		}
	}

	h.UpdateConfig(&config.AppConfig{})
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ads/a.webp", nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("asset must 404 once the ad is turned off, got %d", w.Code)
	}
}
