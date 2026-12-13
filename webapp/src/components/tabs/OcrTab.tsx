import { useEffect, useCallback, useState } from "react"
import { FileText } from "lucide-react"
import { useTranslation } from "@/i18n"
import type { OcrDocumentDTO } from "@/types"
import { UnifiedLightbox } from "@/components/gallery/UnifiedLightbox"
import { useOcrDocuments } from "@/hooks/useOcrDocuments"
import { useIntersectionObserver } from "@/hooks/useIntersectionObserver"
import { CollectionState } from "@/components/ui/collection-state"

export function OcrTab() {
  const { t } = useTranslation()
  const { documents, totalDocuments, hasMore, isLoading, error, loadMore } = useOcrDocuments()
  const [selectedImage, setSelectedImage] = useState<string | null>(null)

  // Load initial documents on mount
  useEffect(() => {
    loadMore()
  }, []) // eslint-disable-line react-hooks/exhaustive-deps

  // Shared sentinel observer for infinite scroll (prefetch 400px before
  // reaching the bottom, as the previous local IntersectionObserver did).
  const sentinelRef = useIntersectionObserver({
    onIntersect: loadMore,
    enabled: hasMore && !isLoading,
    rootMargin: "400px",
    threshold: 0.1,
    dependencies: [hasMore, isLoading, loadMore],
  })

  const handleDocumentClick = useCallback((doc: OcrDocumentDTO) => {
    setSelectedImage(doc.path)
  }, [])

  return (
    <div className="space-y-4">
      {/* Header */}
      <div>
        <h2 className="text-2xl font-bold">{t("ocr.title")}</h2>
        <p className="text-muted-foreground">{t("ocr.description")}</p>
      </div>

      {/* Document count */}
      {totalDocuments > 0 && (
        <p className="text-sm text-muted-foreground">
          {totalDocuments === 1
            ? t("ocr.documentCountOne", { count: totalDocuments })
            : t("ocr.documentCount", { count: totalDocuments })}
        </p>
      )}

      <CollectionState
        initialized={!isLoading || documents.length > 0}
        isLoading={isLoading}
        error={error}
        isEmpty={documents.length === 0}
        empty={{
          icon: FileText,
          title: t("ocr.empty"),
          hint: t("ocr.emptyHint"),
        }}
        sentinelRef={sentinelRef}
        hasMore={hasMore}
        totalCount={totalDocuments}
        loadingText={t("ocr.loadingMore")}
        allLoadedText={t("ocr.allLoaded", { count: totalDocuments })}
        className="space-y-4"
      >
        <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6 gap-4">
          {documents.map((doc) => (
            <button
              key={doc.id}
              onClick={() => handleDocumentClick(doc)}
              className="group relative aspect-square rounded-lg overflow-hidden border bg-card hover:border-primary transition-colors"
            >
              {/* Thumbnail */}
              {doc.thumbnail ? (
                <img
                  src={doc.thumbnail}
                  alt={doc.fileName}
                  className="w-full h-full object-cover"
                />
              ) : (
                <div className="w-full h-full flex items-center justify-center bg-muted">
                  <FileText className="h-8 w-8 text-muted-foreground" />
                </div>
              )}

              {/* Overlay on hover */}
              <div className="absolute inset-0 bg-black/60 opacity-0 group-hover:opacity-100 transition-opacity p-2 flex flex-col justify-end">
                <p className="text-xs text-white font-medium truncate">
                  {doc.fileName}
                </p>
                <div className="flex gap-2 mt-1">
                  <span className="text-[10px] text-white/80">
                    {t("ocr.angle")}: {doc.angle}°
                  </span>
                  <span className="text-[10px] text-white/80">
                    {t("ocr.confidence")}: {(doc.weightedConfidence * 100).toFixed(0)}%
                  </span>
                </div>
              </div>
            </button>
          ))}
        </div>
      </CollectionState>

      {/* Lightbox */}
      <UnifiedLightbox
        imagePath={selectedImage}
        initialMode="ocr"
        onClose={() => setSelectedImage(null)}
      />
    </div>
  )
}
