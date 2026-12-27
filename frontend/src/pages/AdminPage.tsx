import { useEffect, useState } from 'react';
import { Helmet } from 'react-helmet-async';
import { useTranslation } from 'react-i18next';
import { useSearchParams } from 'react-router-dom';
import { Loader2 } from 'lucide-react';
import { useAdmin } from '../hooks/useAdmin';
import { useMonitorAdmin } from '../hooks/useMonitorAdmin';
import { useChangeAdmin } from '../hooks/useChangeAdmin';
import { usePendingCount } from '../hooks/usePendingCount';
import { buildAdminUrl, parseAdminUrl, type AdminTab } from '../utils/adminUrlState';
import type { ChangeRequestStatus } from '../types/change';
import type { SubmissionStatus } from '../types/onboarding';
import { AdminAuth } from '../components/admin/AdminAuth';
import { SubmissionList } from '../components/admin/SubmissionList';
import { SubmissionDetail } from '../components/admin/SubmissionDetail';
import { MonitorList } from '../components/admin/MonitorList';
import { MonitorDetail } from '../components/admin/MonitorDetail';
import { MonitorForm } from '../components/admin/MonitorForm';
import { ChangeRequestList } from '../components/admin/ChangeRequestList';

export default function AdminPage() {
  const { t } = useTranslation();
  const [searchParams, setSearchParams] = useSearchParams();
  // 网址只在挂载时读一次，之后由页面状态单向写回；筛选参数只交给它所属的那个标签页。
  const [initial] = useState(() => parseAdminUrl(searchParams));
  const [activeTab, setActiveTab] = useState<AdminTab>(initial.tab);
  // 网址里带的条目还没打开（未登录、加载中或加载失败）时先记着，避免被写回逻辑抹掉
  const [pendingOpenId, setPendingOpenId] = useState(initial.id);
  const [expandedChangeId, setExpandedChangeId] = useState<string | null>(null);
  const [showCreateForm, setShowCreateForm] = useState(false);

  const {
    token, isAuthenticated, setToken, logout,
    submissions, total, statusFilter, setStatusFilter,
    page, setPage, isLoading, fetchList: fetchSubmissions, searchQuery, setSearchQuery, debouncedSearchQuery,
    selectedSubmission, selectedApiKey, showApiKey, setShowApiKey,
    fetchDetail, fetchTemplates, updateSubmission, testSubmission, rejectSubmission, deleteSubmission, publishSubmission,
    detailLoadingId, cancelDetail,
    setSelectedSubmission,
    error: submissionError,
    suggestedChannel,
  } = useAdmin(initial.tab === 'submissions'
    ? { q: initial.q, page: initial.page, status: (initial.status || 'all') as SubmissionStatus | 'all' }
    : {});

  const monitor = useMonitorAdmin(token, initial.tab === 'monitors' ? initial : {});
  const changeAdmin = useChangeAdmin(token, initial.tab === 'changes'
    ? { page: initial.page, status: (initial.status || 'all') as ChangeRequestStatus | 'all' }
    : {});

  // 变更请求在列表内展开，没有单独的详情页：网址指定的条目等列表里出现了才算打开；
  // 已展开的条目离开列表（审批后不再符合筛选、被删除）即视为关闭。
  const inChangeList = (id: string) => changeAdmin.changes.some(c => c.public_id === id);
  const openChangeId = [expandedChangeId ?? '', pendingOpenId].find(id => id && inChangeList(id)) ?? null;
  const selectChange = (id: string | null) => {
    setPendingOpenId('');
    setExpandedChangeId(id);
  };

  const countToken = isAuthenticated ? token : '';
  const pendingSubmissions = usePendingCount('/api/admin/submissions', countToken, submissions);
  const pendingChanges = usePendingCount('/api/admin/changes', countToken, changeAdmin.changes);

  // 登录后打开网址里指定的条目；登录失效时保留待打开状态，重新登录后再试
  const fetchMonitorDetail = monitor.fetchDetail;
  useEffect(() => {
    if (!isAuthenticated || !pendingOpenId || initial.tab === 'changes') return;
    const open = initial.tab === 'monitors' ? fetchMonitorDetail : fetchDetail;
    void open(pendingOpenId).then(ok => {
      if (ok) setPendingOpenId('');
    });
  }, [isAuthenticated, pendingOpenId, initial.tab, fetchMonitorDetail, fetchDetail]);

  // 页面状态写回网址（replace：筛选变化不堆历史记录）
  useEffect(() => {
    const blank = { q: '', status: '', page: 1, board: '', health: '', expiry: '' };
    const next = buildAdminUrl(searchParams,
      activeTab === 'monitors' ? {
        ...blank,
        tab: activeTab,
        id: monitor.detailLoadingId || monitor.selectedKey || pendingOpenId,
        q: monitor.debouncedSearchQuery,
        status: monitor.statusFilter,
        board: monitor.boardFilter,
        health: monitor.healthFilter,
        expiry: monitor.expiryFilter,
      } : activeTab === 'changes' ? {
        ...blank,
        tab: activeTab,
        id: openChangeId ?? pendingOpenId,
        status: changeAdmin.statusFilter === 'all' ? '' : changeAdmin.statusFilter,
        page: changeAdmin.page,
      } : {
        ...blank,
        tab: activeTab,
        id: detailLoadingId || selectedSubmission?.public_id || pendingOpenId,
        q: debouncedSearchQuery,
        status: statusFilter === 'all' ? '' : statusFilter,
        page,
      });
    if (next.toString() !== searchParams.toString()) setSearchParams(next, { replace: true });
  }, [
    activeTab, searchParams, setSearchParams, pendingOpenId, openChangeId,
    monitor.detailLoadingId, monitor.selectedKey, monitor.debouncedSearchQuery, monitor.statusFilter,
    monitor.boardFilter, monitor.healthFilter, monitor.expiryFilter,
    changeAdmin.statusFilter, changeAdmin.page,
    detailLoadingId, selectedSubmission?.public_id, debouncedSearchQuery, statusFilter, page,
  ]);

  const handleTabChange = (tab: AdminTab) => {
    cancelDetail();
    monitor.cancelDetail();
    setActiveTab(tab);
    setPendingOpenId('');
    setExpandedChangeId(null);
    setShowCreateForm(false);
    monitor.setSelectedMonitor(null);
    monitor.setSelectedKey(null);
    setSelectedSubmission(null);
    changeAdmin.setSelectedChange(null);
    // 三个列表互相影响（上架会新增通道、应用变更会改通道），切过来时重取，角标随之更新
    if (tab === 'submissions') fetchSubmissions();
    else if (tab === 'monitors') monitor.refreshList();
    else changeAdmin.fetchList();
  };

  return (
    <>
      <Helmet>
        <title>{`${t('admin.meta.title')} | RelayPulse`}</title>
        <meta name="robots" content="noindex,nofollow" />
      </Helmet>

      <main className="min-h-screen bg-page py-8 px-4">
        <div className="max-w-5xl mx-auto space-y-6">
          {!isAuthenticated ? (
            <AdminAuth
              token={token}
              setToken={setToken}
              onSubmit={() => { /* auth is automatic on token set */ }}
            />
          ) : (
            <>
              {/* 顶栏 */}
              <header className="flex items-center justify-between">
                <h1 className="text-2xl font-bold text-primary">{t('admin.title')}</h1>
                <button
                  onClick={logout}
                  className="px-3 py-1.5 text-sm rounded-lg border border-default text-secondary hover:text-primary transition"
                >
                  {t('admin.logout')}
                </button>
              </header>

              {/* Tab 导航 */}
              <nav className="flex gap-1 border-b border-default">
                <TabButton
                  active={activeTab === 'submissions'}
                  onClick={() => handleTabChange('submissions')}
                  label={t('admin.tabs.submissions')}
                  pendingCount={pendingSubmissions}
                />
                <TabButton
                  active={activeTab === 'monitors'}
                  onClick={() => handleTabChange('monitors')}
                  label={t('admin.tabs.monitors')}
                />
                <TabButton
                  active={activeTab === 'changes'}
                  onClick={() => handleTabChange('changes')}
                  label={t('admin.tabs.changes')}
                  pendingCount={pendingChanges}
                />
              </nav>

              {/* 错误提示 */}
              {(submissionError || monitor.error || changeAdmin.error) && (
                <div className="p-4 bg-danger/10 border border-danger/20 rounded-lg">
                  <p className="text-danger font-medium">{submissionError || monitor.error || changeAdmin.error}</p>
                </div>
              )}

              {/* 申请管理 Tab */}
              {activeTab === 'submissions' && (
                detailLoadingId && !selectedSubmission ? (
                  <DetailLoading />
                ) : selectedSubmission ? (
                  <SubmissionDetail
                    submission={selectedSubmission}
                    apiKey={selectedApiKey}
                    showApiKey={showApiKey}
                    setShowApiKey={setShowApiKey}
                    onSave={(updates) => updateSubmission(selectedSubmission.public_id, updates)}
                    onTest={() => testSubmission(selectedSubmission.public_id)}
                    fetchTemplates={fetchTemplates}
                    onReject={(note) => rejectSubmission(selectedSubmission.public_id, note)}
                    onDelete={() => deleteSubmission(selectedSubmission.public_id)}
                    onPublish={(board) => publishSubmission(selectedSubmission.public_id, board)}
                    suggestedChannel={suggestedChannel}
                    onBack={() => { cancelDetail(); setSelectedSubmission(null); }}
                  />
                ) : (
                  <SubmissionList
                    submissions={submissions}
                    total={total}
                    statusFilter={statusFilter}
                    setStatusFilter={setStatusFilter}
                    page={page}
                    setPage={setPage}
                    searchQuery={searchQuery}
                    setSearchQuery={setSearchQuery}
                    onSelect={(sub) => { setPendingOpenId(''); fetchDetail(sub.public_id); }}
                    isLoading={isLoading}
                  />
                )
              )}

              {/* 通道管理 Tab */}
              {activeTab === 'monitors' && (
                showCreateForm ? (
                  <MonitorForm
                    fetchTemplates={monitor.fetchTemplates}
                    onSave={async (file) => {
                      await monitor.createMonitor(file);
                      setShowCreateForm(false);
                    }}
                    onCancel={() => setShowCreateForm(false)}
                  />
                ) : monitor.detailLoadingId && !monitor.selectedMonitor ? (
                  <DetailLoading />
                ) : monitor.selectedMonitor && monitor.selectedKey ? (
                  <MonitorDetail
                    fetchTemplates={monitor.fetchTemplates}
                    monitorFile={monitor.selectedMonitor}
                    monitorKey={monitor.selectedKey}
                    runtime={monitor.selectedRuntime}
                    onBack={() => {
                      monitor.cancelDetail();
                      monitor.setSelectedMonitor(null);
                      monitor.setSelectedKey(null);
                    }}
                    onSave={async (file, revision) => {
                      await monitor.updateMonitor(monitor.selectedKey!, file, revision);
                    }}
                    onDelete={() => {
                      if (monitor.selectedKey) {
                        monitor.deleteMonitor(monitor.selectedKey);
                      }
                    }}
                    onToggle={(req) => {
                      if (monitor.selectedKey) {
                        monitor.toggleMonitor(monitor.selectedKey, req);
                      }
                    }}
                    onProbe={async (overrides, targetModel) => {
                      if (monitor.selectedKey) {
                        return monitor.probeMonitor(monitor.selectedKey, overrides, targetModel);
                      }
                      return null;
                    }}
                    fetchLogs={monitor.fetchMonitorLogs}
                    probeTargets={monitor.probeTargets}
                    probingTargets={monitor.probingTargets}
                    probeResults={monitor.probeResults}
                    probeErrors={monitor.probeErrors}
                  />
                ) : (
                  <div className="space-y-4">
                    <div className="flex justify-end">
                      <button
                        onClick={() => setShowCreateForm(true)}
                        className="px-4 py-2 rounded-lg bg-accent/10 text-accent text-sm font-medium hover:bg-accent/20 transition"
                      >
                        {t('admin.monitors.create')}
                      </button>
                    </div>
                    <MonitorList
                      monitors={monitor.monitors}
                      total={monitor.total}
                      isLoading={monitor.isLoading}
                      loadFailed={monitor.listFailed}
                      boardFilter={monitor.boardFilter}
                      setBoardFilter={monitor.setBoardFilter}
                      statusFilter={monitor.statusFilter}
                      setStatusFilter={monitor.setStatusFilter}
                      healthFilter={monitor.healthFilter}
                      setHealthFilter={monitor.setHealthFilter}
                      expiryFilter={monitor.expiryFilter}
                      setExpiryFilter={monitor.setExpiryFilter}
                      searchQuery={monitor.searchQuery}
                      setSearchQuery={monitor.setSearchQuery}
                      onSelect={(key) => { setPendingOpenId(''); monitor.fetchDetail(key); }}
                      onRefresh={monitor.refreshList}
                    />
                  </div>
                )
              )}
              {/* 变更请求 Tab */}
              {activeTab === 'changes' && (
                <ChangeRequestList
                  changes={changeAdmin.changes}
                  total={changeAdmin.total}
                  page={changeAdmin.page}
                  setPage={(p) => { selectChange(null); changeAdmin.setPage(p); }}
                  expandedId={openChangeId}
                  setExpandedId={selectChange}
                  missingId={changeAdmin.hasLoaded && !changeAdmin.isLoading && !openChangeId ? pendingOpenId : ''}
                  isLoading={changeAdmin.isLoading}
                  statusFilter={changeAdmin.statusFilter}
                  setStatusFilter={(f) => { selectChange(null); changeAdmin.setStatusFilter(f); }}
                  onUpdate={(id, updates) => changeAdmin.updateChange(id, updates)}
                  onApprove={(id) => { selectChange(id); changeAdmin.approveChange(id); }}
                  onReject={(id, note) => { selectChange(id); changeAdmin.rejectChange(id, note); }}
                  onApply={(id) => { selectChange(id); changeAdmin.applyChange(id); }}
                  onDelete={(id) => { selectChange(id); changeAdmin.deleteChange(id); }}
                  pendingActions={changeAdmin.pendingActions}
                  error={changeAdmin.error}
                  featureDisabled={changeAdmin.featureDisabled}
                />
              )}
            </>
          )}
        </div>
      </main>
    </>
  );
}

function DetailLoading() {
  const { t } = useTranslation();
  return (
    <div className="flex items-center justify-center py-16 text-muted">
      <Loader2 size={20} className="animate-spin mr-2" />
      {t('admin.table.loading')}
    </div>
  );
}

function TabButton({ active, onClick, label, pendingCount }: {
  active: boolean;
  onClick: () => void;
  label: string;
  /** 待处理条数；null 表示取不到，不显示角标 */
  pendingCount?: number | null;
}) {
  const { t } = useTranslation();
  return (
    <button
      onClick={onClick}
      className={`px-4 py-2.5 text-sm font-medium transition border-b-2 -mb-px ${
        active
          ? 'border-accent text-accent'
          : 'border-transparent text-muted hover:text-secondary'
      }`}
    >
      {label}
      {!!pendingCount && (
        <span
          title={t('admin.tabs.pendingCount', { count: pendingCount })}
          className="ml-1.5 px-1.5 py-0.5 rounded-full text-xs bg-warning/20 text-warning"
        >
          {pendingCount}
        </span>
      )}
    </button>
  );
}
