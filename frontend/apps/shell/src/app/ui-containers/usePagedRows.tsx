import { useEffect, useState, type ReactNode } from "react";

import { DataTablePagination } from "@moh-sso/ui";

export const PAGED_ROWS_PAGE_SIZES = [10, 20, 50, 100];

type UsePagedRowsOptions = {
  /** Page sizes offered; the first is the starting size. */
  pageSizes?: number[];
  /** Back to page 1 whenever this changes, such as a search or filter value. */
  resetKey?: unknown;
};

/**
 * Shell copy of usePagedRows from @moh-sso/ui: the shell builds against the
 * pinned ui release, which does not have it yet. Switch to the ui export once
 * production pins a release that does.
 *
 * Pages a list that is already in memory. Returns the rows for the current
 * page and the pagination bar, which is null while everything fits on one page.
 *
 *   const { pageRows, pagination } = usePagedRows(filtered, { resetKey: search });
 *   <DataTable rows={pageRows} …/>
 *   {pagination}
 */
export function usePagedRows<T>(
  rows: readonly T[],
  { pageSizes = PAGED_ROWS_PAGE_SIZES, resetKey }: UsePagedRowsOptions = {},
): { pageRows: T[]; pagination: ReactNode } {
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(pageSizes[0]);

  useEffect(() => {
    setPage(1);
  }, [resetKey]);

  const pageCount = Math.max(1, Math.ceil(rows.length / pageSize));
  const currentPage = Math.min(page, pageCount);
  const pageRows = rows.slice((currentPage - 1) * pageSize, currentPage * pageSize);

  const pagination =
    rows.length > pageSizes[0] ? (
      <DataTablePagination
        page={currentPage}
        pageSize={pageSize}
        pageSizes={pageSizes}
        totalItems={rows.length}
        onChange={({ page: nextPage, pageSize: nextSize }) => {
          setPage(nextSize === pageSize ? nextPage : 1);
          setPageSize(nextSize);
        }}
      />
    ) : null;

  return { pageRows, pagination };
}
