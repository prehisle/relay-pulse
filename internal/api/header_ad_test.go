package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
		{"/ads/definitely-missing-202612.png", http.StatusNotFound},
		{"/contact", http.StatusOK},
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if w.Code != tc.want {
			t.Errorf("GET %s = %d, want %d", tc.path, w.Code, tc.want)
		}
	}
}
