package api

import (
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// GetHeaderAdAsset 提供页头广告位的站内素材（GET/HEAD /ads/:name）。
// 素材放在配置目录的 ads/ 子目录，换图只需上传文件并改 config.yaml，不用发版。
// 只放行当前正在投放的素材，即 image_url 与可选的 image_url_light（config.HeaderAdConfig.OpenAsset，打开时重做全部安全检查），其余文件名、
// 广告关闭或已过期时一律 404——不回退首页 HTML，免得 CDN 把 HTML 当图片缓存。
func (h *Handler) GetHeaderAdAsset(c *gin.Context) {
	name := c.Param("name")

	h.cfgMu.RLock()
	ad := h.config.HeaderAd
	h.cfgMu.RUnlock()

	asset, ok := ad.OpenAsset(name, time.Now().UTC())
	if !ok {
		c.Status(http.StatusNotFound)
		return
	}
	defer asset.File.Close()

	c.Header("Content-Type", asset.ContentType) // X-Content-Type-Options: nosniff 由全局中间件统一设置
	// 每版素材用新文件名（文档约定），同名内容不会变，可放心缓存一天
	c.Header("Cache-Control", "public, max-age=86400")
	// 只发送打开时检查过的长度，文件之后被追加内容也不会多发
	http.ServeContent(c.Writer, c.Request, name, asset.ModTime, io.NewSectionReader(asset.File, 0, asset.Size))
}
