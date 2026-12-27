// @vitest-environment jsdom
//
// 后台页面级守护：网址恢复与写回、待处理角标、实际状态的显示。
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { HelmetProvider } from 'react-helmet-async';
import { I18nextProvider } from 'react-i18next';
import { MemoryRouter, useLocation } from 'react-router-dom';

const calls = vi.hoisted(() => [] as string[]);
const routes = vi.hoisted(() => ({ handler: (() => ({})) as (path: string) => unknown }));

vi.mock('../utils/apiClient', () => {
  class ApiError extends Error {}
  return {
    apiGet: vi.fn(async (path: string) => {
      calls.push(path);
      const result = routes.handler(path);
      if (result === undefined) throw new ApiError('not found');
      return result;
    }),
    apiPost: vi.fn(), apiPut: vi.fn(), apiDelete: vi.fn(), ApiError,
  };
});

import i18n from '../i18n';
import AdminPage from './AdminPage';

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

const monitorSummary = {
  key: 'acme--cc--main', provider: 'acme', service: 'cc', channel: 'main', model_count: 2,
  disabled: false, hidden: false, board: 'hot', category: 'commercial', template: 't', source: 'admin',
  revision: 1, updated_at: '', expires_at: '2026-01-01', expiry_state: 'expired', sponsor_level: 'core',
  latest_probe: { status: 1, latency: 10, timestamp: 2 },
  worst_probe: { status: 0, latency: 10, timestamp: 1, http_code: 503 },
  failing_models: ['Opus'],
  runtime: { board: 'cold', cold_reason: '可用率过低', sponsor_level: 'pulse', auto_moved: true, sponsor_demoted: true },
};
const monitorDetail = {
  monitor: {
    metadata: { source: 'admin', revision: 1, created_at: '', updated_at: '' },
    monitors: [{ provider: 'acme', service: 'cc', channel: 'main', board: 'hot', sponsor_level: 'core', expires_at: '2026-01-01' }],
  },
  runtime: monitorSummary.runtime,
};

function defaultHandler(path: string): unknown {
  const url = new URL(path, 'http://x');
  const isCount = url.searchParams.get('limit') === '1';
  switch (url.pathname) {
    case '/api/admin/submissions': return { submissions: [{ id: 1, public_id: 'sub-1', status: 'pending', created_at: 1 }], total: isCount ? 3 : 100 };
    case '/api/admin/changes': return { changes: [], total: isCount ? 0 : 0 };
    case '/api/admin/monitors': return { monitors: [monitorSummary], total: 1 };
    case '/api/admin/monitors/acme--cc--main': return monitorDetail;
    case '/api/admin/templates': return { templates: [] };
    default: return url.pathname.startsWith('/api/admin/') ? undefined : {};
  }
}

let root: Root;
let container: HTMLElement;
let search = '';
function LocationSpy() {
  // eslint-disable-next-line react-hooks/globals -- 测试用：暴露当前网址
  search = useLocation().search;
  return null;
}

async function open(url: string) {
  await act(async () => {
    root.render(
      <HelmetProvider>
        <I18nextProvider i18n={i18n}>
          <MemoryRouter initialEntries={[url]}>
            <AdminPage />
            <LocationSpy />
          </MemoryRouter>
        </I18nextProvider>
      </HelmetProvider>,
    );
  });
  // 越过搜索防抖窗口：恢复的页码/关键词不能在 300ms 后被打回默认值
  await act(async () => { await vi.advanceTimersByTimeAsync(400); });
}
const button = (text: string) =>
  [...container.querySelectorAll('button')].find(b => b.textContent?.includes(text));

describe('AdminPage 网址状态', () => {
  beforeEach(async () => {
    vi.useFakeTimers();
    await i18n.changeLanguage('zh-CN');
    localStorage.setItem('relay-pulse-admin-token', 'tok');
    calls.length = 0;
    routes.handler = defaultHandler;
    container = document.createElement('div');
    document.body.appendChild(container);
    root = createRoot(container);
  });
  afterEach(async () => {
    await act(async () => { root.unmount(); });
    container.remove();
    localStorage.clear();
    vi.useRealTimers();
  });

  it('收录申请：首个请求就带网址里的筛选，页码不会被防抖重置', async () => {
    await open('/admin?q=abc&status=approved&page=3');
    const lists = calls.filter(c => c.startsWith('/api/admin/submissions?') && !c.includes('limit=1&') && !c.endsWith('limit=1'));
    expect(lists).toEqual(['/api/admin/submissions?status=approved&limit=20&offset=40&q=abc']);
    expect(search).toBe('?q=abc&status=approved&page=3');
  });

  it('通道：恢复筛选，板位按实际生效值请求', async () => {
    await open('/admin?tab=monitors&q=acme&board=cold&health=abnormal&expiry=expired');
    expect(calls).toContain('/api/admin/monitors?effective_board=cold&health=abnormal&expiry=expired&q=acme');
    expect(search).toBe('?tab=monitors&q=acme&board=cold&health=abnormal&expiry=expired');
  });

  it('列表显示实际板位、到期降级和异常模型', async () => {
    await open('/admin?tab=monitors');
    const row = container.querySelector('tbody tr')!;
    expect(row.textContent).toContain('自动冷板');
    expect(row.textContent).toContain('2026-01-01');
    expect(row.textContent).toContain('脉冲（到期降级）');
    expect(row.querySelector('.rounded-full')!.className).toContain('bg-danger');
    expect(row.querySelector('.rounded-full')!.getAttribute('title')).toContain('Opus');
  });

  it('直达通道详情并说明实际状态；返回后网址去掉该通道', async () => {
    await open('/admin?tab=monitors&id=acme--cc--main');
    expect(container.textContent).toContain('当前实际在「冷板」');
    expect(container.textContent).toContain('可用率过低');
    expect(container.textContent).toContain('因到期降为「脉冲」');
    expect(search).toBe('?tab=monitors&id=acme--cc--main');
    await act(async () => { button('返回列表')!.click(); });
    expect(search).toBe('?tab=monitors');
    expect(calls.filter(c => c === '/api/admin/monitors/acme--cc--main')).toHaveLength(1);
  });

  it('网址里的条目打不开时显示错误，不反复重试', async () => {
    await open('/admin?tab=monitors&id=gone--cc--x');
    expect(container.textContent).toContain('not found');
    expect(calls.filter(c => c.endsWith('gone--cc--x'))).toHaveLength(1);
    // 切走后不能把这个编号带到别的标签页
    await act(async () => { button('变更请求')!.click(); });
    expect(search).toBe('?tab=changes');
  });

  it('角标只在有待处理时显示，取数失败不显示', async () => {
    await open('/admin');
    expect(button('申请管理')!.textContent).toBe('申请管理3');
    expect(button('变更请求')!.textContent).toBe('变更请求');
  });

  it('切换标签页清掉别页的参数，保留无关参数', async () => {
    await open('/admin?ref=x&q=abc&page=2');
    await act(async () => { button('变更请求')!.click(); });
    expect(search).toBe('?ref=x&tab=changes');
  });

  it('筛选请求失败时不留着旧列表冒充结果', async () => {
    await open('/admin?tab=monitors');
    expect(container.querySelector('tbody tr')).not.toBeNull();
    routes.handler = p => (p.includes('health=abnormal') ? undefined : defaultHandler(p));
    const select = [...container.querySelectorAll('select')].find(s => s.querySelector('option[value=abnormal]'))!;
    await act(async () => {
      select.value = 'abnormal';
      select.dispatchEvent(new Event('change', { bubbles: true }));
    });
    expect(container.textContent).toContain('not found');
    expect(container.querySelector('tbody tr')).toBeNull();
    expect(container.textContent).not.toContain('共 1 条');
  });

  it('停探模型的旧红不画成红点', async () => {
    const stopped = { ...monitorSummary, worst_probe: undefined, failing_models: undefined, latest_probe: { status: 0, latency: 1, timestamp: 1 } };
    routes.handler = p => (p.startsWith('/api/admin/monitors') ? { monitors: [stopped], total: 1 } : defaultHandler(p));
    await open('/admin?tab=monitors');
    expect(container.querySelector('tbody .rounded-full')!.className).not.toContain('bg-danger');
  });

  it('收录申请：网址页码超出范围时退回最后一页', async () => {
    routes.handler = p => (p.startsWith('/api/admin/submissions') ? { submissions: [], total: 20 } : defaultHandler(p));
    await open('/admin?page=5');
    expect(calls.some(c => c.includes('offset=0'))).toBe(true);
    expect(search).toBe('');
  });

  it('变更请求：深链展开对应条目；审批后离开列表即从网址清除', async () => {
    const cr = {
      id: 1, public_id: 'cr-12345678', status: 'pending', target_provider: 'a', target_service: 'cc', target_channel: 'c',
      target_key: 'a--cc--c', apply_mode: 'manual', auth_fingerprint: '', auth_last4: '', current_snapshot: '{}',
      proposed_changes: '{}', requires_test: false, created_at: 1, updated_at: 1,
    };
    let items = [cr];
    routes.handler = p => (p.startsWith('/api/admin/changes') ? { changes: items, total: items.length } : defaultHandler(p));
    await open('/admin?tab=changes&id=cr-12345678&status=pending');
    expect(search).toBe('?tab=changes&id=cr-12345678&status=pending');
    expect(container.textContent).toContain('共 1 条');
    const approve = [...container.querySelectorAll('button')].find(b => b.textContent?.trim() === i18n.t('admin.changes.approve'))!;
    items = [];
    await act(async () => { approve.click(); });
    expect(search).toBe('?tab=changes&status=pending');
    expect(container.textContent).not.toContain('不在当前列表');
  });

  it('变更请求：深链条目不在列表里时说明，并保留网址', async () => {
    await open('/admin?tab=changes&id=cr-gone0000');
    expect(container.textContent).toContain('不在当前列表');
    expect(search).toBe('?tab=changes&id=cr-gone0000');
  });

  it('切到标签页和窗口重新获得焦点时更新角标', async () => {
    await open('/admin?tab=monitors');
    routes.handler = p => (p.startsWith('/api/admin/submissions') ? { submissions: [], total: 9 } : defaultHandler(p));
    await act(async () => { window.dispatchEvent(new Event('focus')); });
    expect(button('申请管理')!.textContent).toBe('申请管理9');
    calls.length = 0;
    await act(async () => { button('变更请求')!.click(); });
    expect(calls.some(c => c.startsWith('/api/admin/changes?limit=20'))).toBe(true);
  });

  it('未登录时保留网址，登录后再打开', async () => {
    localStorage.clear();
    await open('/admin?tab=monitors&id=acme--cc--main');
    expect(search).toBe('?tab=monitors&id=acme--cc--main');
    expect(calls.filter(c => c.includes('acme--cc--main'))).toHaveLength(0);
  });
});
