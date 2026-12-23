import { useState, useCallback, useRef, useEffect } from "react"
import { toast } from "sonner"
import { Search, Loader2, X, AlertTriangle, Zap } from "lucide-react"
import { useTranslation } from "@/i18n"
import type { SmartSearchResult, EmbeddingBackfillStatus } from "@/types"
import { UnifiedLightbox } from "@/components/gallery/UnifiedLightbox"
import { SmartSearchTile } from "@/components/gallery/SmartSearchTile"
import { EmptyState } from "@/components/EmptyState"
import { DeleteConfirmDialog } from "@/components/gallery/DeleteConfirmDialog"
import { DeleteFilesDialog } from "@/components/delete/DeleteFilesDialog"
import { BulkMoveDialog } from "@/components/gallery/BulkMoveDialog"
import { ConfirmDialog } from "@/components/ui/confirm-dialog"
import { useSmartSearch, MIN_QUERY_LENGTH } from "@/hooks/useSmartSearch"
import { useDeleteFiles } from "@/hooks/useDeleteFiles"
import { fetchEmbeddingStatus, startEmbeddingBackfill, stopEmbeddingBackfill, moveFiles } from "@/api/endpoints"
import { Input } from "@/components/ui/input"
import { Button } from "@/components/ui/button"
import { usePolling } from "@/hooks/usePolling"
import { useSettings } from "@/providers/useSettings"
import { useRegisteredSelectionActions } from "@/hooks/useRegisteredSelectionActions"
import { downloadImage } from "@/lib/download"

const DEBOUNCE_MS = 600
const EMBEDDING_POLL_INTERVAL = 3000

export function SmartSearchTab() {
  const { t } = useTranslation()
  const { trashDir } = useSettings()
  const { results, total, query, isLoading, error, searched, search, removeResults, reset } = useSmartSearch()
  const [selectedImage, setSelectedImage] = useState<string | null>(null)
  const [inputValue, setInputValue] = useState("")
  const [limit, setLimit] = useState(100)
  const debounceRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  // Selection state
  const [selectedIds, setSelectedIds] = useState<Set<number>>(new Set())

  // Delete confirmation dialogs
  const [deleteConfirm, setDeleteConfirm] = useState<{ id: number; fileName: string; path: string } | null>(null)
  const [bulkDeleteResults, setBulkDeleteResults] = useState<SmartSearchResult[] | null>(null)
  const [bulkUseTrash, setBulkUseTrash] = useState(true)

  // Shared delete workflows (single + bulk)
  const singleDelete = useDeleteFiles({
    filePaths: deleteConfirm ? [deleteConfirm.path] : [],
    useTrash: true,
    onDeleted: () => {
      if (deleteConfirm) {
        removeResults([deleteConfirm.id])
        setDeleteConfirm(null)
      }
    },
  })
  const bulkDelete = useDeleteFiles({
    filePaths: bulkDeleteResults?.map((r) => r.path) ?? [],
    useTrash: bulkUseTrash,
    onDeleted: () => {
      if (bulkDeleteResults) {
        removeResults(bulkDeleteResults.map((r) => r.id))
      }
      setBulkDeleteResults(null)
      setSelectedIds(new Set())
    },
  })

  // Embedding status polling
  const {
    data: polledEmbeddingStatus,
    start: startPollingEmbeddings,
    stop: stopPollingEmbeddings,
    setOnComplete,
  } = usePolling<EmbeddingBackfillStatus>({
    pollFn: fetchEmbeddingStatus,
    interval: EMBEDDING_POLL_INTERVAL,
    onCompleteCheck: (s) => !s.running,
  })

  // Status read once on mount. Polling only fills `data` while a backfill runs,
  // so without this snapshot the index hint stays hidden until one is started.
  const [initialEmbeddingStatus, setInitialEmbeddingStatus] = useState<EmbeddingBackfillStatus | null>(null)
  const embeddingStatus = polledEmbeddingStatus ?? initialEmbeddingStatus

  // Register onComplete callback after stop is available
  useEffect(() => {
    setOnComplete(() => stopPollingEmbeddings())
  }, [setOnComplete, stopPollingEmbeddings])

  // Load embedding status on mount
  useEffect(() => {
    fetchEmbeddingStatus().then((status) => {
      setInitialEmbeddingStatus(status)
      if (status.running) {
        startPollingEmbeddings()
      }
    }).catch(() => { /* ignore - banner won't show */ })
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const handleStartBackfill = useCallback(async () => {
    try {
      await startEmbeddingBackfill()
      startPollingEmbeddings()
    } catch {
      // error will surface on next status poll
    }
  }, [startPollingEmbeddings])

  const handleStopBackfill = useCallback(async () => {
    try {
      await stopEmbeddingBackfill()
      stopPollingEmbeddings()
    } catch {
      // ignore
    }
  }, [stopPollingEmbeddings])

  // Debounced search
  useEffect(() => {
    if (debounceRef.current) {
      clearTimeout(debounceRef.current)
    }

    const trimmed = inputValue.trim()
    if (trimmed.length < MIN_QUERY_LENGTH) {
      reset()
      return
    }

    debounceRef.current = setTimeout(() => {
      search(inputValue, limit)
    }, DEBOUNCE_MS)

    return () => {
      if (debounceRef.current) {
        clearTimeout(debounceRef.current)
      }
    }
  }, [inputValue, limit, search, reset])

  const handleClear = useCallback(() => {
    setInputValue("")
    reset()
    setSelectedIds(new Set())
  }, [reset])

  const handleResultClick = useCallback((result: SmartSearchResult) => {
    setSelectedImage(result.path)
  }, [])

  // --- Selection handlers ---

  const handleToggleSelection = useCallback((_e: React.MouseEvent | React.KeyboardEvent, result: SmartSearchResult) => {
    setSelectedIds((prev) => {
      const next = new Set(prev)
      if (next.has(result.id)) {
        next.delete(result.id)
      } else {
        next.add(result.id)
      }
      return next
    })
  }, [])

  const selectedCount = selectedIds.size

  const handleDeleteSelected = useCallback(() => {
    const selectedResults = results.filter((r) => selectedIds.has(r.id))
    setBulkDeleteResults(selectedResults)
    setBulkUseTrash(true)
  }, [results, selectedIds])

  // Move state
  const [moveDialogOpen, setMoveDialogOpen] = useState(false)
  const [isMoving, setIsMoving] = useState(false)

  const handleMoveSelected = useCallback(() => {
    setMoveDialogOpen(true)
  }, [])

  const handleConfirmMove = useCallback(async (targetDir: string) => {
    const selectedResults = results.filter((r) => selectedIds.has(r.id))
    if (selectedResults.length === 0) return

    setIsMoving(true)
    try {
      const result = await moveFiles({
        filePaths: selectedResults.map((r) => r.path),
        targetDir,
      })
      removeResults(selectedResults.map((r) => r.id))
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
  }, [results, selectedIds, removeResults, t])

  // Register selection actions in context for Header display (shared hook).
  useRegisteredSelectionActions(selectedCount, {
    clear: () => {
      setSelectedIds(new Set())
    },
    del: handleDeleteSelected,
    move: handleMoveSelected,
  })

  // --- Download handler ---

  const handleImageDownload = useCallback((result: SmartSearchResult) => {
    downloadImage(result.path, result.fileName)
  }, [])

  // --- Single delete handler ---

  const handleImageDelete = useCallback((result: SmartSearchResult) => {
    setDeleteConfirm({ id: result.id, fileName: result.fileName, path: result.path })
  }, [])

  const handleConfirmDelete = useCallback(async () => {
    await singleDelete.confirmDelete()
  }, [singleDelete])

  // --- Bulk delete handler ---

  const handleConfirmBulkDelete = useCallback(() => {
    void bulkDelete.confirmDelete()
  }, [bulkDelete])

  const hasEmbeddings = embeddingStatus && embeddingStatus.progress.total > 0
  const needsBackfill = embeddingStatus && !embeddingStatus.running && embeddingStatus.progress.remaining > 0
  const isBackfillRunning = embeddingStatus?.running ?? false
  const backfillProgress = embeddingStatus?.progress

  return (
    <div className="space-y-4">
      {/* Header */}
      <div>
        <h2 className="text-2xl font-bold">{t("smartSearch.title")}</h2>
        <p className="text-muted-foreground">{t("smartSearch.description")}</p>
      </div>

      {/* Embedding status banner */}
      {embeddingStatus && !hasEmbeddings && !isBackfillRunning && (
        <div className="rounded-lg border border-yellow-500/50 bg-yellow-500/10 p-4">
          <div className="flex items-start gap-3">
            <AlertTriangle className="mt-0.5 h-5 w-5 shrink-0 text-yellow-600" />
            <div className="flex-1 space-y-1">
              <p className="text-sm font-medium text-yellow-700 dark:text-yellow-400">
                {t("smartSearch.noEmbeddings")}
              </p>
              <p className="text-xs text-muted-foreground">
                {t("smartSearch.configureHint")}
              </p>
            </div>
          </div>
        </div>
      )}

      {needsBackfill && hasEmbeddings && (
        <div className="rounded-lg border border-blue-500/50 bg-blue-500/10 p-4">
          <div className="flex items-center gap-3">
            <Zap className="h-5 w-5 shrink-0 text-blue-600" />
            <p className="flex-1 text-sm text-blue-700 dark:text-blue-400">
              {t("smartSearch.needsBackfill", { count: backfillProgress?.remaining ?? 0 })}
            </p>
            <Button size="sm" onClick={handleStartBackfill}>
              {t("smartSearch.startBackfill")}
            </Button>
          </div>
        </div>
      )}

      {isBackfillRunning && backfillProgress && (
        <div className="rounded-lg border border-blue-500/50 bg-blue-500/10 p-4">
          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-2">
                <Loader2 className="h-4 w-4 animate-spin text-blue-600" />
                <p className="text-sm font-medium text-blue-700 dark:text-blue-400">
                  {t("smartSearch.backfillRunning")}
                </p>
              </div>
              <Button size="sm" variant="outline" onClick={handleStopBackfill}>
                {t("smartSearch.stopBackfill")}
              </Button>
            </div>
            <div className="h-2 w-full overflow-hidden rounded-full bg-blue-200 dark:bg-blue-900">
              <div
                className="h-full bg-blue-600 transition-all"
                style={{
                  width: backfillProgress.total > 0
                    ? `${(backfillProgress.processed / backfillProgress.total) * 100}%`
                    : "0%",
                }}
              />
            </div>
            <p className="text-xs text-muted-foreground">
              {t("smartSearch.backfillProgress", {
                processed: backfillProgress.processed,
                total: backfillProgress.total,
              })}
            </p>
            {backfillProgress.lastError && (
              <p className="text-xs text-destructive">{backfillProgress.lastError}</p>
            )}
          </div>
        </div>
      )}

      {/* Search bar (stacks vertically below sm) */}
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
        <div className="relative w-full sm:flex-1">
          <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
          <Input
            value={inputValue}
            onChange={(e) => setInputValue(e.target.value)}
            placeholder={t("smartSearch.placeholder")}
            className="pl-9 pr-9"
          />
          {inputValue && (
            <button
              onClick={handleClear}
              className="absolute right-3 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground"
            >
              <X className="h-4 w-4" />
            </button>
          )}
        </div>
        <div className="flex items-center gap-1.5 sm:shrink-0">
          <span className="text-xs text-muted-foreground whitespace-nowrap">{t("smartSearch.limitLabel")}</span>
          <Input
            type="number"
            min={1}
            max={200}
            value={limit}
            onChange={(e) => {
              const val = parseInt(e.target.value, 10)
              if (!isNaN(val) && val > 0) {
                setLimit(val)
              }
            }}
            className="w-16 h-9 text-xs text-center"
          />
        </div>
      </div>

      {/* Error state */}
      {error && (
        <div className="rounded-lg border border-destructive/50 bg-destructive/10 p-4">
          <p className="text-sm text-destructive">{error}</p>
        </div>
      )}

      {/* Loading state */}
      {isLoading && (
        <div className="flex items-center justify-center py-12">
          <Loader2 className="h-8 w-8 animate-spin" />
          <span className="ml-2 text-muted-foreground">{t("smartSearch.searching")}</span>
        </div>
      )}

      {/* Results count */}
      {!isLoading && searched && total > 0 && (
        <p className="text-sm text-muted-foreground">
          {total === 1
            ? t("smartSearch.resultCountOne", { count: total })
            : t("smartSearch.resultCount", { count: total })}
          {query && <span> — "{query}"</span>}
        </p>
      )}

      {/* Empty state (searched but no results) */}
      {!isLoading && searched && total === 0 && !error && (
        <EmptyState
          size="md"
          icon={Search}
          title={t("smartSearch.empty")}
          description={t("smartSearch.emptyHint")}
        />
      )}

      {/* Initial empty state */}
      {!searched && !isLoading && (
        <EmptyState
          size="md"
          icon={Search}
          title={t("smartSearch.startTitle")}
          description={t("smartSearch.startHint")}
        />
      )}

      {/* Results grid */}
      {!isLoading && results.length > 0 && (
        <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6 gap-4">
          {results.map((result) => (
            <SmartSearchTile
              key={result.id}
              result={result}
              onClick={handleResultClick}
              onDownload={handleImageDownload}
              onDelete={handleImageDelete}
              selected={selectedIds.has(result.id)}
              selectionModeActive={selectedIds.size > 0}
              onSelectToggle={handleToggleSelection}
            />
          ))}
        </div>
      )}

      {/* Lightbox */}
      <UnifiedLightbox
        imagePath={selectedImage}
        initialMode="exif"
        onClose={() => setSelectedImage(null)}
      />

      {/* Single delete confirmation dialog */}
      <DeleteConfirmDialog
        fileName={deleteConfirm?.fileName}
        open={!!deleteConfirm}
        onCancel={() => setDeleteConfirm(null)}
        onConfirm={handleConfirmDelete}
        loading={singleDelete.isDeleting}
      />

      {/* Bulk delete dialog */}
      <DeleteFilesDialog
        count={bulkDeleteResults?.length ?? 0}
        open={!!bulkDeleteResults}
        onCancel={() => setBulkDeleteResults(null)}
        onConfirm={handleConfirmBulkDelete}
        useTrash={bulkUseTrash}
        onUseTrashChange={setBulkUseTrash}
        trashDir={trashDir}
        loading={bulkDelete.isDeleting}
        idSuffix="-smart"
      />

      {/* Permanent delete confirmation (shown when trash is disabled) */}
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

      {/* Bulk move dialog — conditionally mounted to avoid Radix Dialog controlled-state issue (React error #185) */}
      {moveDialogOpen && (
        <BulkMoveDialog
          count={selectedIds.size}
          open={true}
          onCancel={() => setMoveDialogOpen(false)}
          onConfirm={handleConfirmMove}
          loading={isMoving}
        />
      )}
    </div>
  )
}
