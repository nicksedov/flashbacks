import { Calendar, MapPinPlus } from "lucide-react"
import { Button } from "@/components/ui/button"
import { useTranslation } from "@/i18n"
import type { CalendarDateGroup } from "@/types"
import type { GalleryImageDTO } from "@/types"
import { GridSection } from "./GridSection"
import { ImageTile } from "./ImageTile"

interface CalendarImageGridProps {
  groups: CalendarDateGroup[]
  onImageClick: (image: GalleryImageDTO) => void
  onImageDownload?: (image: GalleryImageDTO) => void
  onImageDelete?: (image: GalleryImageDTO, removeThumbnail: () => void) => void
  onBulkGeo?: (group: CalendarDateGroup) => void
  /** Image loading strategy for tiles. Calendar mode uses "eager" to load all thumbnails immediately. */
  imageLoading?: "lazy" | "eager"
}

export function CalendarImageGrid({ groups, onImageClick, onImageDownload, onImageDelete, onBulkGeo, imageLoading = "eager" }: CalendarImageGridProps) {
  const { t } = useTranslation()

  const handleDelete = (image: GalleryImageDTO) => {
    onImageDelete?.(image, () => {
      // Removal from parent state is handled by the parent callback (calendar.removeImage)
    })
  }

  return (
    <div className="space-y-5">
      {groups.map((group) => {
        const missingGpsCount = group.images.filter((img) => img.missingGps).length
        const allHaveGps = missingGpsCount === 0

        return (
          <GridSection
            key={group.date}
            id={`date-group-${group.date}`}
            className="mb-6"
            icon={Calendar}
            label={group.label}
            count={`(${group.imageCount})`}
            action={
              <div className="ml-auto">
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  className="h-7 px-2 text-xs gap-1"
                  disabled={allHaveGps}
                  title={allHaveGps ? t("geo.allHaveLocation") : t("geo.photosWithoutLocation", { count: missingGpsCount })}
                  onClick={() => onBulkGeo?.(group)}
                >
                  <MapPinPlus className="h-3.5 w-3.5" />
                  <span className="hidden sm:inline">{t("geo.bulkSetButton")}</span>
                </Button>
              </div>
            }
          >
            {group.images.map((image) => (
              <ImageTile
                key={image.id}
                image={image}
                onClick={onImageClick}
                onImageDownload={onImageDownload}
                onImageDelete={handleDelete}
                loading={imageLoading}
              />
            ))}
          </GridSection>
        )
      })}
    </div>
  )
}
