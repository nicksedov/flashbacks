import { useCallback, useEffect, useRef, useState } from "react"
import { toast } from "sonner"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { ScheduleEditor } from "@/components/ui/schedule-editor"
import { SyncHistoryDialog } from "@/components/settings/SyncHistoryDialog"
import { fetchSettings, updateSettings, fetchSyncStatus } from "@/api/endpoints"
import { useTranslation } from "@/i18n"
import { formatDateTime } from "@/lib/format"
import { daysToString, parseDaysString } from "@/lib/schedule"
import { Clock, History, Loader2 } from "lucide-react"
import type { SyncStatusResponse } from "@/types"

/**
 * Daily sync schedule card. Moved from the General settings tab to the
 * Analysis Tools tab: it configures the weekday/time window of the daily
 * gallery sync and shows the live sync status with the history dialog.
 */
export function SyncScheduleCard() {
  const { t } = useTranslation()

  const [syncDays, setSyncDays] = useState<boolean[]>([false, true, true, true, true, true, false]) // index 0=Sun,1=Mon..6=Sat
  const [dailySyncHour, setDailySyncHour] = useState(3)
  const [dailySyncMinute, setDailySyncMinute] = useState(30)
  const [syncTimezoneOffset, setSyncTimezoneOffset] = useState(new Date().getTimezoneOffset())
  const [isSavingSchedule, setIsSavingSchedule] = useState(false)
  const [syncStatus, setSyncStatus] = useState<SyncStatusResponse | null>(null)
  const [syncHistoryOpen, setSyncHistoryOpen] = useState(false)

  // Load the saved schedule from the app settings.
  useEffect(() => {
    fetchSettings().then((settings) => {
      setSyncDays(parseDaysString(settings.syncDays ?? "1,2,3,4,5"))
      setDailySyncHour(settings.dailySyncHour ?? 3)
      setDailySyncMinute(settings.dailySyncMinute ?? 30)
      if (settings.syncTimezoneOffset !== undefined) {
        setSyncTimezoneOffset(settings.syncTimezoneOffset)
      }
    }).catch(() => {
      // Use local state values
    })
  }, [])

  // Poll sync status — fast (1s) during sync, slow (30s) when idle.
  // Uses a ref to avoid restarting the timer when the in-progress flag
  // transitions from undefined (initial null) to false on first fetch.
  const syncInProgressRef = useRef<boolean | undefined>(undefined)
  useEffect(() => {
    const inProgress = syncStatus?.syncInProgress ?? false
    if (syncInProgressRef.current === inProgress) return // no actual change, skip
    syncInProgressRef.current = inProgress

    const interval = inProgress ? 3000 : 30000
    const load = () => fetchSyncStatus().then(setSyncStatus).catch(() => {})
    load()
    const timer = setInterval(load, interval)
    return () => clearInterval(timer)
  }, [syncStatus?.syncInProgress])

  const handleSaveSchedule = useCallback(async () => {
    setIsSavingSchedule(true)
    try {
      await updateSettings({
        syncDays: daysToString(syncDays),
        dailySyncHour,
        dailySyncMinute,
        syncTimezoneOffset,
      })
      toast.success(t("settings.dailySync.saved"))
      // Refresh status after saving
      fetchSyncStatus().then(setSyncStatus).catch(() => {})
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("settings.dailySync.saveFailed"))
    } finally {
      setIsSavingSchedule(false)
    }
  }, [syncDays, dailySyncHour, dailySyncMinute, syncTimezoneOffset, t])

  const toggleDay = useCallback((dayIndex: number) => {
    setSyncDays((prev) => {
      const next = [...prev]
      next[dayIndex] = !next[dayIndex]
      return next
    })
  }, [])

  return (
    <>
      <Card>
        <CardHeader>
          <CardTitle>{t("settings.dailySync.title")}</CardTitle>
          <CardDescription>{t("settings.dailySync.description")}</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <details data-slot="sync-schedule-details" className="rounded-lg bg-muted p-3 text-sm text-muted-foreground">
            <summary className="cursor-pointer font-medium text-foreground">
              {t("settings.dailySync.howItWorks")}
            </summary>
            <div className="mt-2 space-y-3">
              <div>
                <div className="font-medium text-foreground">{t("settings.dailySync.stepsTitle")}</div>
                <ol className="mt-1 list-decimal space-y-1 pl-5">
                  <li>{t("settings.dailySync.stepScan")}</li>
                  <li>{t("settings.dailySync.stepCompare")}</li>
                  <li>{t("settings.dailySync.stepProcess")}</li>
                  <li>{t("settings.dailySync.stepCleanup")}</li>
                  <li>{t("settings.dailySync.stepRecord")}</li>
                </ol>
              </div>
              <div>
                <div className="font-medium text-foreground">{t("settings.dailySync.changesTitle")}</div>
                <ul className="mt-1 list-disc space-y-1 pl-5">
                  <li>
                    <span className="font-medium text-foreground">{t("settings.dailySync.changeNew")}:</span>{" "}
                    {t("settings.dailySync.changeNewDetail")}
                  </li>
                  <li>
                    <span className="font-medium text-foreground">{t("settings.dailySync.changeModified")}:</span>{" "}
                    {t("settings.dailySync.changeModifiedDetail")}
                  </li>
                  <li>
                    <span className="font-medium text-foreground">{t("settings.dailySync.changeMoved")}:</span>{" "}
                    {t("settings.dailySync.changeMovedDetail")}
                  </li>
                  <li>
                    <span className="font-medium text-foreground">{t("settings.dailySync.changeDeleted")}:</span>{" "}
                    {t("settings.dailySync.changeDeletedDetail")}
                  </li>
                  <li>
                    <span className="font-medium text-foreground">{t("settings.dailySync.changeUnchanged")}:</span>{" "}
                    {t("settings.dailySync.changeUnchangedDetail")}
                  </li>
                </ul>
              </div>
            </div>
          </details>

          <ScheduleEditor
            mode="at"
            idPrefix="sync"
            days={syncDays}
            onToggleDay={toggleDay}
            hour={dailySyncHour}
            minute={dailySyncMinute}
            onHourChange={setDailySyncHour}
            onMinuteChange={setDailySyncMinute}
            action={
              <Button
                onClick={handleSaveSchedule}
                disabled={isSavingSchedule}
              >
                {isSavingSchedule ? t("common.saving") : t("common.save")}
              </Button>
            }
          />

          {/* Sync Status */}
          <div className="rounded-lg bg-muted p-3 space-y-2">
            <div className="flex items-center gap-2 text-sm font-medium">
              <Clock className="h-4 w-4" />
              {t("settings.dailySync.status")}
              {syncStatus?.syncInProgress && (
                <span className="inline-flex items-center gap-1 rounded-full bg-blue-100 px-2 py-0.5 text-xs font-medium text-blue-800 dark:bg-blue-900 dark:text-blue-200">
                  <Loader2 className="h-3 w-3 animate-spin" />
                  {t("settings.dailySync.statusRunning")}
                </span>
              )}
            </div>

            {/* Progress bar during sync */}
            {syncStatus?.syncInProgress && syncStatus.totalFiles > 0 && (
              <div className="space-y-1">
                <div className="h-2 w-full rounded-full bg-muted">
                  <div
                    className="h-2 rounded-full bg-blue-500 transition-all duration-300"
                    style={{ width: `${Math.round((syncStatus.processedFiles / syncStatus.totalFiles) * 100)}%` }}
                  />
                </div>
                <p className="text-xs text-muted-foreground">
                  {t("settings.dailySync.syncProgress", {
                    processed: syncStatus.processedFiles,
                    total: syncStatus.totalFiles,
                  })}
                </p>
              </div>
            )}

            <div className="grid grid-cols-2 gap-x-4 gap-y-1 text-sm text-muted-foreground">
              <div>
                <span className="font-medium text-foreground">{t("settings.dailySync.lastRun")}: </span>
                {syncStatus?.lastSyncAt
                  ? formatDateTime(syncStatus.lastSyncAt)
                  : t("settings.dailySync.lastRunNever")}
              </div>
              <div>
                <span className="font-medium text-foreground">{t("settings.dailySync.nextRun")}: </span>
                {syncStatus?.syncInProgress
                  ? t("settings.dailySync.statusRunning")
                  : syncStatus?.nextRunAt
                    ? formatDateTime(syncStatus.nextRunAt)
                    : "—"}
              </div>
              {/* Show stats when sync is in progress or after last sync completed */}
              {(syncStatus?.syncInProgress || syncStatus?.lastSyncAt) && (
                <div className="col-span-2">
                  {t("settings.dailySync.lastStats", {
                    newFiles: syncStatus.lastSyncNew,
                    updatedFiles: syncStatus.lastSyncUpdated,
                    deletedFiles: syncStatus.lastSyncDeleted,
                    thumbnails: syncStatus.lastSyncThumbnails,
                  })}
                </div>
              )}
            </div>

            {/* View History button */}
            <Button
              variant="outline"
              size="sm"
              className="w-full mt-2"
              onClick={() => setSyncHistoryOpen(true)}
            >
              <History className="h-4 w-4 mr-1.5" />
              {t("settings.dailySync.viewHistory")}
            </Button>
          </div>
        </CardContent>
      </Card>

      <SyncHistoryDialog open={syncHistoryOpen} onOpenChange={setSyncHistoryOpen} />
    </>
  )
}