import { useCallback, useState } from "react"
import { fetchThumbnail } from "@/api/endpoints"

export interface ChatImagePreview {
  /** The previewed search result, or null when the original image is shown. */
  preview: { path: string; fallbackUrl?: string } | null
  /** True while a chat search result (not the host image) is on the stage. */
  isPreviewing: boolean
  /** Path of the previewed image, or null when none. */
  previewedPath: string | null
  /** Fallback thumbnail URL once the full-size preview failed to load. */
  previewFallbackUrl: string | null
  /** Show a chat search result on the image stage. */
  handlePreviewImage: (path: string) => void
  /** Return to the host image. */
  handleReturnToOriginal: () => void
  /** Full-size preview failed; keep the cached thumbnail if one exists. */
  handlePreviewImageError: () => void
  /** Discard the preview (per-image reset and close). */
  resetPreview: () => void
}

/**
 * Chat search result preview for the lightbox image stage. Local to a lightbox
 * session: discarded on host image change or close. The preview keeps its cached
 * thumbnail once the full-size image fails to load (for example a stale search
 * result whose file was deleted while its thumbnail remained).
 */
export function useChatImagePreview(
  imagePath: string | null,
  onClosePanel?: () => void,
): ChatImagePreview {
  const [preview, setPreview] = useState<{ path: string; fallbackUrl?: string } | null>(null)
  const previewedPath = preview?.path ?? null
  const previewFallbackUrl = preview?.fallbackUrl ?? null
  const isPreviewing = previewedPath !== null && previewedPath !== imagePath

  const handlePreviewImage = useCallback(
    (path: string) => {
      // Activating the original image's own thumbnail is a no-op.
      if (path === imagePath) return
      setPreview({ path })
      // Collapse the mobile detail sheet so the result is visible.
      onClosePanel?.()
    },
    [imagePath, onClosePanel],
  )

  const handleReturnToOriginal = useCallback(() => {
    setPreview(null)
  }, [])

  // The full-size image may be gone while the thumbnail cache still holds a
  // copy (stale search result). Keep the preview open with the cached thumbnail
  // and only discard it when no thumbnail can be shown either.
  const handlePreviewImageError = useCallback(() => {
    if (!preview || preview.path === imagePath) return
    const failedPath = preview.path
    if (preview.fallbackUrl) {
      setPreview(null)
      return
    }
    void fetchThumbnail(failedPath)
      .then((response) => {
        if (!response.thumbnail) throw new Error("No cached thumbnail available")
        setPreview((current) =>
          current && current.path === failedPath && !current.fallbackUrl
            ? { ...current, fallbackUrl: response.thumbnail }
            : current,
        )
      })
      .catch(() => {
        setPreview((current) =>
          current && current.path === failedPath && !current.fallbackUrl ? null : current,
        )
      })
  }, [imagePath, preview])

  const resetPreview = useCallback(() => {
    setPreview(null)
  }, [])

  return {
    preview,
    isPreviewing,
    previewedPath,
    previewFallbackUrl,
    handlePreviewImage,
    handleReturnToOriginal,
    handlePreviewImageError,
    resetPreview,
  }
}