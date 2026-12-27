import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import type { MonitorSummary } from '../../types/monitor';

interface MonitorListProps {
  monitors: MonitorSummary[];
  total: number;
  isLoading: boolean;
  loadFailed: boolean;
  boardFilter: string;
  setBoardFilter: (v: string) => void;
  statusFilter: string;
  setStatusFilter: (v: string) => void;
  healthFilter: string;
  setHealthFilter: (v: string) => void;
  expiryFilter: string;
  setExpiryFilter: (v: string) => void;
  searchQuery: string;
  setSearchQuery: (v: string) => void;
  onSelect: (key: string) => void;
  onRefresh: () => void;
}

export function MonitorList({
  monitors, total, isLoading, loadFailed,
  boardFilter, setBoardFilter,
  statusFilter, setStatusFilter,
  healthFilter, setHealthFilter,
  expiryFilter, setExpiryFilter,
  searchQuery, setSearchQuery,
  onSelect, onRefresh,
}: MonitorListProps) {
  const { t } = useTranslation();

  return (
    <div className="space-y-4">
      {/* 过滤栏 */}
      <div className="flex flex-wrap gap-3 items-center">
        <input
          type="text"
          value={searchQuery}
          onChange={(e) => setSearchQuery(e.target.value)}
          placeholder={t('admin.monitors.searchPlaceholder')}
          className="flex-1 min-w-[200px] px-3 py-2 rounded-lg bg-elevated border border-default text-primary text-sm focus:outline-none focus:border-accent"
        />

        <select
          value={boardFilter}
          onChange={(e) => setBoardFilter(e.target.value)}
          className="px-3 py-2 rounded-lg bg-elevated border border-default text-primary text-sm"
        >
          <option value="">{t('admin.monitors.allBoards')}</option>
          <option value="hot">Hot</option>
          <option value="secondary">Secondary</option>
          <option value="cold">Cold</option>
        </select>

        <select
          value={statusFilter}
          onChange={(e) => setStatusFilter(e.target.value)}
          className="px-3 py-2 rounded-lg bg-elevated border border-default text-primary text-sm"
        >
          <option value="">{t('admin.monitors.allStatus')}</option>
          <option value="active">{t('admin.monitors.statusActive')}</option>
          <option value="disabled">{t('admin.monitors.statusDisabled')}</option>
          <option value="hidden">{t('admin.monitors.statusHidden')}</option>
        </select>

        <select
          value={healthFilter}
          onChange={(e) => setHealthFilter(e.target.value)}
          className="px-3 py-2 rounded-lg bg-elevated border border-default text-primary text-sm"
        >
          <option value="">{t('admin.monitors.allHealth')}</option>
          <option value="abnormal">{t('admin.monitors.healthAbnormal')}</option>
        </select>

        <select
          value={expiryFilter}
          onChange={(e) => setExpiryFilter(e.target.value)}
          className="px-3 py-2 rounded-lg bg-elevated border border-default text-primary text-sm"
        >
          <option value="">{t('admin.monitors.allExpiry')}</option>
          <option value="expired">{t('admin.monitors.expiryExpired')}</option>
          <option value="expiring">{t('admin.monitors.expiryExpiring')}</option>
        </select>

        <button
          onClick={onRefresh}
          className="px-3 py-2 rounded-lg border border-default text-secondary hover:text-primary text-sm transition"
        >
          {t('admin.monitors.refresh')}
        </button>
      </div>

      {/* 统计 */}
      {!loadFailed && (
        <div className="text-sm text-muted">
          {t('admin.monitors.total', { count: total })}
        </div>
      )}

      {/* 表格 */}
      {isLoading ? (
        <div className="text-center py-8 text-muted">{t('admin.table.loading')}</div>
      ) : loadFailed ? null : monitors.length === 0 ? (
        <div className="text-center py-8 text-muted">{t('admin.table.empty')}</div>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-default text-left text-muted">
                <th className="py-2 px-3">{t('admin.monitors.colProvider')}</th>
                <th className="py-2 px-3">{t('admin.monitors.colService')}</th>
                <th className="py-2 px-3">{t('admin.monitors.colChannel')}</th>
                <th className="py-2 px-3">{t('admin.monitors.colModels')}</th>
                <th className="py-2 px-3 text-center">{t('admin.monitors.colLatestStatus')}</th>
                <th className="py-2 px-3 text-right">{t('admin.monitors.colLatestLatency')}</th>
                <th className="py-2 px-3">{t('admin.monitors.colLatestTime')}</th>
                <th className="py-2 px-3">{t('admin.monitors.colBoard')}</th>
                <th className="py-2 px-3">{t('admin.monitors.colStatus')}</th>
                <th className="py-2 px-3">{t('admin.monitors.colExpires')}</th>
                <th className="py-2 px-3">{t('admin.monitors.colSource')}</th>
              </tr>
            </thead>
            <tbody>
              {monitors.map((m) => (
                <tr
                  key={m.key}
                  onClick={() => onSelect(m.key)}
                  className="border-b border-default/50 hover:bg-elevated/50 cursor-pointer transition"
                >
                  <td className="py-2.5 px-3 text-primary font-medium">{m.provider}</td>
                  <td className="py-2.5 px-3 text-secondary">{m.service}</td>
                  <td className="py-2.5 px-3 text-secondary">{m.channel_name || m.channel}</td>
                  <td className="py-2.5 px-3 text-muted">{m.model_count}</td>
                  <td className="py-2.5 px-3 text-center">
                    <LatestStatusDot monitor={m} />
                  </td>
                  <td className="py-2.5 px-3 text-right text-secondary">
                    {m.latest_probe && m.latest_probe.latency > 0
                      ? `${m.latest_probe.latency}ms`
                      : <span className="text-muted">-</span>}
                  </td>
                  <td className="py-2.5 px-3 text-muted text-xs">
                    {m.latest_probe
                      ? formatRelativeTime(m.latest_probe.timestamp, t)
                      : '-'}
                  </td>
                  <td className="py-2.5 px-3">
                    <BoardBadge monitor={m} />
                  </td>
                  <td className="py-2.5 px-3">
                    <StatusBadge disabled={m.disabled} hidden={m.hidden} />
                  </td>
                  <td className="py-2.5 px-3">
                    <SponsorCell monitor={m} />
                  </td>
                  <td className="py-2.5 px-3 text-muted text-xs">{m.source}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

/** 显示实际生效的板位；被系统移动过的额外标「自动」，悬停给出配置值和原因。 */
function BoardBadge({ monitor }: { monitor: MonitorSummary }) {
  const { t } = useTranslation();
  const colors: Record<string, string> = {
    hot: 'bg-success/20 text-success',
    secondary: 'bg-warning/20 text-warning',
    cold: 'bg-muted/20 text-muted',
  };
  const labels: Record<string, string> = {
    hot: t('admin.monitors.boardHot'),
    secondary: t('admin.monitors.boardSecondary'),
    cold: t('admin.monitors.boardCold'),
  };
  // 空 board 字段视为 hot（与服务端默认语义一致），保证颜色与文字始终匹配
  const configBoard = (monitor.board?.trim() || 'hot').toLowerCase();
  const autoMoved = !!monitor.runtime?.auto_moved;
  const effectiveBoard = (autoMoved && monitor.runtime?.board) || configBoard;
  const title = [
    autoMoved ? t('admin.monitors.configuredBoard', { board: labels[configBoard] || configBoard }) : '',
    effectiveBoard === 'cold' ? monitor.runtime?.cold_reason : '',
  ].filter(Boolean).join('\n') || undefined;
  return (
    <span
      title={title}
      className={`px-2 py-0.5 rounded text-xs font-medium whitespace-nowrap ${colors[effectiveBoard] || colors.hot}`}
    >
      {autoMoved
        ? t('admin.monitors.autoBoard', { board: labels[effectiveBoard] || effectiveBoard })
        : labels[effectiveBoard] || labels.hot}
    </span>
  );
}

/** 实际赞助等级 + 到期日；等级因到期被降低时标明。 */
function SponsorCell({ monitor }: { monitor: MonitorSummary }) {
  const { t } = useTranslation();
  const level = monitor.runtime ? monitor.runtime.sponsor_level : monitor.sponsor_level;
  if (!level && !monitor.expires_at) return <span className="text-muted text-xs">-</span>;
  const levelName = t(`admin.monitors.sponsorLevels.${level || 'none'}`, { defaultValue: level });
  const color =
    monitor.expiry_state === 'expired' ? 'text-danger' :
    monitor.expiry_state === 'expiring' ? 'text-warning' :
    'text-muted';
  return (
    <span className="text-xs whitespace-nowrap">
      <span className="block text-secondary">
        {monitor.runtime?.sponsor_demoted
          ? t('admin.monitors.sponsorDemoted', { level: levelName })
          : levelName}
      </span>
      {monitor.expires_at && <span className={`block ${color}`}>{monitor.expires_at}</span>}
    </span>
  );
}

/** 取仍在探测的模型里最差的一条；都没有现状时用灰点，不拿停探前的旧红当异常。 */
function LatestStatusDot({ monitor }: { monitor: MonitorSummary }) {
  const { t } = useTranslation();
  const probe = monitor.worst_probe;
  if (!probe && monitor.latest_probe) {
    return (
      <span
        className="inline-block w-2.5 h-2.5 rounded-full border border-current text-muted"
        title={t('admin.monitors.notProbing')}
      />
    );
  }
  if (!probe) {
    return <span className="text-muted text-xs" title={t('admin.monitors.latestProbe.none')}>-</span>;
  }
  const color =
    probe.status === 1 ? 'bg-success' :
    probe.status === 2 ? 'bg-warning' :
    probe.status === 0 ? 'bg-danger' :
    'bg-muted';
  // tooltip 显示 sub_status + http_code，方便鼠标停留看细节
  const detailParts = [
    probe.sub_status,
    probe.http_code ? `HTTP ${probe.http_code}` : '',
  ].filter(Boolean);
  const failing = monitor.failing_models ?? [];
  const title = [
    failing.length > 0 ? t('admin.monitors.failingModels', { models: failing.join(', ') }) : '',
    detailParts.join(' · '),
  ].filter(Boolean).join('\n') || undefined;
  return <span className={`inline-block w-2.5 h-2.5 rounded-full ${color}`} title={title} />;
}

// formatRelativeTime 把 Unix 秒转成"X 分钟前 / X 小时前 / YYYY-MM-DD"。
// 与现状页 Tooltip 的时间格式保持一致：分钟级精度即可，不必到秒。
function formatRelativeTime(unixSec: number, t: TFunction): string {
  const now = Date.now() / 1000;
  const diff = Math.max(0, now - unixSec);
  if (diff < 60) return t('admin.monitors.latestProbe.justNow');
  if (diff < 3600) return t('admin.monitors.latestProbe.minutesAgo', { count: Math.floor(diff / 60) });
  if (diff < 86400) return t('admin.monitors.latestProbe.hoursAgo', { count: Math.floor(diff / 3600) });
  if (diff < 7 * 86400) return t('admin.monitors.latestProbe.daysAgo', { count: Math.floor(diff / 86400) });
  // 超过 7 天回退到绝对日期，避免"30 天前"造成的歧义
  const d = new Date(unixSec * 1000);
  const yyyy = d.getFullYear();
  const mm = String(d.getMonth() + 1).padStart(2, '0');
  const dd = String(d.getDate()).padStart(2, '0');
  return `${yyyy}-${mm}-${dd}`;
}

function StatusBadge({ disabled, hidden }: { disabled: boolean; hidden: boolean }) {
  const { t } = useTranslation();
  if (disabled) {
    return <span className="px-2 py-0.5 rounded text-xs font-medium bg-danger/20 text-danger">{t('admin.monitors.statusDisabled')}</span>;
  }
  if (hidden) {
    return <span className="px-2 py-0.5 rounded text-xs font-medium bg-warning/20 text-warning">{t('admin.monitors.statusHidden')}</span>;
  }
  return <span className="px-2 py-0.5 rounded text-xs font-medium bg-success/20 text-success">{t('admin.monitors.statusActive')}</span>;
}
