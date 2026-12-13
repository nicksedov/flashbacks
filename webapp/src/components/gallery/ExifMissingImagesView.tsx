import { useEffect } from "react"
import { useTranslation } from "@/i18n"
import { FileWarning } from "lucide-react"
import { CollectionState } from "@/components/ui/collection-state"
import { ViewHeader } from "@/components/ui/view-header"
import { useIntersectionObserver } from "@/hooks/useIntersectionObserver"
import { useExifImages } from "@/hooks/useExifImages"
import type { GalleryImageDTO } from "@/types"
import { ExifImageGrid } from "./ExifImageGrid"

interface ExifMissingImagesViewProps {
  onImageClick: (image: GalleryImageDTO) => void
  onImageDownload?: (image: GalleryImageDTO) => void
  onImageDelete?: (image: GalleryImageDTO, removeThumbnail: () => void) => void
  onAddGeo?: (image: GalleryImageDTO) => void
}

export function ExifMissingImagesView({ onImageClick, onImageDownload, onImageDelete, onAddGeo }: ExifMissingImagesViewProps) {
  const { images, totalImages, hasMore, isLoading, error, initialized, loadMore, removeImage } = useExifImages()
  const { t } = useTranslation()

  const sentinelRef = useIntersectionObserver({
    onIntersect: loadMore,
    enabled: hasMore && !isLoading,
    dependencies: [hasMore, isLoading, loadMore],
  })

  useEffect(() => {
    if (!initialized && !isLoading) {
      loadMore()
    }
  }, [initialized, isLoading, loadMore])

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-3">
        <ViewHeader
          icon={FileWarning}
          textKey={totalImages === 1 ? "exif.imageCountOne" : "exif.imageCount"}
          textValues={{ count: totalImages.toLocaleString() }}
          isLoading={!initialized}
        />
      </div>

      <CollectionState
        initialized={initialized}
        isLoading={isLoading}
        error={error}
        isEmpty={images.length === 0}
        empty={{
          bordered: true,
          icon: FileWarning,
          title: t("exif.empty"),
          description: t("exif.emptyHint"),
        }}
        sentinelRef={sentinelRef}
        hasMore={hasMore}
        totalCount={totalImages}
        className="space-y-4"
      >
        <ExifImageGrid
          images={images}
          onImageClick={onImageClick}
          onImageDownload={onImageDownload}
          onImageDelete={(image) => onImageDelete?.(image, () => removeImage(image.id))}
          onAddGeo={onAddGeo}
        />
      </CollectionState>
    </div>
  )
}
