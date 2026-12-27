// @vitest-environment jsdom
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';

interface Pending {
  path: string;
  signal?: AbortSignal;
  resolve: (v: unknown) => void;
  reject: (e: unknown) => void;
}
const gets = vi.hoisted(() => [] as Pending[]);
const posts = vi.hoisted(() => [] as Pending[]);

vi.mock('../utils/apiClient', () => ({
  // 故意不因 abort 自动拒绝：旧请求可能在中止前已经拿到响应，hook 自己也要挡住
  apiGet: vi.fn((path: string, options?: { signal?: AbortSignal }) =>
    new Promise((resolve, reject) => { gets.push({ path, signal: options?.signal, resolve, reject }); })),
  apiPost: vi.fn((path: string) =>
    new Promise((resolve, reject) => { posts.push({ path, resolve, reject }); })),
  apiPut: vi.fn(),
  apiDelete: vi.fn(),
  ApiError: class ApiError extends Error {},
}));

import { useChangeAdmin } from './useChangeAdmin';

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

let hook: ReturnType<typeof useChangeAdmin>;
function Harness() {
  // eslint-disable-next-line react-hooks/globals -- 测试 harness：把 hook 返回值暴露给用例断言
  hook = useChangeAdmin('token', { status: 'pending', page: 2 });
  return null;
}
const last = () => gets[gets.length - 1];
const reply = (n: number, total: number, tag = 'cr') => ({
  changes: Array.from({ length: n }, (_, i) => ({ public_id: `${tag}-${i}` })),
  total,
});

describe('useChangeAdmin 分页', () => {
  let root: Root;
  beforeEach(async () => {
    gets.length = 0;
    posts.length = 0;
    root = createRoot(document.createElement('div'));
    await act(async () => { root.render(<Harness />); });
  });
  afterEach(async () => { await act(async () => { root.unmount(); }); });

  it('按初始页码取数并给出总数', async () => {
    expect(gets).toHaveLength(1);
    expect(last().path).toBe('/api/admin/changes?limit=20&offset=20&status=pending');
    await act(async () => { last().resolve(reply(5, 25)); });
    expect(hook.total).toBe(25);
    expect(hook.changes).toHaveLength(5);
  });

  it('换筛选回到第 1 页，迟到的旧响应和旧错误都不覆盖新结果', async () => {
    const stale = last();
    await act(async () => { hook.setStatusFilter('applied'); });
    expect(gets).toHaveLength(2);
    expect(last().path).toBe('/api/admin/changes?limit=20&offset=0&status=applied');
    await act(async () => { stale.resolve(reply(5, 25, 'old')); });
    expect(hook.changes).toHaveLength(0);
    expect(hook.isLoading).toBe(true);

    const second = last();
    await act(async () => { hook.setStatusFilter('all'); });
    await act(async () => { last().resolve(reply(1, 1, 'new')); });
    await act(async () => { second.reject(new Error('迟到的失败')); });
    expect(hook.error).toBeNull();
    expect(hook.changes[0].public_id).toBe('new-0');
  });

  it('本页被清空后退回仍有数据的页', async () => {
    await act(async () => { last().resolve(reply(0, 20)); });
    expect(hook.page).toBe(1);
    expect(last().path).toContain('offset=0');
  });

  it('审批等待期间翻页，完成后按新页码刷新', async () => {
    await act(async () => { last().resolve(reply(20, 60)); });
    await act(async () => { void hook.approveChange('cr-0'); });
    await act(async () => { hook.setPage(3); });
    await act(async () => { last().resolve(reply(20, 60)); });
    const before = gets.length;
    await act(async () => { posts[0].resolve({}); });
    expect(gets).toHaveLength(before + 1);
    expect(last().path).toContain('offset=40');
  });
});
