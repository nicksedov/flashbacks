import { useCallback, useEffect, useRef, useState } from "react"
import { toast } from "sonner"
import { GalleryImageGrid } from "@/components/gallery/GalleryImageGrid"
import { useGalleryImages } from "@/hooks/useGalleryImages"
import { useGalleryFolders } from "@/hooks/useGalleryFolders"
import { Skeleton } from "@/components/ui/skeleton"
import { ErrorBanner } from "@/components/ui/error-banner"
import { InputWithIcon } from "@/components/ui/input"
import { Button } from "@/components/ui/button"
import { EmptyState } from "@/components/EmptyState"
import { ImageIcon, ArrowDown, ArrowUp, Search, X, List } from "lucide-react"
import { useTranslation } from "@/i18n"
import { useIntersectionObserver } from "@/hooks/useIntersectionObserver"
import { PaginationFooter } from "@/components/ui/pagination-footer"
import { ViewHeader } from "@/components/ui/view-header"
import { InfoPopover } from "@/components/ui/info-popover"
import { useGallerySelection } from "@/providers/useGallerySelection"
import { BulkMoveDialog } from "@/components/gallery/BulkMoveDialog"
import { moveFiles } from "@/api/endpoints"
import type { GalleryImageDTO } from "@/types"

interface GalleryAllImagesViewProps {
  onImageClick: (image: GalleryImageDTO, index?: number, images?: GalleryImageDTO[]) => void
  onImageDownload?: (image: GalleryImageDTO) => void
  onImageDelete?: (image: GalleryImageDTO, removeThumbnail: () => void) => void
  onBulkDelete?: (selectedImages: GalleryImageDTO[], cleanup: () => void) => void
}

export function GalleryAllImagesView({ onImageClick, onImageDownload, onImageDelete, onBulkDelete }: GalleryAllImagesViewProps) {
  const [sortOrder, setSortOrder] = useState<"newest" | "oldest" | "none">("newest")
  const [searchInput, setSearchInput] = useState("")
  const [searchQuery, setSearchQuery] = useState("")
  const [selectedIds, setSelectedIds] = useState<Set<number>>(new Set())
  const { images, totalImages, hasMore, isLoading, error, initialized, loadMore, removeImage } =
    useGalleryImages("allImages", sortOrder, searchQuery || undefined)
  const { folders: rootFolders } = useGalleryFolders()
  const { t } = useTranslation()
  const { registerActions } = useGallerySelection()

  // Debounce search input (500ms delay)
  useEffect(() => {
    const timer = setTimeout(() => {
      setSearchQuery(searchInput)
    }, 500)

    return () => clearTimeout(timer)
  }, [searchInput])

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

  const handleSortToggle = () => {
    setSortOrder(prev => {
      if (prev === "newest") return "oldest"
      if (prev === "oldest") return "none"
      return "newest"
    })
  }

  const handleSearchChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    setSearchInput(e.target.value)
  }

  const handleClearSearch = () => {
    setSearchInput("")
    setSearchQuery("")
  }

  const handleToggleSelection = useCallback((image: GalleryImageDTO) => {
    const next = new Set(selectedIds)
    if (next.has(image.id)) {
      next.delete(image.id)
    } else {
      next.add(image.id)
    }
    setSelectedIds(next)
  }, [selectedIds])

  // Keep the current page in a ref so the click handler stays referentially
  // stable across page appends. Depending on `images` directly would give the
  // handler a new identity on every load and defeat memo(ImageTile), forcing a
  // re-render of the whole grid each time a page arrives.
  const imagesRef = useRef(images)
  useEffect(() => {
    imagesRef.current = images
  }, [images])

  const handleImageClick = useCallback((image: GalleryImageDTO, index?: number) => {
    onImageClick(image, index, imagesRef.current)
  }, [onImageClick])

  const handleRangeSelection = useCallback((startImage: GalleryImageDTO, endImage: GalleryImageDTO) => {
    if (startImage.dirPath !== endImage.dirPath) return

    const folderImages = images.filter((img) => img.dirPath === endImage.dirPath)
    const startIndex = folderImages.findIndex((img) => img.id === startImage.id)
    const endIndex = folderImages.findIndex((img) => img.id === endImage.id)
    if (startIndex === -1 || endIndex === -1) return

    const [minIndex, maxIndex] = startIndex < endIndex ? [startIndex, endIndex] : [endIndex, startIndex]
    const next = new Set(selectedIds)
    for (let i = minIndex; i <= maxIndex; i++) {
      next.add(folderImages[i].id)
    }
    setSelectedIds(next)
  }, [images, selectedIds])

  const handleDeleteSelected = useCallback(() => {
    const selectedImages = images.filter((img) => selectedIds.has(img.id))
    const cleanup = () => {
      for (const img of selectedImages) {
        removeImage(img.id)
      }
      setSelectedIds(new Set())
    }
    onBulkDelete?.(selectedImages, cleanup)
  }, [images, selectedIds, removeImage, onBulkDelete])

  // Move state
  const [moveDialogOpen, setMoveDialogOpen] = useState(false)
  const [isMoving, setIsMoving] = useState(false)

  const handleMoveSelected = useCallback(() => {
    setMoveDialogOpen(true)
  }, [])

  const handleConfirmMove = useCallback(async (targetDir: string) => {
    const selectedImages = images.filter((img) => selectedIds.has(img.id))
    if (selectedImages.length === 0) return

    setIsMoving(true)
    try {
      const result = await moveFiles({
        filePaths: selectedImages.map((img) => img.path),
        targetDir,
      })
      // Remove moved files from view
      for (const img of selectedImages) {
        removeImage(img.id)
      }
      setSelectedIds(new Set())
      setMoveDialogOpen(false)
      if (result.failed > 0) {
        toast.info(t("moveFiles.successWithFailed", { count: result.success, failed: result.failed }))
      }
    } catch (err) {
      console.error("Failed to move files:", err)
      toast.error(t("moveFiles.errorFailed"))
    } finally {
      setIsMoving(false)
    }
  }, [images, selectedIds, removeImage, t])

  const selectedCount = selectedIds.size

  // Store callbacks in ref (updated in effect) to stabilize useEffect deps
  const callbacksRef = useRef({ handleDeleteSelected, handleMoveSelected })

  // Keep ref updated after each render
  useEffect(() => {
    callbacksRef.current = { handleDeleteSelected, handleMoveSelected }
  })

  // Register selection actions in context for Header display
  useEffect(() => {
    if (selectedCount > 0) {
      registerActions({
        count: selectedCount,
        clear: () => {
          setSelectedIds(new Set())
        },
        del: callbacksRef.current.handleDeleteSelected,
        move: callbacksRef.current.handleMoveSelected,
      })
    } else {
      registerActions(null)
    }
    return () => {
      registerActions(null)
    }
  }, [selectedCount, registerActions])

  const countText = totalImages === 1
    ? t("gallery.imageCountOne", { count: totalImages.toLocaleString() })
    : t("gallery.imageCount", { count: totalImages.toLocaleString() })
  const sortLabel = sortOrder === "newest"
    ? t("gallery.sortNewest")
    : sortOrder === "oldest"
      ? t("gallery.sortOldest")
      : t("gallery.sortNone")

  return (
    <div className="space-y-4">
      <div className="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
        {/* Image count: long label on desktop, icon + auto-hiding popup on mobile */}
        <div className="hidden md:block">
          <ViewHeader
            icon={ImageIcon}
            textKey={totalImages === 1 ? "gallery.imageCountOne" : "gallery.imageCount"}
            textValues={{ count: totalImages.toLocaleString() }}
            isLoading={!initialized}
          />
        </div>

        {/* Right side: search, info and sort (stacks vertically below md) */}
        <div className="flex w-full items-center gap-2 md:w-auto">
          {/* Search input */}
          <div className="relative min-w-0 flex-1 md:flex-none">
            <InputWithIcon
              type="text"
              value={searchInput}
              onChange={handleSearchChange}
              placeholder={t("gallery.search.placeholder")}
              leadingIcon={Search}
              className="h-9 w-full pr-8 sm:w-70"
            />
            {searchInput && (
              <Button
                type="button"
                variant="ghost"
                size="icon"
                onClick={handleClearSearch}
                className="absolute right-1 top-1/2 h-6 w-6 -translate-y-1/2"
                title={t("gallery.search.clear")}
                aria-label={t("gallery.search.clear")}
              >
                <X className="h-3 w-3 text-muted-foreground" />
              </Button>
            )}
          </div>

          {/* Info popover: mobile-only, placed before the sort control in the same row */}
          <div className="md:hidden">
            <InfoPopover text={countText} />
          </div>

          {/* Sort button: icon-only on mobile */}
          <Button
            type="button"
            variant="ghost"
            onClick={handleSortToggle}
            className="gap-2 px-3 py-2 text-muted-foreground hover:text-accent-foreground"
            title={sortLabel}
            aria-label={sortLabel}
          >
            {sortOrder === "newest" ? (
              <ArrowDown className="h-4 w-4" />
            ) : sortOrder === "oldest" ? (
              <ArrowUp className="h-4 w-4" />
            ) : (
              <List className="h-4 w-4" />
            )}
            <span className="hidden md:inline">{sortLabel}</span>
          </Button>
        </div>
      </div>

      {error && <ErrorBanner message={error} />}

      {!initialized ? (
        <div className="space-y-3">
          {Array.from({ length: 3 }).map((_, i) => (
            <Skeleton key={i} className="h-40 w-full rounded-lg" />
          ))}
        </div>
      ) : images.length === 0 && !isLoading ? (
        <EmptyState
          size="sm"
          icon={ImageIcon}
          title={t("gallery.empty")}
          description={t("gallery.emptyHint")}
        />
      ) : (
        <>
          {searchQuery && images.length === 0 && !isLoading ? (
            <EmptyState
              size="sm"
              icon={Search}
              title={t("gallery.search.noResults", { query: searchQuery })}
              description={t("gallery.search.noResultsHint")}
            />
          ) : (
            <>
              {searchQuery && (
                <div className="text-xs text-muted-foreground px-0.5">
                  {t("gallery.search.resultsCount", { shown: images.length, total: totalImages })}
                </div>
              )}
              <GalleryImageGrid
                images={images}
                onImageClick={handleImageClick}
                onImageDownload={onImageDownload}
                onImageDelete={(image) => onImageDelete?.(image, () => removeImage(image.id))}
                rootFolders={rootFolders}
                selectedIds={selectedIds}
                selectionModeActive={selectedIds.size > 0}
                onToggleSelection={handleToggleSelection}
                onRangeSelection={handleRangeSelection}
                groupByFolder={false}
              />

              <div ref={sentinelRef} className="h-4" />

              <PaginationFooter
                isLoading={isLoading}
                hasMore={hasMore}
                totalCount={totalImages}
              />
            </>
          )}
        </>
      )}
      {/* Bulk move dialog */}
      <BulkMoveDialog
        count={selectedIds.size}
        open={moveDialogOpen}
        onCancel={() => setMoveDialogOpen(false)}
        onConfirm={handleConfirmMove}
        loading={isMoving}
      />
    </div>
  )
}
