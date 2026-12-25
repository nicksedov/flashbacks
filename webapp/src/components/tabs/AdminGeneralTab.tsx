import { useCallback, useEffect, useState } from "react"
import { toast } from "sonner"
import { Button } from "@/components/ui/button"
import { ConfirmDialog } from "@/components/ui/confirm-dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { AddFolderForm } from "@/components/settings/AddFolderForm"
import { FolderList } from "@/components/settings/FolderList"
import { ScanProgressBanner } from "@/components/ScanProgressBanner"
import { useGalleryFolders } from "@/hooks/useGalleryFolders"
import { useScanStatus } from "@/hooks/useScanStatus"
import { fetchTrashInfo, cleanTrash, fetchSettings, updateSettings, fetchThumbnailCacheStats, enableThumbnailCache, disableThumbnailCache, invalidateAllThumbnails, triggerScan, triggerFastScan } from "@/api/endpoints"
import { useSettings } from "@/providers/useSettings"
import { RefreshCw, Trash2, Loader2, Zap, DatabaseZap, DatabaseBackup, Database } from "lucide-react"
import { useTranslation, type TranslationKey } from "@/i18n"

export function AdminGeneralTab() {
  const { folders, isLoading, add, remove, refetch } = useGalleryFolders()
  const { status, startPolling, setOnScanComplete } = useScanStatus()
  const { trashDir, setTrashDir } = useSettings()
  const { t } = useTranslation()

  const [trashInput, setTrashInput] = useState(trashDir)
  const [trashFileCount, setTrashFileCount] = useState(0)
  const [trashTotalSize, setTrashTotalSize] = useState("")
  const [isCleaning, setIsCleaning] = useState(false)
  const [isSavingTrash, setIsSavingTrash] = useState(false)

  // EXIF Backup Directory state
  const [exifBackupDir, setExifBackupDir] = useState("")
  const [exifBackupInput, setExifBackupInput] = useState("")
  const [isSavingExifBackup, setIsSavingExifBackup] = useState(false)

  // Thumbnail Cache Settings state
  const [thumbnailCacheStats, setThumbnailCacheStats] = useState<{ enabled: boolean; cacheDir: string; totalFiles: number; totalSize: number } | null>(null)
  const [isThumbnailLoading, setIsThumbnailLoading] = useState(false)
  const [isSavingThumbnailCache, setIsSavingThumbnailCache] = useState(false)
  const [thumbnailCachePath, setThumbnailCachePath] = useState("")
  const [clearCacheConfirmOpen, setClearCacheConfirmOpen] = useState(false)
  const [cleanTrashConfirmOpen, setCleanTrashConfirmOpen] = useState(false)

  const loadTrashInfo = useCallback(() => {
    fetchTrashInfo()
      .then((info) => {
        setTrashFileCount(info.fileCount)
        setTrashTotalSize(info.totalSizeHuman)
      })
      .catch(() => {
        setTrashFileCount(0)
        setTrashTotalSize("")
      })
  }, [])

  const loadThumbnailCacheStats = useCallback(async (skipPathUpdate = false) => {
    try {
      setIsThumbnailLoading(true)
      const stats = await fetchThumbnailCacheStats()
      setThumbnailCacheStats(stats)
      if (!skipPathUpdate) {
        setThumbnailCachePath(stats.cacheDir || "")
      }
    } catch {
      setThumbnailCacheStats(null)
    } finally {
      setIsThumbnailLoading(false)
    }
  }, [])

  // Load app settings to sync trashDir and thumbnailCachePath
  useEffect(() => {
    fetchSettings().then((settings) => {
      setTrashInput(settings.trashDir || "")
      setTrashDir(settings.trashDir || "")
      setExifBackupDir(settings.exifBackupDir || "")
      setExifBackupInput(settings.exifBackupDir || "")
      setThumbnailCachePath(settings.thumbnailCachePath || "")
    }).catch(() => {
      // Use local state values
    })
  }, [setTrashDir])

  useEffect(() => {
    loadTrashInfo()

    // Inline the initial thumbnail cache stats load to avoid calling
    // loadThumbnailCacheStats() (which sets isThumbnailLoading synchronously)
    // from within an effect body — React discourages synchronous setState in effects
    // as it triggers cascading renders. The loadThumbnailCacheStats callback itself
    // remains available for event-driven callers (button clicks, save handlers).
    const loadCacheStats = async () => {
      try {
        const stats = await fetchThumbnailCacheStats()
        setThumbnailCacheStats(stats)
        setThumbnailCachePath(stats.cacheDir || "")
      } catch {
        setThumbnailCacheStats(null)
      }
    }
    loadCacheStats()
  }, [loadTrashInfo])

  // Thumbnail Cache handlers
  const handleSaveThumbnailCachePath = useCallback(async () => {
    setIsSavingThumbnailCache(true)
    try {
      const result = await updateSettings({ thumbnailCachePath: thumbnailCachePath.trim() })
      setThumbnailCachePath(result.thumbnailCachePath || "")
      toast.success(t("adminPanel.thumbnailCache.saved"))
      // Refresh stats without overwriting the path — the saved value is authoritative
      loadThumbnailCacheStats(true)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("adminPanel.thumbnailCache.saveFailed"))
    } finally {
      setIsSavingThumbnailCache(false)
    }
  }, [thumbnailCachePath, setThumbnailCachePath, loadThumbnailCacheStats, t])

  const handleEnableThumbnailCache = useCallback(async () => {
    try {
      await enableThumbnailCache()
      toast.success(t("adminPanel.thumbnailCache.enabled"))
      loadThumbnailCacheStats()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("adminPanel.thumbnailCache.enableFailed"))
    }
  }, [loadThumbnailCacheStats, t])

  const handleDisableThumbnailCache = useCallback(async () => {
    try {
      await disableThumbnailCache()
      toast.success(t("adminPanel.thumbnailCache.disabled"))
      loadThumbnailCacheStats()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("adminPanel.thumbnailCache.disableFailed"))
    }
  }, [loadThumbnailCacheStats, t])

  const handleClearThumbnailCache = useCallback(() => {
    if (!thumbnailCacheStats?.totalFiles) return
    setClearCacheConfirmOpen(true)
  }, [thumbnailCacheStats])

  const executeClearThumbnailCache = useCallback(async () => {
    setClearCacheConfirmOpen(false)
    try {
      await invalidateAllThumbnails()
      toast.success(t("adminPanel.thumbnailCache.cleared"))
      loadThumbnailCacheStats()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("adminPanel.thumbnailCache.clearFailed"))
    }
  }, [loadThumbnailCacheStats, t])

  const handleSaveTrashDir = useCallback(async () => {
    setIsSavingTrash(true)
    try {
      const result = await updateSettings({ trashDir: trashInput.trim() })
      setTrashDir(result.trashDir)
      setTrashInput(result.trashDir)
      toast.success(t("trash.saved"))
      loadTrashInfo()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("trash.saveFailed"))
    } finally {
      setIsSavingTrash(false)
    }
  }, [trashInput, setTrashDir, loadTrashInfo, t])

  const handleSaveExifBackupDir = useCallback(async () => {
    setIsSavingExifBackup(true)
    try {
      const result = await updateSettings({ exifBackupDir: exifBackupInput.trim() })
      setExifBackupDir(result.exifBackupDir)
      setExifBackupInput(result.exifBackupDir)
      toast.success(t("exifBackup.saved"))
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("exifBackup.saveFailed"))
    } finally {
      setIsSavingExifBackup(false)
    }
  }, [exifBackupInput, t])

  const handleCleanTrash = useCallback(() => {
    if (trashFileCount === 0) return
    setCleanTrashConfirmOpen(true)
  }, [trashFileCount])

  const executeCleanTrash = useCallback(async () => {
    setCleanTrashConfirmOpen(false)
    setIsCleaning(true)
    try {
      const result = await cleanTrash()
      toast.success(t("trash.cleanSuccess", { deleted: result.deleted }))
      loadTrashInfo()
    } catch {
      toast.error(t("trash.cleanFailed"))
    } finally {
      setIsCleaning(false)
    }
  }, [loadTrashInfo, t])

  const handleAdd = useCallback(
    async (path: string) => {
      try {
        const result = await add(path)
        const message = result.message as string
        toast.success(message.includes(".") ? t(message as TranslationKey) : message)
        if (result.scanStarted) {
          setOnScanComplete(() => {
            refetch()
            toast.success(t("settings.toastScanComplete"))
          })
          startPolling()
        }
      } catch (err) {
        toast.error(err instanceof Error ? err.message : t("settings.toastAddFailed"))
      }
    },
    [add, startPolling, setOnScanComplete, refetch, t]
  )

  const handleRemove = useCallback(
    async (id: number) => {
      try {
        const result = await remove(id)
        const message = result.message as string
        toast.success(t("settings.toastFilesRemoved", { message: message.includes(".") ? t(message as TranslationKey) : message, count: result.filesRemoved }))
      } catch (err) {
        toast.error(err instanceof Error ? err.message : t("settings.toastRemoveFailed"))
      }
    },
    [remove, t]
  )

  const handleRescanAll = useCallback(async () => {
    if (folders.length === 0) {
      toast.error(t("settings.toastNoFolders"))
      return
    }
    try {
      await triggerScan()
      toast.success(t("settings.toastRescanStarted"))
      setOnScanComplete(() => {
        refetch()
        toast.success(t("settings.toastRescanComplete"))
      })
      startPolling()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("settings.toastRescanFailed"))
    }
  }, [folders.length, startPolling, setOnScanComplete, refetch, t])

  const handleFastRescanAll = useCallback(async () => {
    if (folders.length === 0) {
      toast.error(t("settings.toastNoFolders"))
      return
    }
    try {
      const result = await triggerFastScan()
      toast.success(t("settings.toastFastScanStarted"))
      setOnScanComplete(() => {
        refetch()
        const statsMsg = [
          t("settings.fastScanStats", { unchanged: result.unchanged }),
          t("settings.fastScanModified", { modified: result.modified }),
          t("settings.fastScanCreated", { created: result.created }),
          t("settings.fastScanDeleted", { deleted: result.deleted }),
        ].join(", ")
        toast.success(t("settings.toastFastScanComplete") + " (" + statsMsg + ")")
      })
      startPolling()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("settings.toastRescanFailed"))
    }
  }, [folders.length, startPolling, setOnScanComplete, refetch, t])

  return (
    <div className="space-y-6">
      {/* Gallery Folder Management */}
      <Card>
        <CardHeader>
          <CardTitle>{t("settings.galleryFolders")}</CardTitle>
          <CardDescription>{t("settings.galleryFoldersDescription")}</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <ScanProgressBanner status={status} />

          {/* Primary add action + secondary scan actions share one row. */}
          <div className="flex flex-wrap items-center gap-2">
            <AddFolderForm onAdd={handleAdd} disabled={status.scanning} />
            <Button
              variant="outline"
              size="sm"
              onClick={handleFastRescanAll}
              disabled={status.scanning || folders.length === 0}
            >
              <Zap className={`mr-1.5 h-3.5 w-3.5 ${status.scanning ? "animate-spin" : ""}`} />
              {t("settings.fastScanChanges")}
            </Button>
            <Button
              variant="outline"
              size="sm"
              onClick={handleRescanAll}
              disabled={status.scanning || folders.length === 0}
            >
              <RefreshCw className={`mr-1.5 h-3.5 w-3.5 ${status.scanning ? "animate-spin" : ""}`} />
              {t("settings.rescanAll")}
            </Button>
          </div>

          <h3 className="text-sm font-medium text-muted-foreground">
            {folders.length === 1
              ? t("settings.folderCountOne", { count: folders.length })
              : t("settings.folderCount", { count: folders.length })}
          </h3>

          <FolderList
            folders={folders}
            onRemove={handleRemove}
            isLoading={isLoading}
          />
        </CardContent>
      </Card>

      {/* Trash Settings */}
      <Card>
        <CardHeader>
          <CardTitle>{t("trash.title")}</CardTitle>
          <CardDescription>{t("trash.description")}</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="trash-dir-input">{t("trash.dirLabel")}</Label>
            <div className="flex flex-col gap-2 sm:flex-row">
              <Input
                id="trash-dir-input"
                placeholder={t("trash.dirPlaceholder")}
                value={trashInput}
                onChange={(e) => setTrashInput(e.target.value)}
                className="w-full min-w-0 flex-1"
              />
              <Button
                onClick={handleSaveTrashDir}
                disabled={isSavingTrash || trashInput === trashDir}
                size="default"
              >
                {isSavingTrash ? t("trash.saving") : t("trash.save")}
              </Button>
            </div>
          </div>

          <div className="flex items-center justify-between rounded-lg bg-muted p-3">
            <div className="flex items-center gap-2 text-sm text-muted-foreground">
              <Trash2 className="h-4 w-4" />
              {!trashDir ? (
                <span>{t("trash.notConfigured")}</span>
              ) : trashFileCount === 0 ? (
                <span>{t("trash.empty")}</span>
              ) : (
                <span>{t("trash.fileCountWithSize", { count: trashFileCount, size: trashTotalSize })}</span>
              )}
            </div>
            <Button
              variant="outline"
              size="sm"
              onClick={handleCleanTrash}
              disabled={isCleaning || trashFileCount === 0 || !trashDir}
            >
              {isCleaning ? t("trash.cleaning") : t("trash.cleanButton")}
            </Button>
          </div>
        </CardContent>
      </Card>

      {/* EXIF Backup Settings */}
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2">
            <DatabaseBackup className="h-5 w-5" />
            {t("exifBackup.title")}
          </CardTitle>
          <CardDescription>{t("exifBackup.description")}</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="exif-backup-dir-input">{t("exifBackup.dirLabel")}</Label>
            <div className="flex flex-col gap-2 sm:flex-row">
              <Input
                id="exif-backup-dir-input"
                placeholder={t("exifBackup.dirPlaceholder")}
                value={exifBackupInput}
                onChange={(e) => setExifBackupInput(e.target.value)}
                className="w-full min-w-0 flex-1"
              />
              <Button
                onClick={handleSaveExifBackupDir}
                disabled={isSavingExifBackup || exifBackupInput === exifBackupDir}
                size="default"
              >
                {isSavingExifBackup ? t("exifBackup.saving") : t("exifBackup.save")}
              </Button>
            </div>
          </div>

          {!exifBackupDir && (
            <div className="flex items-center gap-2 text-sm text-muted-foreground">
              <DatabaseBackup className="h-4 w-4" />
              <span>{t("exifBackup.notConfigured")}</span>
            </div>
          )}
        </CardContent>
      </Card>

      {/* Thumbnail Cache Settings */}
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2">
            <DatabaseZap className="h-5 w-5" />
            {t("adminPanel.thumbnailCache.title")}
          </CardTitle>
          <CardDescription>{t("adminPanel.thumbnailCache.description")}</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          {/* Cache Status */}
          <div className="flex items-center justify-between rounded-lg bg-muted p-3">
            <div className="space-y-1">
              <div className="text-sm font-medium">{t("adminPanel.thumbnailCache.status")}</div>
              {isThumbnailLoading ? (
                <div className="flex items-center gap-2 text-sm text-muted-foreground">
                  <Loader2 className="h-4 w-4 animate-spin" />
                  {t("common.loading")}
                </div>
              ) : thumbnailCacheStats ? (
                <div className="space-y-1">
                  <div className="flex items-center gap-2 text-sm">
                    <span
                      className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium ${
                        thumbnailCacheStats.enabled
                          ? "bg-green-100 text-green-800 dark:bg-green-900 dark:text-green-200"
                          : "bg-red-100 text-red-800 dark:bg-red-900 dark:text-red-200"
                      }`}
                    >
                      {thumbnailCacheStats.enabled
                        ? t("adminPanel.thumbnailCache.enabled")
                        : t("adminPanel.thumbnailCache.disabled")}
                    </span>
                  </div>
                  <p className="text-xs text-muted-foreground">
                    {t("adminPanel.thumbnailCache.stats", {
                      files: thumbnailCacheStats.totalFiles,
                      size: thumbnailCacheStats.totalSize,
                    })}
                  </p>
                </div>
              ) : (
                <div className="text-sm text-muted-foreground">{t("adminPanel.thumbnailCache.notConfigured")}</div>
              )}
            </div>
            <Button
              variant="outline"
              size="sm"
              onClick={() => loadThumbnailCacheStats()}
              disabled={isThumbnailLoading}
            >
              {isThumbnailLoading ? <Loader2 className="h-4 w-4 animate-spin" /> : <RefreshCw className="h-4 w-4" />}
            </Button>
          </div>

          {/* Cache Path */}
          <div className="space-y-2">
            <Label htmlFor="thumbnail-cache-path">
              {t("adminPanel.thumbnailCache.pathLabel")}
            </Label>
            <div className="flex flex-col gap-2 sm:flex-row">
              <Input
                id="thumbnail-cache-path"
                placeholder={t("adminPanel.thumbnailCache.pathPlaceholder")}
                value={thumbnailCachePath}
                onChange={(e) => setThumbnailCachePath(e.target.value)}
                className="w-full min-w-0 flex-1"
              />
              <Button
                onClick={handleSaveThumbnailCachePath}
                disabled={isSavingThumbnailCache || thumbnailCachePath === (thumbnailCacheStats?.cacheDir || "")}
                size="default"
              >
                {isSavingThumbnailCache ? t("common.saving") : t("common.save")}
              </Button>
            </div>
          </div>

          {/* Cache Actions */}
          <div className="flex flex-wrap gap-2">
            <Button
              variant="outline"
              size="sm"
              onClick={handleClearThumbnailCache}
              disabled={thumbnailCacheStats?.enabled !== true || thumbnailCacheStats.totalFiles === 0}
            >
              <Trash2 className="mr-1.5 h-3.5 w-3.5" />
              {t("adminPanel.thumbnailCache.clearButton")}
            </Button>
            <Button
              variant="outline"
              size="sm"
              onClick={handleEnableThumbnailCache}
              disabled={thumbnailCacheStats?.enabled === true}
            >
              <DatabaseBackup className="mr-1.5 h-3.5 w-3.5" />
              {t("adminPanel.thumbnailCache.enableButton")}
            </Button>
            <Button
              variant="outline"
              size="sm"
              onClick={handleDisableThumbnailCache}
              disabled={thumbnailCacheStats?.enabled !== true}
            >
              <Database className="mr-1.5 h-3.5 w-3.5" />
              {t("adminPanel.thumbnailCache.disableButton")}
            </Button>
          </div>
        </CardContent>
      </Card>

      <ConfirmDialog
        open={clearCacheConfirmOpen}
        onOpenChange={(open) => setClearCacheConfirmOpen(open)}
        title={t("adminPanel.thumbnailCache.clearButton")}
        description={thumbnailCacheStats ? t("adminPanel.thumbnailCache.clearConfirm", { count: thumbnailCacheStats.totalFiles }) : ""}
        confirmLabel={t("common.delete")}
        cancelLabel={t("common.cancel")}
        onConfirm={() => void executeClearThumbnailCache()}
        destructive
      />

      <ConfirmDialog
        open={cleanTrashConfirmOpen}
        onOpenChange={(open) => !isCleaning && setCleanTrashConfirmOpen(open)}
        title={t("trash.cleanButton")}
        description={t("trash.cleanConfirm", { count: trashFileCount })}
        confirmLabel={isCleaning ? t("trash.cleaning") : t("trash.cleanButton")}
        cancelLabel={t("common.cancel")}
        onConfirm={() => void executeCleanTrash()}
        loading={isCleaning}
        destructive
      />
    </div>
  )
}
