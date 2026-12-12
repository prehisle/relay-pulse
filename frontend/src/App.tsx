import { useState, useCallback, useMemo } from 'react';
import { useDrawingColumnPreference } from './hooks/useDrawingColumnPreference';
import { useLocation } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { Helmet } from 'react-helmet-async';
import { Header } from './components/Header';
import { Controls } from './components/Controls';
import { StatusTable } from './components/StatusTable';
import {
  ScreenshotHeader,
  ColdBoardNotice,
  ErrorPlaceholder,
  LoadingPlaceholder,
  NoDataPlaceholder,
  StatusCardGrid,
} from './components/home';
import { Tooltip } from './components/Tooltip';
import { Footer } from './components/Footer';
import { EmptyFavorites } from './components/EmptyFavorites';
import { AnnouncementsBanner } from './components/AnnouncementsBanner';
import { useMonitorData } from './hooks/useMonitorData';
import { useSeoMeta } from './hooks/useSeoMeta';
import { useUrlState } from './hooks/useUrlState';
import { useFavorites } from './hooks/useFavorites';
import { useAnnouncements } from './hooks/useAnnouncements';
import { useRpdiagScores } from './hooks/useRpdiagScores';
import { useScreenshotMode } from './hooks/useScreenshotMode';
import { useFilterOptions } from './hooks/useFilterOptions';
import { useEffectiveFavorites } from './hooks/useEffectiveFavorites';
import { useFilteredData } from './hooks/useFilteredData';
import { useTimeAlign } from './hooks/useTimeAlign';
import { useAutoRefreshPreference, useRefreshCooldown } from './hooks/useRefreshControl';
import { useBlockTooltip } from './hooks/useBlockTooltip';
import { useBreakpointMatch } from './hooks/useBreakpoint';
import { useUrlStateReconcile } from './hooks/useUrlStateReconcile';
import { useHomeAnalytics } from './hooks/useHomeAnalytics';

function App() {
  const { t, i18n } = useTranslation();
  const location = useLocation();
  const seo = useSeoMeta({ pathname: location.pathname, language: i18n.language });

  const { isScreenshotMode, screenshotTimestamp, screenshotTitle } = useScreenshotMode(location.search);

  // 使用 URL 状态同步 Hook，支持收藏和分享
  const [urlState, urlActions] = useUrlState();
  const {
    timeRange,
    timeFilter,      // 每日时段过滤
    board,           // 板块：hot/secondary/cold/all
    filterProvider,
    filterService,
    filterChannel,
    filterCategory,
    filterVendor,
    filterModel,
    showFavoritesOnly,  // 仅显示收藏
    viewMode,
    sortConfig,
    isInitialSort,  // 是否为初始排序状态（用于赞助商置顶）
  } = urlState;

  // 移动端筛选抽屉状态（移到 App 层级，Header 和 Controls 共用）
  const [showFilterDrawer, setShowFilterDrawer] = useState(false);
  const {
    setTimeRange,
    setTimeFilter,   // 每日时段过滤
    setBoard,        // 切换板块
    setFilterProvider,
    setFilterService,
    setFilterChannel,
    setFilterCategory,
    setFilterVendor,
    setFilterModel,
    setViewMode,
    setSortConfig,
    clearPriceRatioSort,
    clearQualityScoreSort,
    clearModelVendorSort,
    enterFavoritesMode,  // 进入收藏模式（保存快照）
    exitFavoritesMode,   // 退出收藏模式（恢复快照）
  } = urlActions;

  // 收藏管理 Hook
  const { favorites, isFavorite, toggleFavorite, cleanupMissingFavorites, count: favoritesCount } = useFavorites();

  // 公告通知 Hook（截图模式下禁用，避免不必要的网络请求）
  const {
    data: announcementsData,
    loading: announcementsLoading,
    shouldShowBanner: shouldShowAnnouncementsBanner,
    dismiss: dismissAnnouncements,
  } = useAnnouncements(!isScreenshotMode);

  // 时间对齐模式（localStorage 持久化，不影响分享链接）
  const [timeAlign, setTimeAlign] = useTimeAlign();

  // 平板及以下（tablet 断点 = max-width:1023px）
  const isMobile = useBreakpointMatch('tablet');

  // 移动端强制使用 table 视图，截图模式也强制 table
  const effectiveViewMode = isScreenshotMode ? 'table' : (isMobile ? 'table' : viewMode);

  // 热力图色块的全局 Tooltip
  const { tooltip, handleBlockHover, handleBlockLeave } = useBlockTooltip();

  // 自动刷新开关（持久化到 localStorage，默认开启）——必须在 useMonitorData 之前
  const { autoRefresh, handleToggleAutoRefresh } = useAutoRefreshPreference();

  const { scores: rpdiagScores, loaded: rpdiagScoresLoaded } = useRpdiagScores();

  const { loading, error, data, rawData, stats, providers, slowLatencyMs, enableAnnotations, boardsEnabled, boardsEnabledLoaded, boardCounts, allMonitorIds, allMonitorIdsSupported, hidePriceColumn, hideCategoryFilter, effectiveFilterCategory, hideVendorFilter, effectiveFilterVendor, rpdiagEnabled, hideDrawingColumn, headerAd, refetch } = useMonitorData({
    timeRange,
    timeAlign,
    timeFilter,
    board,
    filterService,
    filterProvider,
    filterChannel,
    filterCategory,
    filterVendor,
    filterModel,
    sortConfig,
    isInitialSort,
    // 冷板数据不更新，禁用自动刷新以节省资源
    autoRefresh: autoRefresh && board !== 'cold',
    rpdiagScores,
    rpdiagScoresLoaded,
  });
  // 画作列：rpdiag 启用且站点没关时才有这一列，访客可再自行关掉
  const { showDrawings, toggleDrawings } = useDrawingColumnPreference();
  const drawingColumnAvailable = rpdiagEnabled && !hideDrawingColumn;

  // 手动刷新 + 冷却提示——需要 useMonitorData 的 refetch
  const { refreshCooldown, handleRefresh } = useRefreshCooldown(refetch);

  // 基于未筛选数据门控厂商筛选器和服务列说明。
  const hasVendorData = useMemo(() => rawData.some(item => !!item.modelVendors?.length), [rawData]);

  // 运行时开关 ↔ URL 状态归一（隐藏列的残留排序、板块归一）
  useUrlStateReconcile({
    hidePriceColumn,
    rpdiagEnabled,
    boardsEnabledLoaded,
    boardsEnabled,
    board,
    setBoard,
    clearPriceRatioSort,
    clearQualityScoreSort,
    clearModelVendorSort,
  });

  // 有效收藏计数（含无效收藏的静默清理）
  const effectiveFavoritesCount = useEffectiveFavorites({
    loading,
    error,
    favorites,
    favoritesCount,
    allMonitorIds,
    allMonitorIdsSupported,
    cleanupMissingFavorites,
  });

  // 统计激活的筛选器数量（用于移动端 Header 显示）
  const activeFiltersCount = [
    showFavoritesOnly,
    effectiveFilterCategory.length > 0,
    providers.length > 0 && filterProvider.length > 0,
    filterService.length > 0,
    filterChannel.length > 0,
    effectiveFilterVendor.length > 0,
    filterModel.length > 0,
  ].filter(Boolean).length;

  // 数据筛选链：收藏筛选 → 全筛选器 → 状态统计
  const { optionsBaseData, filteredData, effectiveStats } = useFilteredData({
    data,
    rawData,
    showFavoritesOnly,
    favorites,
    filterProvider,
    filterService,
    filterChannel,
    effectiveFilterCategory,
    filterVendor: effectiveFilterVendor,
    filterModel,
    stats,
  });

  // 六个筛选器的动态选项（联动筛选 + 保留已选项，逐项口径见 hook 内注释）
  const {
    effectiveProviders,
    effectiveServices,
    effectiveChannels,
    effectiveCategories,
    effectiveVendors,
    effectiveModels,
  } = useFilterOptions({
    optionsBaseData,
    filterProvider,
    filterService,
    filterChannel,
    effectiveFilterCategory,
    filterVendor: effectiveFilterVendor,
    filterModel,
    t,
  });

  // 收藏模式切换（使用事务性方法，保存/恢复筛选状态快照）
  const handleFavoritesModeChange = useCallback((enabled: boolean) => {
    if (enabled) {
      enterFavoritesMode();
    } else {
      exitFavoritesMode();
    }
  }, [enterFavoritesMode, exitFavoritesMode]);

  // 筛选/视图埋点（六条 effect 的顺序即上报顺序，见 hook 内注释）
  useHomeAnalytics({
    timeRange,
    filterProvider,
    filterService,
    filterChannel,
    filterVendor: effectiveFilterVendor,
    filterModel,
    effectiveFilterCategory,
    effectiveViewMode,
  });

  const handleSort = (key: string) => {
    let direction: 'asc' | 'desc' = 'desc';
    // 初始状态（置顶模式）下，首次点击任何排序都使用降序
    // 非初始状态下，点击同一字段切换升降序
    if (!isInitialSort && sortConfig.key === key && sortConfig.direction === 'desc') {
      direction = 'asc';
    }
    setSortConfig({ key, direction });
  };


  return (
    <>
      {/* 动态更新 HTML meta 标签（canonical/hreflang 由后端 SSR 注入，避免重复） */}
      <Helmet>
        <html lang={seo.htmlLang} />
        <title>{t('meta.title')}</title>
        <meta name="description" content={t('meta.description')} />
        {/* 截图模式禁用所有动画 */}
        {isScreenshotMode && (
          <style>{`
            *, *::before, *::after {
              animation: none !important;
              transition: none !important;
            }
          `}</style>
        )}
      </Helmet>

      <div
        className={isScreenshotMode
          ? "bg-page text-primary font-sans selection-accent overflow-x-hidden"
          : "min-h-screen bg-page text-primary font-sans selection-accent overflow-x-hidden"
        }
        data-ready={isScreenshotMode && !loading ? 'true' : undefined}
        data-error={isScreenshotMode && error ? error : undefined}
      >
        {/* 全局 Tooltip - 截图模式下隐藏 */}
        {!isScreenshotMode && (
          <Tooltip tooltip={tooltip} onClose={handleBlockLeave} slowLatencyMs={slowLatencyMs} timeRange={timeRange} />
        )}

        {/* 背景装饰 - 截图模式下隐藏 */}
        {!isScreenshotMode && (
          <div className="fixed top-0 left-0 w-full h-full overflow-hidden pointer-events-none z-0">
            <div className="absolute top-[-10%] right-[-10%] w-[600px] h-[600px] bg-accent/10 rounded-full blur-[120px]" />
            <div className="absolute bottom-[-10%] left-[-10%] w-[600px] h-[600px] bg-accent/10 rounded-full blur-[120px]" />
          </div>
        )}

        <div className={isScreenshotMode
          ? "relative z-10 w-[1200px] mx-auto px-4 py-4"
          : "relative z-10 max-w-[1536px] mx-auto px-4 py-4 sm:py-6 sm:px-6 lg:px-8"
        }>
          {/* 头部 - 截图模式下隐藏 */}
          {!isScreenshotMode && (
            <Header
              stats={effectiveStats}
              onFilterClick={() => setShowFilterDrawer(true)}
              onRefresh={handleRefresh}
              loading={loading}
              refreshCooldown={refreshCooldown}
              autoRefresh={autoRefresh}
              onToggleAutoRefresh={handleToggleAutoRefresh}
              activeFiltersCount={activeFiltersCount}
              headerAd={headerAd}
            />
          )}

          {/* 公告横幅 - 截图模式下隐藏 */}
          {!isScreenshotMode && (
            <AnnouncementsBanner
              className="mb-4"
              data={announcementsData}
              loading={announcementsLoading}
              shouldShowBanner={shouldShowAnnouncementsBanner}
              onDismiss={dismissAnnouncements}
            />
          )}

          {/* 控制栏 - 截图模式下隐藏 */}
          {!isScreenshotMode && (
            <Controls
              filterProvider={filterProvider}
              filterService={filterService}
              filterChannel={filterChannel}
              filterCategory={effectiveFilterCategory}
              filterVendor={effectiveFilterVendor}
              filterModel={filterModel}
              showFavoritesOnly={showFavoritesOnly}
              favorites={favorites}
              favoritesCount={effectiveFavoritesCount}
              timeRange={timeRange}
              timeAlign={timeAlign}
              timeFilter={timeFilter}
              board={board}
              boardsEnabled={boardsEnabled}
              boardCounts={boardCounts}
              viewMode={viewMode}
              loading={loading}
              channels={effectiveChannels}
              providers={effectiveProviders}
              effectiveServices={effectiveServices}
              effectiveCategories={effectiveCategories}
              effectiveVendors={effectiveVendors}
              effectiveModels={effectiveModels}
              showCategoryFilter={!hideCategoryFilter}
              showVendorFilter={!hideVendorFilter}
              isMobile={isMobile}
              showFilterDrawer={showFilterDrawer}
              onFilterDrawerClose={() => setShowFilterDrawer(false)}
              onProviderChange={setFilterProvider}
              onServiceChange={setFilterService}
              onChannelChange={setFilterChannel}
              onCategoryChange={setFilterCategory}
              onVendorChange={setFilterVendor}
              onModelChange={setFilterModel}
              onShowFavoritesOnlyChange={handleFavoritesModeChange}
              onTimeRangeChange={setTimeRange}
              onTimeAlignChange={setTimeAlign}
              onTimeFilterChange={setTimeFilter}
              onBoardChange={setBoard}
              onViewModeChange={setViewMode}
              showDrawings={showDrawings}
              onToggleDrawings={drawingColumnAvailable ? toggleDrawings : undefined}
              onRefresh={handleRefresh}
              refreshCooldown={refreshCooldown}
              autoRefresh={autoRefresh}
              onToggleAutoRefresh={handleToggleAutoRefresh}
            />
          )}

          {/* 截图模式标题栏 */}
          {isScreenshotMode && (
            <ScreenshotHeader
              title={screenshotTitle}
              timestamp={screenshotTimestamp}
              count={filteredData.length}
              timeRange={timeRange}
            />
          )}

          {/* 内容区域 */}
          {/* 冷板提示条 - 截图模式下隐藏 */}
          {!isScreenshotMode && boardsEnabled && board === 'cold' && <ColdBoardNotice />}
          {error ? (
            <ErrorPlaceholder message={error} />
          ) : loading && data.length === 0 ? (
            <LoadingPlaceholder />
          ) : data.length === 0 ? (
            <NoDataPlaceholder />
          ) : showFavoritesOnly && filteredData.length === 0 ? (
            // 开启收藏筛选但无收藏时显示空状态
            <EmptyFavorites onClearFilter={exitFavoritesMode} />
          ) : (
            <>
              {effectiveViewMode === 'table' && (
                <StatusTable
                  data={filteredData}
                  sortConfig={sortConfig}
                  isInitialSort={isInitialSort}
                  timeRange={timeRange}
                  slowLatencyMs={slowLatencyMs}
                  enableAnnotations={isScreenshotMode ? false : enableAnnotations}
                  showSponsor={!isScreenshotMode}
                  isFavorite={isFavorite}
                  onToggleFavorite={toggleFavorite}
                  onSort={handleSort}
                  onBlockHover={handleBlockHover}
                  onBlockLeave={handleBlockLeave}
                  onFilterProvider={(providerId) => setFilterProvider([providerId])}
                  rpdiagScores={rpdiagScores}
                  rpdiagScoresLoaded={rpdiagScoresLoaded}
                  rpdiagEnabled={rpdiagEnabled}
                  hidePriceColumn={hidePriceColumn}
                  hasVendorData={hasVendorData}
                  showDrawingColumn={drawingColumnAvailable && showDrawings && !isScreenshotMode}
                />
              )}

              {effectiveViewMode === 'grid' && (
                <StatusCardGrid
                  data={filteredData}
                  timeRange={timeRange}
                  slowLatencyMs={slowLatencyMs}
                  enableAnnotations={enableAnnotations}
                  isFavorite={isFavorite}
                  onToggleFavorite={toggleFavorite}
                  hidePriceColumn={hidePriceColumn}
                  onBlockHover={handleBlockHover}
                  onBlockLeave={handleBlockLeave}
                />
              )}
            </>
          )}

          {/* 免责声明 - 截图模式下隐藏 */}
          {!isScreenshotMode && <Footer rpdiagEnabled={rpdiagEnabled} />}
        </div>
      </div>
    </>
  );
}

export default App;
