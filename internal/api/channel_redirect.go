package api

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

// GetChannelRedirect 处理 GET /go/channel/:id?lang=en：302 到首页里该通道所属服务商的全板视图。
//
// rpdiag 只知道我们的 channel_id 和它自己记的服务商展示名，展示名转不出可靠的筛选键
// （如 "WorldBase.ai" 对应 worldbase），所以由持有对应关系的本站来换算。
// 停用、隐藏或不存在的通道落到不带服务商筛选的全板首页，不给出空列表。
func (h *Handler) GetChannelRedirect(c *gin.Context) {
	path := "/"
	if lang := c.Query("lang"); lang != "" {
		if _, ok := pathToLangCode[lang]; ok {
			path = "/" + lang + "/"
		}
	}

	query := url.Values{"board": {"all"}}
	if provider := h.visibleChannelProvider(c.Param("id")); provider != "" {
		query.Set("provider", provider)
	}

	c.Header("Cache-Control", "no-store") // 通道被隐藏后，缓存的旧跳转不能继续指向原服务商
	c.Header("X-Robots-Tag", "noindex")
	c.Redirect(http.StatusFound, path+"?"+query.Encode())
}

// visibleChannelProvider 返回通道的服务商筛选键（与前端 providerId 同款小写），通道不对外展示时返回空串。
func (h *Handler) visibleChannelProvider(channelID string) string {
	if channelID == "" {
		return ""
	}
	h.cfgMu.RLock()
	defer h.cfgMu.RUnlock()
	for _, m := range h.config.Monitors {
		if m.ChannelID == channelID && !m.Disabled && !m.Hidden {
			return strings.ToLower(strings.TrimSpace(m.Provider))
		}
	}
	return ""
}
