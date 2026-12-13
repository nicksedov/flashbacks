import { memo } from "react"
import type { GalleryImageDTO } from "@/types"
import { TileFrame, TileThumbnail } from "./TileFrame"
import { TileOverlay } from "./TileOverlay"
import { SelectionCheckbox } from "./SelectionCheckbox"

interface ImageTileProps {
  image: GalleryImageDTO
  /** Position of the tile in the list, forwarded to the click/select handlers. */
  index?: number
  onClick: (image: GalleryImageDTO, index?: number) => void
  onImageDownload?: (image: GalleryImageDTO) => void
  onImageDelete?: (image: GalleryImageDTO) => void
  selected?: boolean
  selectionModeActive?: boolean
  onSelectToggle?: (e: React.MouseEvent | React.KeyboardEvent, image: GalleryImageDTO, index?: number) => void
  /** Image loading strategy: "lazy" (default) or "eager". Use "eager" when all thumbnails must load immediately (e.g., calendar view). */
  loading?: "lazy" | "eager"
}

export const ImageTile = memo(function ImageTile({
  image,
  index,
  onClick,
  onImageDownload,
  onImageDelete,
  selected,
  selectionModeActive,
  onSelectToggle,
  loading = "lazy",
}: ImageTileProps) {
  const handleSelectToggle = (e: React.MouseEvent | React.KeyboardEvent) => {
    onSelectToggle?.(e, image, index)
  }

  return (
    <TileFrame
      fileName={image.fileName}
      selected={selected}
      onClick={() => onClick(image, index)}
    >
      <TileThumbnail src={image.thumbnail} alt={image.fileName} loading={loading} />

      <SelectionCheckbox
        selected={!!selected}
        visible={(!!selected || !!selectionModeActive) && !!onSelectToggle}
        onToggle={handleSelectToggle}
      />

      <TileOverlay
        onDownload={onImageDownload ? () => onImageDownload(image) : undefined}
        onDelete={onImageDelete ? () => onImageDelete(image) : undefined}
      />
    </TileFrame>
  )
})
