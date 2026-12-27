package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"monitor/internal/config"
)

func TestGetChannelRedirect(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := &Handler{config: &config.AppConfig{Monitors: []config.ServiceConfig{
		{Provider: "WorldBase", ProviderName: "WorldBase.ai", ChannelID: "ch_live"},
		{Provider: "a&b", ChannelID: "ch_escape"},
		{Provider: "gone", ChannelID: "ch_disabled", Disabled: true},
		{Provider: "secret", ChannelID: "ch_hidden", Hidden: true},
		{Provider: "nocid"},
	}}}
	router := gin.New()
	router.GET("/go/channel/:id", handler.GetChannelRedirect)

	tests := []struct{ name, path, want string }{
		{"按 channel_id 换成服务商筛选键", "/go/channel/ch_live", "/?board=all&provider=worldbase"},
		{"英文读者进英文站", "/go/channel/ch_live?lang=en", "/en/?board=all&provider=worldbase"},
		{"不认识的语言忽略，不拼进路径", "/go/channel/ch_live?lang=%2Fevil.example", "/?board=all&provider=worldbase"},
		{"服务商名转义", "/go/channel/ch_escape", "/?board=all&provider=a%26b"},
		{"停用通道回全板首页", "/go/channel/ch_disabled", "/?board=all"},
		{"隐藏通道不泄露服务商", "/go/channel/ch_hidden", "/?board=all"},
		{"未知通道回全板首页", "/go/channel/ch_unknown", "/?board=all"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if w.Code != http.StatusFound {
				t.Fatalf("status = %d, want 302", w.Code)
			}
			if got := w.Header().Get("Location"); got != tt.want {
				t.Fatalf("Location = %q, want %q", got, tt.want)
			}
		})
	}
}
