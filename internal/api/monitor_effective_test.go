package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"monitor/internal/automove"
	"monitor/internal/config"
	"monitor/internal/storage"
)

// latestProbeStub 只实现列表接口用到的批量最新记录查询；其余方法被调用即 panic（内嵌 nil 接口）。
type latestProbeStub struct {
	storage.Storage
	byModelID map[string]*storage.ProbeRecord
	err       error
}

func (s latestProbeStub) GetLatestBatchByModelID(keys []storage.ProbeHistoryKey) (map[storage.ProbeHistoryKey]*storage.ProbeRecord, error) {
	if s.err != nil {
		return nil, s.err
	}
	out := map[storage.ProbeHistoryKey]*storage.ProbeRecord{}
	for _, k := range keys {
		if rec := s.byModelID[k.ModelID]; rec != nil {
			out[k] = rec
		}
	}
	return out, nil
}

func TestExpiryState(t *testing.T) {
	// 北京时间 2026-07-01 00:30（UTC 仍是 6 月 30 日），顺带守住「按 CST 业务日」。
	now := time.Date(2026, 6, 30, 16, 30, 0, 0, time.UTC)
	for expires, want := range map[string]string{
		"":           "",
		"not-a-date": "",
		"2026-06-30": "expired",
		"2026-07-01": "expiring", // 当天仍有效
		"2026-07-15": "expiring", // 第 14 天含在内
		"2026-07-16": "",
	} {
		if got := expiryState(expires, now); got != want {
			t.Errorf("expiryState(%q) = %q, want %q", expires, got, want)
		}
	}
}

// newEffectiveListHandler 造 5 个通道，覆盖配置值与实际值不一致、旧记录误报的各种形态。
func newEffectiveListHandler(t *testing.T) *gin.Engine {
	t.Helper()
	r, _ := newEffectiveListHandlerWithStorage(t, nil)
	return r
}

func newEffectiveListHandlerWithStorage(t *testing.T, probeErr error) (*gin.Engine, *Handler) {
	t.Helper()
	configDir := t.TempDir()
	dir := filepath.Join(configDir, config.MonitorsDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	expired := time.Now().In(config.ExpiryTZ).AddDate(0, 0, -3).Format("2006-01-02")
	write := func(ch, extra string) {
		body := "metadata:\n  source: admin\n  revision: 1\nmonitors:\n" +
			"  - provider: acme\n    service: cc\n    channel: " + ch + "\n    template: t\n    base_url: https://acme.example\n" + extra
		if err := os.WriteFile(filepath.Join(dir, "acme--cc--"+ch+".yaml"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("autocold", "    board: hot\n    sponsor_level: core\n    expires_at: \""+expired+"\"\n")
	write("mixed", "    board: hot\n")
	write("movedparent", "    board: hot\n") // 父行被移到备板，子行显式配置冷板
	write("coldchild", "    board: hot\n")
	write("off", "    board: hot\n    disabled: true\n")
	write("resaved", "    board: secondary\n") // 刚存成备板，运行时仍是热板
	write("pending", "    board: secondary\n") // 还没热更新进运行时

	row := func(ch, model, id, parent, board string, disabled bool) config.ServiceConfig {
		return config.ServiceConfig{Provider: "acme", Service: "cc", Channel: ch, Model: model, ModelID: id,
			Parent: parent, Board: board, Disabled: disabled, SponsorLevel: config.SponsorLevelCore}
	}
	cfg := &config.AppConfig{
		Onboarding: config.OnboardingConfig{AdminToken: "test-token"},
		Boards:     config.BoardsConfig{Enabled: true},
		Monitors: []config.ServiceConfig{
			row("autocold", "", "ac", "", "hot", false),
			row("mixed", "Haiku", "mx1", "", "hot", false),
			row("mixed", "Opus", "mx2", "acme/cc/mixed", "hot", false),
			row("movedparent", "Haiku", "mp1", "", "hot", false),
			row("movedparent", "Old", "mp2", "acme/cc/movedparent", "cold", false),
			row("coldchild", "Haiku", "cc1", "", "hot", false),
			row("coldchild", "Old", "cc2", "acme/cc/coldchild", "cold", false),
			row("coldchild", "Off", "cc3", "acme/cc/coldchild", "hot", true),
			row("resaved", "Haiku", "rs1", "", "hot", false),
			row("off", "Haiku", "off1", "", "hot", true),
		},
	}
	mover := automove.NewService(nil, cfg)
	mover.SetOverrides(map[storage.MonitorKey]automove.MonitorOverride{
		{Provider: "acme", Service: "cc", Channel: "movedparent", Model: "Haiku"}: {Board: "secondary"},
		{Provider: "acme", Service: "cc", Channel: "autocold"}: {
			Board: "cold", ColdReason: "7 天可用率 2%", SponsorLevel: config.SponsorLevelPulse,
		},
	})
	h := &Handler{
		config:       cfg,
		monitorStore: config.NewMonitorStore(dir),
		autoMover:    mover,
		storage: latestProbeStub{err: probeErr, byModelID: map[string]*storage.ProbeRecord{
			"ac":   {Status: 0, Timestamp: 100},
			"mx1":  {Status: 1, Timestamp: 300}, // 最新一条是绿的
			"mx2":  {Status: 0, Timestamp: 200, Model: "Opus"},
			"mp1":  {Status: 1, Timestamp: 300},
			"mp2":  {Status: 0, Timestamp: 100},
			"cc1":  {Status: 1, Timestamp: 300},
			"cc2":  {Status: 0, Timestamp: 100}, // 冷板子行的旧红
			"cc3":  {Status: 0, Timestamp: 100}, // 停用子行的旧红
			"off1": {Status: 0, Timestamp: 100},
		}},
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/admin/monitors", h.AdminListMonitors)
	r.GET("/api/admin/monitors/:key", h.AdminGetMonitor)
	return r, h
}

func adminGetJSON(t *testing.T, r *gin.Engine, path string, out any) {
	t.Helper()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer test-token")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s = %d: %s", path, w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
		t.Fatal(err)
	}
}

type effectiveListResp struct {
	Monitors []config.MonitorSummary `json:"monitors"`
	Total    int                     `json:"total"`
}

func TestAdminListMonitorsEffectiveState(t *testing.T) {
	r := newEffectiveListHandler(t)
	var resp effectiveListResp
	adminGetJSON(t, r, "/api/admin/monitors", &resp)
	got := map[string]config.MonitorSummary{}
	for _, m := range resp.Monitors {
		got[m.Channel] = m
	}

	ac := got["autocold"]
	if ac.Board != "hot" || ac.SponsorLevel != "core" {
		t.Errorf("配置值被改写: board=%q sponsor=%q", ac.Board, ac.SponsorLevel)
	}
	want := &config.MonitorRuntimeState{Board: "cold", ColdReason: "7 天可用率 2%", SponsorLevel: "pulse", AutoMoved: true, SponsorDemoted: true}
	if !reflect.DeepEqual(ac.Runtime, want) {
		t.Errorf("autocold runtime = %+v, want %+v", ac.Runtime, want)
	}
	if ac.ExpiryState != "expired" {
		t.Errorf("autocold expiry_state = %q", ac.ExpiryState)
	}

	mx := got["mixed"]
	if mx.Runtime == nil || mx.Runtime.AutoMoved || mx.Runtime.SponsorDemoted {
		t.Errorf("未被移动的通道不该带自动标志: %+v", mx.Runtime)
	}
	if mx.LatestProbe == nil || mx.LatestProbe.Status != 1 {
		t.Errorf("latest_probe 语义变了: %+v", mx.LatestProbe)
	}
	if mx.WorstProbe == nil || mx.WorstProbe.Status != 0 || !reflect.DeepEqual(mx.FailingModels, []string{"Opus"}) {
		t.Errorf("mixed worst=%+v failing=%v", mx.WorstProbe, mx.FailingModels)
	}

	if mp := got["movedparent"]; mp.Runtime == nil || mp.Runtime.Board != "secondary" || len(mp.FailingModels) != 0 {
		t.Errorf("备板传播给冷板子行后仍不该算异常: runtime=%+v failing=%v", mp.Runtime, mp.FailingModels)
	}
	if cc := got["coldchild"]; cc.WorstProbe == nil || cc.WorstProbe.Status != 1 || len(cc.FailingModels) != 0 {
		t.Errorf("冷板/停用子行的旧记录不该算异常: worst=%+v failing=%v", cc.WorstProbe, cc.FailingModels)
	}
	if off := got["off"]; off.WorstProbe != nil || off.LatestProbe == nil {
		t.Errorf("停用通道: worst=%+v latest=%+v", off.WorstProbe, off.LatestProbe)
	}
	if got["pending"].Runtime != nil {
		t.Errorf("未加载的通道 runtime 应为 nil: %+v", got["pending"].Runtime)
	}
}

func TestAdminListMonitorsEffectiveFilters(t *testing.T) {
	r := newEffectiveListHandler(t)
	for query, want := range map[string][]string{
		"board=hot":                 {"autocold", "coldchild", "mixed", "movedparent", "off"}, // 旧参数仍按配置值
		"board=cold":                nil,
		"effective_board=hot":       {"coldchild", "mixed", "off"},
		"effective_board=cold":      {"autocold"},
		"effective_board=secondary": {"movedparent", "pending", "resaved"}, // 未加载或刚保存时按配置值
		"health=abnormal":           {"mixed"},
		"expiry=expired":            {"autocold"},
		"expiry=expiring":           nil,
	} {
		var resp effectiveListResp
		adminGetJSON(t, r, "/api/admin/monitors?"+query, &resp)
		var got []string
		for _, m := range resp.Monitors {
			got = append(got, m.Channel)
		}
		if !reflect.DeepEqual(got, want) || resp.Total != len(want) {
			t.Errorf("%s = %v (total %d), want %v", query, got, resp.Total, want)
		}
	}
}

func TestAdminGetMonitorRuntimeSeparateFromConfig(t *testing.T) {
	r := newEffectiveListHandler(t)
	var resp struct {
		Monitor config.MonitorFile          `json:"monitor"`
		Runtime *config.MonitorRuntimeState `json:"runtime"`
	}
	adminGetJSON(t, r, "/api/admin/monitors/acme--cc--autocold", &resp)
	if resp.Runtime == nil || resp.Runtime.Board != "cold" || resp.Runtime.SponsorLevel != "pulse" {
		t.Errorf("runtime = %+v", resp.Runtime)
	}
	// monitor 会被前端原样 PUT 回来，混入运行时值就等于把自动冷板写死进配置。
	if m := resp.Monitor.Monitors[0]; m.Board != "hot" || m.SponsorLevel != config.SponsorLevelCore {
		t.Errorf("monitor 混入了运行时值: board=%q sponsor=%q", m.Board, m.SponsorLevel)
	}
}

// boards 关闭时调度器不看板位，冷板行也在探测，其红应算异常。
func TestAdminListMonitorsBoardsDisabledProbesCold(t *testing.T) {
	r, h := newEffectiveListHandlerWithStorage(t, nil)
	h.config.Boards.Enabled = false
	var resp effectiveListResp
	adminGetJSON(t, r, "/api/admin/monitors?health=abnormal&q=coldchild", &resp)
	if len(resp.Monitors) != 1 || !reflect.DeepEqual(resp.Monitors[0].FailingModels, []string{"Old"}) {
		t.Errorf("boards 关闭: %+v", resp.Monitors)
	}
}

// 探测记录查询失败：普通列表照常返回，按异常筛选必须报错而不是给出「0 条异常」。
func TestAdminListMonitorsAbnormalFilterFailsLoudly(t *testing.T) {
	r, _ := newEffectiveListHandlerWithStorage(t, errors.New("db timeout"))
	var resp effectiveListResp
	adminGetJSON(t, r, "/api/admin/monitors", &resp)
	if resp.Total == 0 {
		t.Error("普通列表应退化返回")
	}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/admin/monitors?health=abnormal", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Errorf("code = %d, body %s", w.Code, w.Body.String())
	}
}

func TestExpiryStateIgnoresHostDST(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	now := time.Date(2026, 3, 2, 0, 30, 0, 0, config.ExpiryTZ).In(ny)
	if got := expiryState("2026-03-16", now); got != "expiring" {
		t.Errorf("跨夏令时的第 14 天 = %q", got)
	}
}
