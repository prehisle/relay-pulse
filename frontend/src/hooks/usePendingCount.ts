import { useEffect, useState } from 'react';
import { apiGet } from '../utils/apiClient';

/**
 * 取某个后台列表的待处理总数（标签页角标用）。
 *
 * listData 传该列表当前的数据引用：列表每次重新取到数据（含审批后的刷新）就重取一次总数；
 * 从别的窗口切回来时也重取，后台常开着，新申请要能看到。
 * 取不到时返回 null——接口失败或功能未启用时不显示角标，不能显示成 0。
 */
export function usePendingCount(path: string, token: string, listData: unknown): number | null {
  const [count, setCount] = useState<number | null>(null);
  const [focusTick, setFocusTick] = useState(0);

  useEffect(() => {
    const onFocus = () => setFocusTick(n => n + 1);
    window.addEventListener('focus', onFocus);
    return () => window.removeEventListener('focus', onFocus);
  }, []);

  useEffect(() => {
    if (!token) return;
    const ac = new AbortController();
    apiGet<{ total: number }>(`${path}?status=pending&limit=1`, {
      headers: { Authorization: `Bearer ${token}` },
      signal: ac.signal,
    })
      .then(resp => { if (!ac.signal.aborted) setCount(resp.total); })
      .catch(() => { if (!ac.signal.aborted) setCount(null); });
    return () => ac.abort();
  }, [path, token, listData, focusTick]);

  return count;
}
