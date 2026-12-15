import type { ReactNode, RefObject } from "react"
import type { LucideIcon } from "lucide-react"
import { Skeleton } from "./skeleton"
import { ErrorBanner } from "./error-banner"
import { EmptyState } from "@/components/EmptyState"
import { PaginationFooter } from "./pagination-footer"

export interface CollectionEmptyConfig {
  /** Icon shown above the title. Defaults to ImageOff. */
  icon?: LucideIcon
  /** Title text. Defaults to the `emptyState.title` translation key. */
  title?: string
  /** Description text. Defaults to the `emptyState.description` translation key. */
  description?: string
  /** Optional hint text shown below the description. */
  hint?: string
  /** When true, renders the dashed-border "boxed" empty state. */
  bordered?: boolean
}

export interface CollectionStateProps {
  /** Whether the first page has finished loading (false → skeletons). */
  initialized: boolean
  /** Whether a request is currently in flight (page loads + more loads). */
  isLoading: boolean
  /** Error message for the failed load, or null/undefined when healthy. */
  error?: string | null
  /** Whether the loaded collection holds no items. */
  isEmpty: boolean
  /** Number of skeleton placeholders rendered during the initial load. */
  skeletonCount?: number
  /** Class for each skeleton placeholder (default: `h-40 w-full rounded-lg`). */
  skeletonClassName?: string
  /** Empty-state configuration; omit to render no empty state. */
  empty?: CollectionEmptyConfig
  /** Ref for the infinite-scroll sentinel, mounted after the content. */
  sentinelRef?: RefObject<HTMLDivElement | null>
  /** Whether more items are available (pagination footer). */
  hasMore?: boolean
  /** Total count of loaded items (pagination footer). */
  totalCount?: number
  /** Custom footer loading text (overrides translation). */
  loadingText?: string
  /** Custom footer "all loaded" text (overrides translation). */
  allLoadedText?: string
  /** Extra classes for the wrapper element. */
  className?: string
  /** The collection content (grid, list, …). */
  children?: ReactNode
}

/**
 * Shared composition primitive for collection screens: renders, in order,
 * the initial-load skeletons, the error banner, the empty state, the content
 * children, the infinite-scroll sentinel and the pagination footer, so
 * loading, failure, empty and end-of-list treatment is identical wherever a
 * paginated collection is shown (design-system.list-state-* requirements).
 *
 * Exactly one of the states owns the screen at a time:
 * - not initialized → skeletons only
 * - empty (initialized, no items) → empty state only
 * - otherwise → content + sentinel + pagination footer
 * The error banner renders independently above the active state.
 */
export function CollectionState({
  initialized,
  isLoading,
  error,
  isEmpty,
  skeletonCount = 3,
  skeletonClassName = "h-40 w-full rounded-lg",
  empty,
  sentinelRef,
  hasMore = false,
  totalCount = 0,
  loadingText,
  allLoadedText,
  className,
  children,
}: CollectionStateProps) {
  return (
    <div className={className}>
      {error && <ErrorBanner message={error} />}

      {!initialized ? (
        <div className="space-y-3">
          {Array.from({ length: skeletonCount }).map((_, i) => (
            <Skeleton key={i} className={skeletonClassName} />
          ))}
        </div>
      ) : isEmpty && empty ? (
        <EmptyState
          icon={empty.icon}
          title={empty.title}
          description={empty.description}
          hint={empty.hint}
          bordered={empty.bordered}
        />
      ) : (
        <>
          {children}
          <div ref={sentinelRef} className="h-4" />
          <PaginationFooter
            isLoading={isLoading}
            hasMore={hasMore}
            totalCount={totalCount}
            loadingText={loadingText}
            allLoadedText={allLoadedText}
          />
        </>
      )}
    </div>
  )
}