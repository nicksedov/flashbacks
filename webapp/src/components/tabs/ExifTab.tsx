import { useCallback, useState } from "react"
import { UnifiedLightbox } from "@/components/gallery/UnifiedLightbox"
import { ExifMissingImagesView } from "@/components/gallery/ExifMissingImagesView"
import { DeleteConfirmDialog } from "@/components/gallery/DeleteConfirmDialog"
import { useDeleteFiles } from "@/hooks/useDeleteFiles"
import { downloadImage } from "@/lib/download"
import type { GalleryImageDTO } from "@/types"

export function ExifTab() {
  const [selectedImagePath, setSelectedImagePath] = useState<string | null>(null)
  const [showGeoForm, setShowGeoForm] = useState(false)
  const [deleteConfirm, setDeleteConfirm] = useState<{ image: GalleryImageDTO; removeThumbnail: () => void } | null>(null)

  const handleImageClick = (image: GalleryImageDTO) => {
    setSelectedImagePath(image.path)
  }

  const handleAddGeo = (image: GalleryImageDTO) => {
    setSelectedImagePath(image.path)
    setShowGeoForm(true)
  }

  const handleImageDelete = useCallback((image: GalleryImageDTO, removeThumbnail: () => void) => {
    setDeleteConfirm({ image, removeThumbnail })
  }, [])

  // Shared delete workflow (single file).
  const singleDelete = useDeleteFiles({
    filePaths: deleteConfirm ? [deleteConfirm.image.path] : [],
    useTrash: true,
    onDeleted: () => {
      deleteConfirm?.removeThumbnail()
      setDeleteConfirm(null)
    },
  })

  const handleConfirmDelete = useCallback(async () => {
    await singleDelete.confirmDelete()
  }, [singleDelete])

  return (
    <>
      <ExifMissingImagesView
        onImageClick={handleImageClick}
        onImageDownload={(image) => downloadImage(image.path, image.fileName)}
        onImageDelete={handleImageDelete}
        onAddGeo={handleAddGeo}
      />

      <UnifiedLightbox
        imagePath={selectedImagePath}
        initialMode="exif"
        onClose={() => {
          setSelectedImagePath(null)
          setShowGeoForm(false)
        }}
        showGeoForm={showGeoForm}
        onShowGeoFormChange={setShowGeoForm}
      />

      {/* Single delete confirmation dialog (shared contract) */}
      <DeleteConfirmDialog
        fileName={deleteConfirm?.image.fileName}
        open={!!deleteConfirm}
        onCancel={() => setDeleteConfirm(null)}
        onConfirm={handleConfirmDelete}
        loading={singleDelete.isDeleting}
      />
    </>
  )
}
