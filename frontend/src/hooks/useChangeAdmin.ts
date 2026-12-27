import { useState, useCallback, useEffect, useMemo, useRef } from 'react';
import { apiGet, apiPost, apiPut, apiDelete, ApiError } from '../utils/apiClient';
import type { AdminChangeRequest, ChangeRequestStatus } from '../types/change';

type ChangeAction = 'approve' | 'reject' | 'apply' | 'delete';

export const CHANGES_PAGE_SIZE = 20;

/** 列表的初始筛选（从网址恢复）；挂载后改它不生效。 */
export interface ChangeAdminInitial {
  status?: ChangeRequestStatus | 'all';
  page?: number;
}

export function useChangeAdmin(token: string, initial: ChangeAdminInitial = {}) {
  const [changes, setChanges] = useState<AdminChangeRequest[]>([]);
  const [isLoading, setIsLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [featureDisabled, setFeatureDisabled] = useState(false);
  const [total, setTotal] = useState(0);
  const [hasLoaded, setHasLoaded] = useState(false);
  const [statusFilter, setStatusFilterState] = useState<ChangeRequestStatus | 'all'>(initial.status ?? 'all');
  const [page, setPage] = useState(initial.page ?? 1);
  const listAbortRef = useRef<AbortController | null>(null);
  const [selectedChange, setSelectedChange] = useState<AdminChangeRequest | null>(null);

  // per-id 操作态：admin 可能并发对不同 change 操作，单值标志会互相覆盖（A 的 finally 清掉 B），故用 map
  const [pendingActions, setPendingActions] = useState<Record<string, ChangeAction>>({});
  const markPending = useCallback((id: string, action: ChangeAction) => {
    setPendingActions(prev => ({ ...prev, [id]: action }));
  }, []);
  const clearPending = useCallback((id: string) => {
    setPendingActions(prev => {
      const next = { ...prev };
      delete next[id];
      return next;
    });
  }, []);

  const headers = useMemo(
    (): Record<string, string> => (token ? { Authorization: `Bearer ${token}` } : {}),
    [token],
  );

  const fetchList = useCallback(async () => {
    if (!token) return;
    // 中止上一条在途列表请求：快速切换筛选或翻页时，迟到的旧响应不能覆盖新结果。
    listAbortRef.current?.abort();
    const ac = new AbortController();
    listAbortRef.current = ac;
    setIsLoading(true);
    setError(null);
    setFeatureDisabled(false);
    try {
      const params = new URLSearchParams({
        limit: String(CHANGES_PAGE_SIZE),
        offset: String((page - 1) * CHANGES_PAGE_SIZE),
      });
      if (statusFilter !== 'all') params.set('status', statusFilter);
      const resp = await apiGet<{ changes: AdminChangeRequest[]; total: number }>(
        `/api/admin/changes?${params.toString()}`,
        { headers, signal: ac.signal },
      );
      if (ac.signal.aborted) return;
      const items = resp.changes || [];
      setChanges(items);
      setTotal(resp.total);
      setHasLoaded(true);
      // 末页最后一条被处理掉后本页变空，退回到还有数据的最后一页
      if (items.length === 0 && page > 1) {
        setPage(Math.min(page - 1, Math.max(1, Math.ceil(resp.total / CHANGES_PAGE_SIZE))));
      }
    } catch (e) {
      if (ac.signal.aborted || (e instanceof DOMException && e.name === 'AbortError')) return;
      if (e instanceof ApiError && e.code === 'FEATURE_DISABLED') {
        setFeatureDisabled(true);
      } else {
        setError(e instanceof ApiError ? e.message : 'Failed to load change requests');
      }
    } finally {
      if (listAbortRef.current === ac) setIsLoading(false);
    }
  }, [token, statusFilter, page, headers]);

  // 写操作等待期间用户可能已翻页或换筛选，成功后的刷新要用最新参数，不能用闭包里的旧 fetchList。
  const fetchListRef = useRef(fetchList);
  useEffect(() => {
    fetchListRef.current = fetchList;
  }, [fetchList]);

  // 卸载时中止在途请求；在途写操作晚于卸载返回时，也不再发起列表查询。
  useEffect(() => () => {
    fetchListRef.current = async () => {};
    listAbortRef.current?.abort();
  }, []);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- 挂载/筛选变更即取数：fetchList 在 await 前同步置 loading/清错误为有意
    fetchList();
  }, [fetchList]);

  /** 换状态筛选时回到第 1 页，否则旧页码可能超出新结果的范围。 */
  const setStatusFilter = useCallback((filter: ChangeRequestStatus | 'all') => {
    setStatusFilterState(filter);
    setPage(1);
  }, []);

  const fetchDetail = useCallback(async (id: string) => {
    if (!token) return;
    setError(null);
    try {
      const resp = await apiGet<{ change: AdminChangeRequest; new_key?: string }>(`/api/admin/changes/${id}`, { headers });
      setSelectedChange(resp.change);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : 'Failed to load change request detail');
    }
  }, [token, headers]);

  const updateChange = useCallback(async (id: string, updates: Record<string, unknown>) => {
    if (!token) return;
    setError(null);
    try {
      await apiPut(`/api/admin/changes/${id}`, updates, { headers });
      await fetchListRef.current();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : 'Failed to update change request');
    }
  }, [token, headers]);

  const approveChange = useCallback(async (id: string, note?: string) => {
    if (!token) return;
    setError(null);
    markPending(id, 'approve');
    try {
      await apiPost(`/api/admin/changes/${id}/approve`, { note }, { headers });
      await fetchListRef.current();
      setSelectedChange(null);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : 'Failed to approve');
    } finally {
      clearPending(id);
    }
  }, [token, headers, markPending, clearPending]);

  const rejectChange = useCallback(async (id: string, note: string) => {
    if (!token) return;
    setError(null);
    markPending(id, 'reject');
    try {
      await apiPost(`/api/admin/changes/${id}/reject`, { note }, { headers });
      await fetchListRef.current();
      setSelectedChange(null);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : 'Failed to reject');
    } finally {
      clearPending(id);
    }
  }, [token, headers, markPending, clearPending]);

  const applyChange = useCallback(async (id: string) => {
    if (!token) return;
    setError(null);
    markPending(id, 'apply');
    try {
      await apiPost(`/api/admin/changes/${id}/apply`, {}, { headers });
      await fetchListRef.current();
      setSelectedChange(null);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : 'Failed to apply');
    } finally {
      clearPending(id);
    }
  }, [token, headers, markPending, clearPending]);

  const deleteChange = useCallback(async (id: string) => {
    if (!token) return;
    setError(null);
    markPending(id, 'delete');
    try {
      await apiDelete(`/api/admin/changes/${id}`, { headers });
      await fetchListRef.current();
      setSelectedChange(null);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : 'Failed to delete');
    } finally {
      clearPending(id);
    }
  }, [token, headers, markPending, clearPending]);

  return {
    changes,
    total,
    hasLoaded,
    page,
    setPage,
    isLoading,
    error,
    featureDisabled,
    statusFilter,
    setStatusFilter,
    selectedChange,
    setSelectedChange,
    pendingActions,
    fetchList,
    fetchDetail,
    updateChange,
    approveChange,
    rejectChange,
    applyChange,
    deleteChange,
  };
}
