import { useCallback, useRef, useState } from "react"
import { GalleryAllImagesView } from "@/components/gallery/GalleryAllImagesView"
import { GalleryCalendarView } from "@/components/gallery/GalleryCalendarView"
import { GalleryGeolocationView } from "@/components/gallery/GalleryGeolocationView"
import { GalleryFoldersView } from "@/components/gallery/GalleryFoldersView"
import { UnifiedLightbox } from "@/components/gallery/UnifiedLightbox"
import { DeleteConfirmDialog } from "@/components/gallery/DeleteConfirmDialog"
import { DeleteFilesDialog } from "@/components/delete/DeleteFilesDialog"
import { ConfirmDialog } from "@/components/ui/confirm-dialog"
import type { LightboxMode } from "@/components/gallery/UnifiedLightbox"
import { useDeleteFiles } from "@/hooks/useDeleteFiles"
import { useSettings } from "@/providers/useSettings"
import { useTranslation } from "@/i18n"
import { downloadImage } from "@/lib/download"
import type { GalleryImageDTO } from "@/types"

interface GalleryTabProps {
  galleryMode: "allImages" | "calendar" | "geolocation" | "folders"
}

export function GalleryTab({ galleryMode }: GalleryTabProps) {
  const { trashDir } = useSettings()
  const { t } = useTranslation()
  const [lightboxImage, setLightboxImage] = useState<string | null>(null)
  const [lightboxMode, setLightboxMode] = useState<LightboxMode>("ai")
  const [showGeoForm, setShowGeoForm] = useState(false)
  const [currentImages, setCurrentImages] = useState<GalleryImageDTO[]>([])

  // Single delete state
  const [deleteConfirm, setDeleteConfirm] = useState<{ fileName: string; path: string } | null>(null)
  const removeThumbnailRef = useRef<(() => void) | null>(null)

  // Bulk delete state
  const [bulkDeleteImages, setBulkDeleteImages] = useState<GalleryImageDTO[] | null>(null)
  const [bulkDeleteCleanup, setBulkDeleteCleanup] = useState<(() => void) | null>(null)
  const [bulkUseTrash, setBulkUseTrash] = useState(true)

  // Shared delete workflow (bulk): in-flight state, permanent confirmation
  // gate and the deleteFiles call with toasts.
  const bulkDelete = useDeleteFiles({
    filePaths: bulkDeleteImages?.map((img) => img.path) ?? [],
    useTrash: bulkUseTrash,
    onDeleted: () => {
      setBulkDeleteImages(null)
      bulkDeleteCleanup?.()
      setBulkDeleteCleanup(null)
    },
  })

  const handleImageClick = useCallback((image: GalleryImageDTO, _index?: number, images?: GalleryImageDTO[]) => {
    setLightboxImage(image.path)
    setLightboxMode("ai")
    // Reset the list on every click; assign only when the view supplies one
    setCurrentImages(images ?? [])
  }, [])

  const handleImageDownload = useCallback((image: GalleryImageDTO) => {
    downloadImage(image.path, image.fileName)
  }, [])

  const handleImageDelete = useCallback((image: GalleryImageDTO, removeThumbnail: () => void) => {
    setDeleteConfirm({ fileName: image.fileName, path: image.path })
    removeThumbnailRef.current = removeThumbnail
  }, [])

  // Shared delete workflow (single file).
  const singleDelete = useDeleteFiles({
    filePaths: deleteConfirm ? [deleteConfirm.path] : [],
    useTrash: true,
    onDeleted: () => {
      removeThumbnailRef.current?.()
      removeThumbnailRef.current = null
      setDeleteConfirm(null)
    },
  })

  const handleConfirmDelete = useCallback(async () => {
    await singleDelete.confirmDelete()
  }, [singleDelete])

  const handleBulkDeleteRequest = useCallback((selectedImages: GalleryImageDTO[], cleanup: () => void) => {
    setBulkDeleteImages(selectedImages)
    setBulkDeleteCleanup(() => cleanup)
    setBulkUseTrash(true)
  }, [])

  const handleConfirmBulkDelete = useCallback(() => {
    if (!bulkDeleteImages || bulkDeleteImages.length === 0) return
    void bulkDelete.confirmDelete()
  }, [bulkDeleteImages, bulkDelete])

  return (
    <div className={galleryMode === "geolocation" ? "space-y-2" : "space-y-4"}>
      {galleryMode === "allImages" ? (
        <GalleryAllImagesView
          onImageClick={handleImageClick}
          onImageDownload={handleImageDownload}
          onImageDelete={handleImageDelete}
          onBulkDelete={handleBulkDeleteRequest}
        />
      ) : galleryMode === "calendar" ? (
        <GalleryCalendarView
          onImageClick={handleImageClick}
          onImageDownload={handleImageDownload}
          onImageDelete={handleImageDelete}
        />
      ) : galleryMode === "folders" ? (
        <GalleryFoldersView
          onImageClick={handleImageClick}
          onImageDownload={handleImageDownload}
          onImageDelete={handleImageDelete}
        />
      ) : (
        <GalleryGeolocationView
          onImageClick={handleImageClick}
          onImageDownload={handleImageDownload}
          onImageDelete={handleImageDelete}
        />
      )}

      <UnifiedLightbox
        imagePath={lightboxImage}
        initialMode={lightboxMode}
        onClose={() => {
          setLightboxImage(null)
          setShowGeoForm(false)
        }}
        showGeoForm={showGeoForm}
        onShowGeoFormChange={setShowGeoForm}
        imagePaths={currentImages.map(img => img.path)}
        onNavigatePrev={() => {
          const currentIndex = currentImages.findIndex(img => img.path === lightboxImage)
          if (currentIndex > 0) {
            setLightboxImage(currentImages[currentIndex - 1].path)
          }
        }}
        onNavigateNext={() => {
          const currentIndex = currentImages.findIndex(img => img.path === lightboxImage)
          if (currentIndex >= 0 && currentIndex < currentImages.length - 1) {
            setLightboxImage(currentImages[currentIndex + 1].path)
          }
        }}
      />

      
      <DeleteConfirmDialog
        fileName={deleteConfirm?.fileName}
        open={!!deleteConfirm}
        onCancel={() => {
          setDeleteConfirm(null)
          removeThumbnailRef.current = null
        }}
        onConfirm={handleConfirmDelete}
        loading={singleDelete.isDeleting}
      />

      {/* Bulk delete dialog (shared contract) */}
      <DeleteFilesDialog
        count={bulkDeleteImages?.length ?? 0}
        open={!!bulkDeleteImages}
        onCancel={() => {
          setBulkDeleteImages(null)
          setBulkDeleteCleanup(null)
        }}
        onConfirm={handleConfirmBulkDelete}
        useTrash={bulkUseTrash}
        onUseTrashChange={setBulkUseTrash}
        trashDir={trashDir}
        loading={bulkDelete.isDeleting}
      />

      {/* Permanent delete confirmation dialog (shown when trash is disabled) */}
      <ConfirmDialog
        open={bulkDelete.permanentConfirmOpen}
        onOpenChange={(open) => !open && bulkDelete.closePermanentConfirm()}
        title={t("deleteFiles.title")}
        description={t("deleteFiles.confirmPermanent")}
        confirmLabel={bulkDelete.isDeleting ? t("deleteFiles.deleting") : t("common.delete")}
        cancelLabel={t("common.cancel")}
        onConfirm={() => void bulkDelete.confirmDelete()}
        loading={bulkDelete.isDeleting}
        destructive
      />
    </div>
  )
}
