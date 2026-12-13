import { useCallback, useEffect, useMemo, useRef } from "react"
import { useTranslation } from "@/i18n"
import { Folder } from "lucide-react"
import { getRelativeFolderName } from "@/lib/paths"
import type { GalleryImageDTO, GalleryFolderDTO } from "@/types"
import { ImageTile } from "./ImageTile"

interface GalleryImageGridProps {
  images: GalleryImageDTO[]
  onImageClick: (image: GalleryImageDTO, index?: number) => void
  onImageDownload?: (image: GalleryImageDTO) => void
  onImageDelete?: (image: GalleryImageDTO) => void
  rootFolders?: GalleryFolderDTO[]
  selectedIds?: Set<number>
  selectionModeActive?: boolean
  onToggleSelection?: (image: GalleryImageDTO) => void
  onRangeSelection?: (startImage: GalleryImageDTO, endImage: GalleryImageDTO) => void
  /**
   * Group tiles under folder headers (default). Set to `false` for the
   * chronological "All images" view: a flat grid is append-only, so a newly
   * fetched page only adds rows at the end and never inserts rows above the
   * scroll position (inserting into a folder block that sits above the
   * viewport was what made the gallery jump while loading).
   */
  groupByFolder?: boolean
}

interface ImageGroup {
  dirPath: string
  folderName: string
  images: GalleryImageDTO[]
}

export function GalleryImageGrid({
  images,
  onImageClick,
  onImageDownload,
  onImageDelete,
  rootFolders,
  selectedIds,
  selectionModeActive,
  onToggleSelection,
  onRangeSelection,
  groupByFolder = true,
}: GalleryImageGridProps) {
  const { t } = useTranslation()
  const lastShiftImageIdRef = useRef<number | null>(null)

  // Keep the latest props in a ref so `handleSelectToggle` keeps a stable
  // identity across page appends. A handler that changes when `images` grows
  // (or a per-tile inline lambda) defeats memo(ImageTile) and re-renders the
  // whole grid on every page load.
  const latestRef = useRef({ images, selectedIds, onToggleSelection, onRangeSelection, onImageClick })
  useEffect(() => {
    latestRef.current = { images, selectedIds, onToggleSelection, onRangeSelection, onImageClick }
  }, [images, selectedIds, onToggleSelection, onRangeSelection, onImageClick])

  const handleSelectToggle = useCallback((e: React.MouseEvent | React.KeyboardEvent, image: GalleryImageDTO, index?: number) => {
    const latest = latestRef.current
    if (e.shiftKey && lastShiftImageIdRef.current !== null && latest.onRangeSelection) {
      const groupImages = latest.images.filter((img) => img.dirPath === image.dirPath)
      const startImage = groupImages.find((img) => img.id === lastShiftImageIdRef.current)
      if (startImage && startImage.dirPath === image.dirPath) {
        latest.onRangeSelection(startImage, image)
      }
      return
    }
    if (e.ctrlKey || e.metaKey) {
      lastShiftImageIdRef.current = image.id
      latest.onToggleSelection?.(image)
      return
    }
    if (latest.selectedIds !== undefined) {
      lastShiftImageIdRef.current = image.id
      latest.onToggleSelection?.(image)
    } else {
      latest.onImageClick(image, index ?? 0)
    }
  }, [])

  const groupedByFolder = useMemo<ImageGroup[]>(() => {
    if (!groupByFolder) {
      return [{ dirPath: "", folderName: "", images }]
    }

    const groups: ImageGroup[] = []
    const map = new Map<string, GalleryImageDTO[]>()
    const order: string[] = []

    for (const image of images) {
      const dir = image.dirPath
      if (!map.has(dir)) {
        map.set(dir, [])
        order.push(dir)
      }
      map.get(dir)!.push(image)
    }

    for (const dir of order) {
      groups.push({
        dirPath: dir,
        folderName: getRelativeFolderName(dir, rootFolders),
        images: map.get(dir)!,
      })
    }

    return groups
  }, [images, rootFolders, groupByFolder])

  return (
    <div className={groupByFolder ? "space-y-5" : undefined}>
      {groupedByFolder.map((group) => (
        <div key={group.dirPath || "all-images"}>
          {groupByFolder && (
            <div className="flex items-center gap-2 mb-2 px-0.5">
              <Folder className="h-4 w-4 text-muted-foreground shrink-0" />
              <span className="text-sm font-medium truncate" title={group.dirPath}>
                {group.folderName}
              </span>
              <span className="text-xs text-muted-foreground shrink-0">
                {t("gallery.folderImageCount", { count: group.images.length.toString() })}
              </span>
            </div>
          )}
          <div className="grid grid-cols-3 sm:grid-cols-4 md:grid-cols-6 lg:grid-cols-7 xl:grid-cols-8 gap-1.5">
            {group.images.map((image, index) => (
              <ImageTile
                key={image.id}
                image={image}
                index={index}
                onClick={onImageClick}
                onImageDownload={onImageDownload}
                onImageDelete={onImageDelete}
                selected={selectedIds?.has(image.id)}
                selectionModeActive={selectionModeActive}
                onSelectToggle={handleSelectToggle}
              />
            ))}
          </div>
        </div>
      ))}
    </div>
  )
}
