package automove

import (
	"context"
	"maps"
	"testing"
	"time"

	"monitor/internal/config"
	"monitor/internal/storage"
)

func TestIsSponsorExpired(t *testing.T) {
	tests := []struct {
		name      string
		expiresAt string
		nowUTC    time.Time
		want      bool
	}{
		{
			name:      "空字符串不过期",
			expiresAt: "",
			nowUTC:    time.Date(2026, 7, 8, 0, 0, 0, 0, time.UTC),
			want:      false,
		},
		{
			name:      "解析失败不过期",
			expiresAt: "not-a-date",
			nowUTC:    time.Date(2026, 7, 8, 0, 0, 0, 0, time.UTC),
			want:      false,
		},
		{
			name:      "到期日当天仍有效（CST 视角）",
			expiresAt: "2026-07-07",
			nowUTC:    time.Date(2026, 7, 7, 15, 59, 59, 0, time.UTC), // CST 2026-07-07 23:59:59
			want:      false,
		},
		{
			name:      "CST 次日零点整即判过期",
			expiresAt: "2026-07-07",
			nowUTC:    time.Date(2026, 7, 7, 16, 0, 0, 0, time.UTC), // CST 2026-07-08 00:00:00
			want:      true,
		},
		{
			name:      "生产实例复现：CST 次日凌晨已过期，UTC 当天日期仍是到期日当天",
			expiresAt: "2026-07-07",
			nowUTC:    time.Date(2026, 7, 7, 16, 13, 0, 0, time.UTC), // CST 2026-07-08 00:13
			want:      true,
		},
		{
			name:      "远期未到期",
			expiresAt: "2099-01-01",
			nowUTC:    time.Date(2026, 7, 8, 0, 0, 0, 0, time.UTC),
			want:      false,
		},
		{
			name:      "早已过期",
			expiresAt: "2020-01-01",
			nowUTC:    time.Date(2026, 7, 8, 0, 0, 0, 0, time.UTC),
			want:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isSponsorExpired(tt.expiresAt, tt.nowUTC)
			if got != tt.want {
				t.Errorf("isSponsorExpired(%q, %v) = %v, want %v", tt.expiresAt, tt.nowUTC, got, tt.want)
			}
		})
	}
}

// 自动移板关闭后，赞助到期仍须降级，且不得留下任何板位 override。
func TestAutoMoveDisabled_SponsorExpiryStillApplies(t *testing.T) {
	today := time.Now().In(sponsorExpiryTZ)
	yesterday := today.AddDate(0, 0, -1).Format("2006-01-02")
	tomorrow := today.AddDate(0, 0, 1).Format("2006-01-02")
	row := func(channel, board string, level config.SponsorLevel, expires string) config.ServiceConfig {
		return config.ServiceConfig{Provider: "p", Service: "cc", Channel: channel, Board: board, SponsorLevel: level, ExpiresAt: expires}
	}
	hidden := row("hidden", "hot", config.SponsorLevelCore, yesterday)
	hidden.Hidden = true
	child := row("expired", "hot", config.SponsorLevelCore, yesterday)
	child.Model, child.Parent = "m2", "p/cc/expired"
	monitors := []config.ServiceConfig{
		row("expired", "hot", config.SponsorLevelBackbone, yesterday),
		row("expired-cold", "cold", config.SponsorLevelBeacon, yesterday),
		row("active", "hot", config.SponsorLevelCore, tomorrow),
		row("no-date", "hot", config.SponsorLevelCore, ""),
		row("pulse", "hot", config.SponsorLevelPulse, yesterday),
		hidden, child,
	}
	key := func(channel string) storage.MonitorKey {
		return storage.MonitorKey{Provider: "p", Service: "cc", Channel: channel}
	}
	want := map[storage.MonitorKey]MonitorOverride{
		key("expired"):      {SponsorLevel: config.SponsorLevelPulse},
		key("expired-cold"): {SponsorLevel: config.SponsorLevelPulse},
	}
	stale := map[storage.MonitorKey]MonitorOverride{
		key("active"):  {Board: "cold", ColdReason: "旧的自动冷板"},
		key("expired"): {Board: "secondary", SponsorLevel: config.SponsorLevelPulse},
	}

	for _, boardsEnabled := range []bool{true, false} {
		cfg := &config.AppConfig{Boards: config.BoardsConfig{Enabled: boardsEnabled}, Monitors: monitors}
		for name, run := range map[string]func(*Service){
			"Evaluate":     func(s *Service) { s.Evaluate(context.Background()) },
			"UpdateConfig": func(s *Service) { s.UpdateConfig(cfg) },
		} {
			svc := NewService(newMockStorage(), cfg)
			svc.SetOverrides(maps.Clone(stale))
			run(svc)
			if got := svc.Overrides(); !maps.Equal(got, want) {
				t.Errorf("%s boards=%v: got %+v, want %+v", name, boardsEnabled, got, want)
			}
			applied := ApplyOverrides(monitors, svc.Overrides(), nil, time.Minute)
			for i, m := range applied {
				if m.Board != monitors[i].Board {
					t.Errorf("%s: %s 板位被改成 %q", name, m.Channel, m.Board)
				}
			}
			if got := applied[len(applied)-1].SponsorLevel; got != config.SponsorLevelPulse {
				t.Errorf("%s: 子模型行未继承降级，得到 %q", name, got)
			}
		}
	}

	// 续费（到期日后移）后热更新应立即恢复原等级
	renewed := &config.AppConfig{Monitors: []config.ServiceConfig{row("expired", "hot", config.SponsorLevelBackbone, tomorrow)}}
	svc := NewService(newMockStorage(), renewed)
	svc.SetOverrides(maps.Clone(want))
	svc.UpdateConfig(renewed)
	if got := svc.Overrides(); len(got) != 0 {
		t.Errorf("续费后仍有 override: %+v", got)
	}
}

// 同一实例上「启用→到期→热更新→续费→关闭」连续切换：降级不闪断，续费即恢复，关闭后不留板位。
func TestSponsorExpiry_AcrossConfigChanges(t *testing.T) {
	today := time.Now().In(sponsorExpiryTZ)
	yesterday := today.AddDate(0, 0, -1).Format("2006-01-02")
	tomorrow := today.AddDate(0, 0, 1).Format("2006-01-02")
	build := func(autoMove bool, expires string) *config.AppConfig {
		cfg := expiredAutoMoveCfg(
			config.ServiceConfig{Provider: "p", Service: "cc", Channel: "config-cold", Board: "cold", SponsorLevel: config.SponsorLevelBeacon, ExpiresAt: expires},
			config.ServiceConfig{Provider: "p", Service: "cc", Channel: "auto-cold", Board: "hot", SponsorLevel: config.SponsorLevelBeacon, ExpiresAt: expires},
		)
		cfg.Boards.AutoMove.Enabled = autoMove
		return cfg
	}
	configCold := storage.MonitorKey{Provider: "p", Service: "cc", Channel: "config-cold"}
	autoCold := storage.MonitorKey{Provider: "p", Service: "cc", Channel: "auto-cold"}
	store := newMockStorage()
	store.history[autoCold] = makeRecords(0, 20)
	svc := NewService(store, build(true, yesterday))

	check := func(step string, wantLevel config.SponsorLevel, wantAutoColdBoard string) {
		t.Helper()
		for _, k := range []storage.MonitorKey{configCold, autoCold} {
			if ov, _ := svc.GetBoardOverride(k); ov.SponsorLevel != wantLevel {
				t.Errorf("%s: %s 等级覆盖=%q，期望 %q", step, k.Channel, ov.SponsorLevel, wantLevel)
			}
		}
		if ov, _ := svc.GetBoardOverride(configCold); ov.Board != "" {
			t.Errorf("%s: 配置冷板不应产生板位覆盖，得到 %q", step, ov.Board)
		}
		if ov, _ := svc.GetBoardOverride(autoCold); ov.Board != wantAutoColdBoard {
			t.Errorf("%s: 自动冷板覆盖=%q，期望 %q", step, ov.Board, wantAutoColdBoard)
		}
	}

	svc.Evaluate(context.Background())
	check("启用且到期", config.SponsorLevelPulse, "cold")
	svc.UpdateConfig(build(true, yesterday))
	check("热更新后、重评前", config.SponsorLevelPulse, "cold")
	svc.UpdateConfig(build(true, tomorrow))
	check("续费热更新", "", "cold")

	// 直接从带旧降级的自动冷板状态重评（等价于重启恢复），续费后也不得残留
	svc.SetOverrides(map[storage.MonitorKey]MonitorOverride{autoCold: {Board: "cold", SponsorLevel: config.SponsorLevelPulse}})
	svc.Evaluate(context.Background())
	check("续费后重评", "", "cold")

	svc.UpdateConfig(build(false, yesterday))
	check("关闭移板且到期", config.SponsorLevelPulse, "")
}
