import { Loader2 } from "lucide-react"
import { useTranslation } from "@/i18n"

export interface PaginationFooterProps {
  /** Whether currently loading more items */
  isLoading: boolean
  /** Whether there are more items to load */
  hasMore: boolean
  /** Total count of loaded items */
  totalCount: number
  /** Custom loading text (overrides translation) */
  loadingText?: string
  /** Custom "all loaded" text (overrides translation) */
  allLoadedText?: string
  /** Custom class for the loading row */
  loadingClassName?: string
  /** Custom class for the all-loaded row */
  allLoadedClassName?: string
}

/**
 * Footer for infinite-scroll / paginated lists.
 *
 * The footer renders the same fixed-height container (`min-h-12`) in every
 * non-empty list state — idle-with-more, loading, and all-loaded — and only
 * swaps the inner content. Because the container never unmounts between
 * those states, the page geometry stays constant across every page load and
 * the IntersectionObserver sentinel never moves when the loading indicator
 * appears or disappears.
 *
 * The previous version returned `null` while idle with more items, so the
 * footer height still toggled by its full height on every load; that shift
 * moved the sentinel and made the gallery jump/flicker during infinite
 * scroll. A truly empty, idle list (nothing loaded and nothing to load)
 * still renders nothing.
 */
export function PaginationFooter({
  isLoading,
  hasMore,
  totalCount,
  loadingText,
  allLoadedText,
  loadingClassName = "flex items-center gap-2 text-sm text-muted-foreground",
  allLoadedClassName = "text-center text-xs text-muted-foreground",
}: PaginationFooterProps) {
  const { t } = useTranslation()

  const showLoading = isLoading
  const showAllLoaded = !hasMore && totalCount > 0
  const hasItems = totalCount > 0 || hasMore

  if (!showLoading && !hasItems) {
    return null
  }

  return (
    <div className="min-h-12 flex items-center justify-center">
      {showLoading ? (
        <div className={loadingClassName}>
          <Loader2 className="h-4 w-4 animate-spin" />
          {loadingText || t("gallery.loadingMore")}
        </div>
      ) : showAllLoaded ? (
        <div className={allLoadedClassName}>
          {allLoadedText || t("gallery.allLoaded", { count: totalCount.toLocaleString() })}
        </div>
      ) : null}
    </div>
  )
}
