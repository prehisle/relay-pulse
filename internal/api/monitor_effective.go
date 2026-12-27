package api

import (
	"strings"
	"time"

	"monitor/internal/config"
)

// expiringSoonDays 是「即将到期」的窗口：到期日落在 [今天, 今天+14 天]（CST 业务日，含两端）。
const expiringSoonDays = 14

const (
	expiryStateExpired  = "expired"
	expiryStateExpiring = "expiring"
)

// expiryState 返回到期日相对 now 的状态：已过期 / 即将到期 / ""（未设或还早）。
// IsExpiredDate 从到期日的次日起才为真，所以窗口末日要多推一天。
func expiryState(expiresAt string, now time.Time) string {
	if config.IsExpiredDate(expiresAt, now) {
		return expiryStateExpired
	}
	// 先换到北京时间再加天数：在有夏令时的宿主时区里加「本地日」会差一小时，窗口末日可能漏判
	if config.IsExpiredDate(expiresAt, now.In(config.ExpiryTZ).AddDate(0, 0, expiringSoonDays+1)) {
		return expiryStateExpiring
	}
	return ""
}

// normalizeBoard 把空板位视为 hot（全站默认语义），并统一大小写。
func normalizeBoard(board string) string {
	board = strings.ToLower(strings.TrimSpace(board))
	if board == "" {
		return "hot"
	}
	return board
}

// adminRuntimeView 是一次请求内的运行时配置快照（已套用模板、父子继承与自动移板 override）。
// 后台读的 monitors.d 只有配置值；自动冷板、到期降级只存在于这里。
type adminRuntimeView struct {
	configured    []config.ServiceConfig // 套用自动移板前，与 monitors 下标一致
	monitors      []config.ServiceConfig
	roots         map[string]adminRuntimeRoot // PSC → 首个父行
	boardsEnabled bool
}

// adminRuntimeRoot 是同一父行套用自动移板前后的两份值。
type adminRuntimeRoot struct {
	configured *config.ServiceConfig
	effective  *config.ServiceConfig
}

// newAdminRuntimeView 取快照；运行时配置不可用时返回空视图（查询全部落空，调用方退回配置值）。
func (h *Handler) newAdminRuntimeView() adminRuntimeView {
	view := adminRuntimeView{roots: map[string]adminRuntimeRoot{}}
	appCfg := h.snapshotAppConfig()
	if appCfg == nil {
		return view
	}
	view.boardsEnabled = appCfg.Boards.Enabled
	view.configured = appCfg.Monitors
	// applyBoardOverrides 逐行复制、不增删行，所以两份切片可以按下标配对
	view.monitors = h.applyBoardOverrides(appCfg.Monitors, appCfg.AnnotationRules, appCfg.IntervalDuration)
	for i := range view.monitors {
		m := &view.monitors[i]
		if strings.TrimSpace(m.Parent) != "" {
			continue
		}
		key := monitorPSCKey(m.Provider, m.Service, m.Channel)
		if _, seen := view.roots[key]; !seen {
			view.roots[key] = adminRuntimeRoot{configured: &view.configured[i], effective: m}
		}
	}
	return view
}

// state 返回通道当前实际生效的板位与赞助等级；尚未热更新进来的通道返回 nil。
func (v adminRuntimeView) state(provider, service, channel string) *config.MonitorRuntimeState {
	pair, ok := v.roots[monitorPSCKey(provider, service, channel)]
	if !ok {
		return nil
	}
	root := pair.effective
	return &config.MonitorRuntimeState{
		Board:        normalizeBoard(root.Board),
		ColdReason:   root.ColdReason,
		BoardReason:  root.BoardReason,
		SponsorLevel: string(root.SponsorLevel),

		AutoMoved:      normalizeBoard(root.Board) != normalizeBoard(pair.configured.Board),
		SponsorDemoted: root.SponsorLevel != pair.configured.SponsorLevel,
	}
}

// probing 判断第 i 行当前是否参与探测，口径同调度器（scheduler.buildMonitorGroupsFiltered）：
// 停用的不探；启用板块时，配置为冷板或被自动移入冷板的都不探。两者要分开看——父行被移到备板时，
// 备板会传播给显式配置为冷板的子行，但调度器仍按配置值跳过它。
// 不探的行最后一条记录是旧的，不能当成「现在有异常」。
func (v adminRuntimeView) probing(i int) bool {
	if v.monitors[i].Disabled {
		return false
	}
	cold := normalizeBoard(v.configured[i].Board) == "cold" || normalizeBoard(v.monitors[i].Board) == "cold"
	return !(v.boardsEnabled && cold)
}

// probeSeverity 给探测状态排「差」的程度：红 > 黄 > 绿。
func probeSeverity(status int) int {
	switch status {
	case 0:
		return 2
	case 2:
		return 1
	default:
		return 0
	}
}
