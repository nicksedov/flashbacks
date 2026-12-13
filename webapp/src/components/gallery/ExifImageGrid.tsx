import { useMemo } from "react"
import { useTranslation } from "@/i18n"
import { Folder } from "lucide-react"
import { getBaseName, groupImagesByDirPath } from "@/lib/paths"
import type { GalleryImageDTO } from "@/types"
import { GridSection } from "./GridSection"
import { ExifImageTile } from "./ExifImageTile"

interface ExifImageGridProps {
  images: GalleryImageDTO[]
  onImageClick: (image: GalleryImageDTO) => void
  onImageDownload?: (image: GalleryImageDTO) => void
  onImageDelete?: (image: GalleryImageDTO) => void
  onAddGeo?: (image: GalleryImageDTO) => void
}

export function ExifImageGrid({ images, onImageClick, onImageDownload, onImageDelete, onAddGeo }: ExifImageGridProps) {
  const { t } = useTranslation()

  const groupedByFolder = useMemo(
    () =>
      groupImagesByDirPath(images, (image) => image.dirPath).map((group) => ({
        dirPath: group.dirPath,
        folderName: getBaseName(group.dirPath),
        images: group.images,
      })),
    [images]
  )

  return (
    <div className="space-y-5">
      {groupedByFolder.map((group) => (
        <GridSection
          key={group.dirPath}
          icon={Folder}
          label={group.folderName}
          title={group.dirPath}
          count={t("gallery.folderImageCount", { count: group.images.length.toString() })}
        >
          {group.images.map((image) => (
            <ExifImageTile
              key={image.id}
              image={image}
              onClick={onImageClick}
              onImageDownload={onImageDownload}
              onImageDelete={onImageDelete}
              onAddGeo={onAddGeo}
            />
          ))}
        </GridSection>
      ))}
    </div>
  )
}
