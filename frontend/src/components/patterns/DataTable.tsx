import {
  flexRender,
  getCoreRowModel,
  getPaginationRowModel,
  getSortedRowModel,
  useReactTable,
  type ColumnDef,
  type Row,
  type RowData,
  type SortingState,
} from '@tanstack/react-table';
import { ArrowDown, ArrowUp, ArrowUpDown, ChevronLeft, ChevronRight } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { cn } from '@/lib/utils';
import { EmptyState } from './EmptyState';
import { ErrorState } from './ErrorState';

declare module '@tanstack/react-table' {
  // eslint-disable-next-line @typescript-eslint/no-unused-vars
  interface ColumnMeta<TData extends RowData, TValue> {
    /** Right-align (amounts, counts). */
    align?: 'right';
    /** Leave out of the mobile card (e.g. a column the card title already shows). */
    hideOnMobile?: boolean;
    /** Use as the mobile card's title row. */
    primary?: boolean;
  }
}

/**
 * Server-side paging: the table shows `page` and asks for others through
 * onPageChange. Give pageCount when the total is known, or hasNext for
 * cursor-paged APIs.
 */
export interface ServerPagination {
  page: number; // 1-based
  pageCount?: number;
  hasNext?: boolean;
  onPageChange: (page: number) => void;
  total?: number;
}

interface DataTableProps<T> {
  columns: ColumnDef<T, any>[]; // eslint-disable-line @typescript-eslint/no-explicit-any
  data: T[] | undefined;
  loading?: boolean;
  error?: unknown;
  onRetry?: () => void;
  onRowClick?: (row: T) => void;
  /** Rows that open something; others are not clickable. Defaults to all rows when onRowClick is set. */
  isRowClickable?: (row: T) => boolean;
  getRowId?: (row: T, index: number) => string;
  empty?: { title: string; description?: ReactNode; action?: ReactNode };
  /** Omit for client-side paging of `data`. */
  pagination?: ServerPagination;
  pageSize?: number;
  /** Replaces the automatic card layout below `md`. */
  renderMobileCard?: (row: T) => ReactNode;
  className?: string;
}

const SKELETON_ROWS = 6;

export function DataTable<T>({
  columns,
  data,
  loading,
  error,
  onRetry,
  onRowClick,
  isRowClickable,
  getRowId,
  empty = { title: 'Nothing here yet' },
  pagination,
  pageSize = 20,
  renderMobileCard,
  className,
}: DataTableProps<T>) {
  const [sorting, setSorting] = useState<SortingState>([]);
  // TanStack Table returns new functions each render; React Compiler skips this component, which is fine.
  // eslint-disable-next-line react-hooks/incompatible-library
  const table = useReactTable({
    data: data ?? [],
    columns,
    state: { sorting },
    onSortingChange: setSorting,
    getRowId,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
    ...(pagination ? { manualPagination: true, pageCount: pagination.pageCount ?? -1 } : { getPaginationRowModel: getPaginationRowModel() }),
    initialState: { pagination: { pageSize } },
  });

  const rows = table.getRowModel().rows;
  const canClick = (row: Row<T>) => Boolean(onRowClick) && (isRowClickable?.(row.original) ?? true);
  const activate = (row: Row<T>) => onRowClick?.(row.original);
  const onKey = (e: React.KeyboardEvent, row: Row<T>) => {
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      activate(row);
    }
  };

  let body: ReactNode;
  if (error) {
    body = <ErrorState error={error} onRetry={onRetry} />;
  } else if (!loading && rows.length === 0) {
    body = <EmptyState {...empty} />;
  }

  return (
    <div className={cn('overflow-hidden rounded-xl border bg-card text-card-foreground shadow-xs', className)}>
      {body ?? (
        <>
          {/* md and up: table */}
          <div className="hidden md:block">
            <Table>
              <TableHeader className="bg-muted/50">
                {table.getHeaderGroups().map((hg) => (
                  <TableRow key={hg.id} className="hover:bg-transparent">
                    {hg.headers.map((h) => {
                      const sortable = h.column.getCanSort() && !pagination;
                      const dir = h.column.getIsSorted();
                      const SortIcon = dir === 'asc' ? ArrowUp : dir === 'desc' ? ArrowDown : ArrowUpDown;
                      return (
                        <TableHead
                          key={h.id}
                          aria-sort={dir === 'asc' ? 'ascending' : dir === 'desc' ? 'descending' : undefined}
                          className={cn('h-10 px-4 text-xs font-medium text-muted-foreground', h.column.columnDef.meta?.align === 'right' && 'text-right')}
                        >
                          {h.isPlaceholder ? null : sortable ? (
                            <button
                              type="button"
                              onClick={h.column.getToggleSortingHandler()}
                              className="-mx-1 inline-flex items-center gap-1 rounded px-1 hover:text-foreground"
                            >
                              {flexRender(h.column.columnDef.header, h.getContext())}
                              <SortIcon className={cn('size-3', !dir && 'opacity-40')} aria-hidden />
                            </button>
                          ) : (
                            flexRender(h.column.columnDef.header, h.getContext())
                          )}
                        </TableHead>
                      );
                    })}
                  </TableRow>
                ))}
              </TableHeader>
              <TableBody>
                {loading
                  ? Array.from({ length: SKELETON_ROWS }, (_, i) => (
                      <TableRow key={i} className="hover:bg-transparent">
                        {columns.map((_, j) => (
                          <TableCell key={j} className="px-4 py-3">
                            <Skeleton className="h-4 w-full max-w-32" />
                          </TableCell>
                        ))}
                      </TableRow>
                    ))
                  : rows.map((row) => (
                      <TableRow
                        key={row.id}
                        onClick={canClick(row) ? () => activate(row) : undefined}
                        onKeyDown={canClick(row) ? (e) => onKey(e, row) : undefined}
                        tabIndex={canClick(row) ? 0 : undefined}
                        className={cn(canClick(row) && 'cursor-pointer focus-visible:bg-muted/50 focus-visible:outline-none')}
                      >
                        {row.getVisibleCells().map((cell) => (
                          <TableCell
                            key={cell.id}
                            className={cn('px-4 py-3', cell.column.columnDef.meta?.align === 'right' && 'text-right')}
                          >
                            {flexRender(cell.column.columnDef.cell, cell.getContext())}
                          </TableCell>
                        ))}
                      </TableRow>
                    ))}
              </TableBody>
            </Table>
          </div>

          {/* below md: cards */}
          <ul className="divide-y md:hidden">
            {loading
              ? Array.from({ length: SKELETON_ROWS }, (_, i) => (
                  <li key={i} className="space-y-2 p-4">
                    <Skeleton className="h-4 w-2/3" />
                    <Skeleton className="h-3 w-1/2" />
                  </li>
                ))
              : rows.map((row) => (
                  <li
                    key={row.id}
                    onClick={canClick(row) ? () => activate(row) : undefined}
                    onKeyDown={canClick(row) ? (e) => onKey(e, row) : undefined}
                    tabIndex={canClick(row) ? 0 : undefined}
                    className={cn('p-4', canClick(row) && 'cursor-pointer active:bg-muted/50')}
                  >
                    {renderMobileCard ? renderMobileCard(row.original) : <AutoCard row={row} />}
                  </li>
                ))}
          </ul>
        </>
      )}

      {!error && <Pager table={table} pagination={pagination} hidden={loading || rows.length === 0} />}
    </div>
  );
}

/** Mobile card built from the columns: the `primary` column on top, the rest as label/value pairs. */
function AutoCard<T>({ row }: { row: Row<T> }) {
  const cells = row.getVisibleCells().filter((c) => !c.column.columnDef.meta?.hideOnMobile);
  const primary = cells.find((c) => c.column.columnDef.meta?.primary) ?? cells[0];
  const rest = cells.filter((c) => c !== primary);
  return (
    <div className="space-y-2">
      {primary && <div className="font-medium">{flexRender(primary.column.columnDef.cell, primary.getContext())}</div>}
      <dl className="grid grid-cols-2 gap-x-4 gap-y-1.5 text-sm">
        {rest.map((c) => {
          const header = c.column.columnDef.header;
          return (
            <div key={c.id} className="min-w-0">
              <dt className="text-xs text-muted-foreground">{typeof header === 'string' ? header : c.column.id}</dt>
              <dd className="truncate">{flexRender(c.column.columnDef.cell, c.getContext())}</dd>
            </div>
          );
        })}
      </dl>
    </div>
  );
}

function Pager<T>({ table, pagination, hidden }: { table: ReturnType<typeof useReactTable<T>>; pagination?: ServerPagination; hidden?: boolean }) {
  const page = pagination ? pagination.page : table.getState().pagination.pageIndex + 1;
  const pageCount = pagination ? pagination.pageCount : Math.max(1, table.getPageCount());
  const hasNext = pageCount !== undefined ? page < pageCount : Boolean(pagination?.hasNext);
  if (hidden || (page <= 1 && !hasNext)) return null;

  const go = (p: number) => (pagination ? pagination.onPageChange(p) : table.setPageIndex(p - 1));
  return (
    <div className="flex items-center justify-between gap-2 border-t px-4 py-2.5 text-sm text-muted-foreground">
      <span>
        Page {page}
        {pageCount !== undefined && ` of ${pageCount}`}
        {pagination?.total !== undefined && <span className="hidden sm:inline"> · {pagination.total.toLocaleString()} results</span>}
      </span>
      <div className="flex gap-1">
        <Button variant="outline" size="icon-sm" onClick={() => go(page - 1)} disabled={page <= 1} aria-label="Previous page">
          <ChevronLeft />
        </Button>
        <Button variant="outline" size="icon-sm" onClick={() => go(page + 1)} disabled={!hasNext} aria-label="Next page">
          <ChevronRight />
        </Button>
      </div>
    </div>
  );
}
