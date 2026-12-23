import { useState, useEffect, memo } from "react"
import { ImageIcon, Loader2 } from "lucide-react"
import { fetchThumbnail } from "@/api/endpoints"
import { useIntersectionObserver } from "@/hooks/useIntersectionObserver"

interface LazyThumbnailProps {
  path: string
  fileName: string
  /** Icon shown while loading. */
  loadingIcon?: "image" | "spinner"
  /**
   * Reports whether the thumbnail could be resolved. Called once per path
   * after the fetch settles: `true` on success, `false` on failure. Parents
   * use it to drop tiles whose thumbnail can never be shown (deleted file
   * without a cached thumbnail).
   */
  onResolution?: (path: string, ok: boolean) => void
}

/**
 * Lazily fetches and renders a thumbnail via the JSON thumbnail API.
 * Shared by SmartSearchTile, ChatPanel thumbnails and the People grid.
 *
 * The fetch starts only when the tile approaches the viewport: a People page
 * can hold hundreds of tiles, and fetching every thumbnail at once swamped the
 * API (and each request validates the session).
 */
export const LazyThumbnail = memo(function LazyThumbnail({
  path,
  fileName,
  loadingIcon = "image",
  onResolution,
}: LazyThumbnailProps) {
  const [src, setSrc] = useState<string | null>(null)
  const [visible, setVisible] = useState(false)

  const sentinelRef = useIntersectionObserver({
    // One-shot: stop observing once the first intersection has been seen.
    enabled: !visible && typeof IntersectionObserver !== "undefined",
    rootMargin: "200px",
    onIntersect: () => setVisible(true),
  })

  // Older browsers (and jsdom in tests) lack IntersectionObserver.
  useEffect(() => {
    if (typeof IntersectionObserver === "undefined") {
      setVisible(true)
    }
  }, [])

  useEffect(() => {
    if (!visible) return
    let cancelled = false
    fetchThumbnail(path)
      .then((res) => {
        if (cancelled) return
        setSrc(res.thumbnail)
        onResolution?.(path, true)
      })
      .catch(() => {
        // leave blank on error
        if (!cancelled) onResolution?.(path, false)
      })
    return () => { cancelled = true }
  }, [visible, path, onResolution])

  return (
    <div ref={sentinelRef} className="w-full h-full">
      {src ? (
        <img
          src={src}
          alt={fileName}
          className="w-full h-full object-cover"
        />
      ) : (
        <div className="w-full h-full flex items-center justify-center bg-muted">
          {loadingIcon === "spinner" ? (
            <Loader2 className="h-3.5 w-3.5 animate-spin text-muted-foreground" />
          ) : (
            <ImageIcon className="h-8 w-8 text-muted-foreground" />
          )}
        </div>
      )}
    </div>
  )
})
