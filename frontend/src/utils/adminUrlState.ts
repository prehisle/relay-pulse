/**
 * 管理后台的网址状态：标签页、筛选、页码、当前打开的条目，刷新或收藏后能原样恢复。
 * 三个标签页共用参数名，但网址里只保留**当前标签页**的参数，切换后不残留别页的筛选。
 */
export type AdminTab = 'submissions' | 'monitors' | 'changes';

export interface AdminUrlState {
  tab: AdminTab;
  /** 当前打开的条目：收录申请 / 变更请求的 public_id，或通道 key */
  id: string;
  q: string;
  status: string;
  page: number;
  board: string;
  health: string;
  expiry: string;
}

const OWN_KEYS = ['tab', 'id', 'q', 'status', 'page', 'board', 'health', 'expiry'] as const;

const STATUS_VALUES: Record<AdminTab, readonly string[]> = {
  submissions: ['pending', 'approved', 'rejected', 'published'],
  monitors: ['active', 'disabled', 'hidden'],
  changes: ['pending', 'approved', 'rejected', 'applied'],
};

function oneOf(value: string | null, allowed: readonly string[]): string {
  return value !== null && allowed.includes(value) ? value : '';
}

/** 解析网址；不认识的取值一律当作未设，避免手改网址后带着无效筛选去请求。 */
export function parseAdminUrl(params: URLSearchParams): AdminUrlState {
  const tab = (oneOf(params.get('tab'), ['monitors', 'changes']) || 'submissions') as AdminTab;
  const isMonitors = tab === 'monitors';
  const page = Number(params.get('page'));
  return {
    tab,
    id: params.get('id') ?? '',
    q: tab === 'changes' ? '' : (params.get('q') ?? '').trim(),
    status: oneOf(params.get('status'), STATUS_VALUES[tab]),
    page: !isMonitors && Number.isSafeInteger(page) && page > 1 ? page : 1,
    board: isMonitors ? oneOf(params.get('board'), ['hot', 'secondary', 'cold']) : '',
    health: isMonitors ? oneOf(params.get('health'), ['abnormal']) : '',
    expiry: isMonitors ? oneOf(params.get('expiry'), ['expired', 'expiring']) : '',
  };
}

/** 在现有参数上改写后台自己的键（默认值不写），其他参数原样保留。 */
export function buildAdminUrl(current: URLSearchParams, state: AdminUrlState): URLSearchParams {
  const next = new URLSearchParams(current);
  for (const key of OWN_KEYS) next.delete(key);
  if (state.tab !== 'submissions') next.set('tab', state.tab);
  if (state.id) next.set('id', state.id);
  if (state.q) next.set('q', state.q);
  if (state.status) next.set('status', state.status);
  if (state.page > 1) next.set('page', String(state.page));
  if (state.board) next.set('board', state.board);
  if (state.health) next.set('health', state.health);
  if (state.expiry) next.set('expiry', state.expiry);
  return next;
}
