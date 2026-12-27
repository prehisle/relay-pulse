import { useTranslation } from 'react-i18next';

interface PaginationProps {
  total: number;
  page: number;
  pageSize: number;
  setPage: (page: number) => void;
  className?: string;
}

/** 后台列表共用的分页条；总数始终显示，超过一页才有翻页按钮。 */
export function Pagination({ total, page, pageSize, setPage, className = '' }: PaginationProps) {
  const { t } = useTranslation();
  const totalPages = Math.max(1, Math.ceil(total / pageSize));

  const buttonClass = `px-2.5 py-1 text-xs rounded border border-default text-secondary
                       hover:bg-elevated transition-colors
                       disabled:opacity-40 disabled:cursor-not-allowed`;
  return (
    <div className={`flex items-center justify-between ${className}`}>
      <span className="text-xs text-muted">
        {t('admin.pagination.total', { count: total })}
      </span>
      {totalPages > 1 && (
        <div className="flex items-center gap-1">
          <button
            onClick={() => setPage(Math.max(1, page - 1))}
            disabled={page <= 1}
            className={buttonClass}
          >
            {t('admin.pagination.prev')}
          </button>
          <span className="px-3 py-1 text-xs text-muted">
            {page} / {totalPages}
          </span>
          <button
            onClick={() => setPage(Math.min(totalPages, page + 1))}
            disabled={page >= totalPages}
            className={buttonClass}
          >
            {t('admin.pagination.next')}
          </button>
        </div>
      )}
    </div>
  );
}
