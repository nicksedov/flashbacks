import { useCallback, useEffect, useState } from "react"
import { toast } from "sonner"
import { fetchTagScanStatus, pauseTagScan, resumeTagScan, updateLlmSettings } from "@/api/endpoints"
import { useTranslation } from "@/i18n"
import { daysToString, parseDaysString } from "@/lib/schedule"
import type { LlmSettingsResponse, TagScanStatusResponse } from "@/types"

/** Schedule form, live status and pause/resume controls of the tagging job. */
export function useTagScan() {
  const { t } = useTranslation()

  const [tagScanEnabled, setTagScanEnabled] = useState(false)
  const [tagScanDays, setTagScanDays] = useState<boolean[]>([false, true, true, true, true, true, false]) // index 0=Sun,1=Mon..6=Sat
  const [tagScanStartHour, setTagScanStartHour] = useState(23)
  const [tagScanStartMinute, setTagScanStartMinute] = useState(0)
  const [tagScanEndHour, setTagScanEndHour] = useState(7)
  const [tagScanEndMinute, setTagScanEndMinute] = useState(0)
  const [tagScanStatus, setTagScanStatus] = useState<TagScanStatusResponse | null>(null)
  const [isTagScanSaving, setIsTagScanSaving] = useState(false)
  const [isTagScanPausing, setIsTagScanPausing] = useState(false)
  const [tagScanFormDirty, setTagScanFormDirty] = useState(false)

  const loadTagScanStatus = useCallback(async () => {
    try { const s = await fetchTagScanStatus(); setTagScanStatus(s) } catch { setTagScanStatus(null) }
  }, [])

  // Seed the schedule form from the freshly loaded LLM settings.
  const initFromSettings = useCallback((s: LlmSettingsResponse) => {
    setTagScanEnabled(s.tagScan?.enabled ?? false)
    setTagScanDays(parseDaysString(s.tagScan?.days ?? "1,2,3,4,5"))
    setTagScanStartHour(s.tagScan?.startHour ?? 23)
    setTagScanStartMinute(s.tagScan?.startMinute ?? 0)
    setTagScanEndHour(s.tagScan?.endHour ?? 7)
    setTagScanEndMinute(s.tagScan?.endMinute ?? 0)
  }, [])

  // Poll tag scan status
  useEffect(() => {
    let cancelled = false; let timeoutId: ReturnType<typeof setTimeout> | null = null
    const scheduleNext = async () => {
      if (cancelled) return
      try { const s = await fetchTagScanStatus(); if (!cancelled) { setTagScanStatus(s); const d = s?.running && !s?.paused ? 10000 : 30000; timeoutId = setTimeout(scheduleNext, d) } }
      catch { if (!cancelled) { setTagScanStatus(null); timeoutId = setTimeout(scheduleNext, 30000) } }
    }
    scheduleNext()
    return () => { cancelled = true; if (timeoutId) clearTimeout(timeoutId) }
  }, [])

  const handleSaveTagScanSchedule = useCallback(async () => {
    setIsTagScanSaving(true)
    try {
      await updateLlmSettings({ tagScanEnabled, tagScanDays: daysToString(tagScanDays), tagScanStartHour, tagScanStartMinute, tagScanEndHour, tagScanEndMinute, tagScanTimezoneOffset: new Date().getTimezoneOffset() })
      toast.success(t("tagScan.saved"))
      setTagScanFormDirty(false); await loadTagScanStatus()
    } catch (err) { toast.error(err instanceof Error ? err.message : t("tagScan.saveFailed")) }
    finally { setIsTagScanSaving(false) }
  }, [tagScanEnabled, tagScanDays, tagScanStartHour, tagScanStartMinute, tagScanEndHour, tagScanEndMinute, loadTagScanStatus, t])

  const toggleTagScanDay = useCallback((dayIndex: number) => {
    setTagScanDays(prev => {
      const next = [...prev]
      next[dayIndex] = !next[dayIndex]
      return next
    })
    setTagScanFormDirty(true)
  }, [])

  const handleTagScanFieldChange = useCallback((field: string, value: string | boolean | number) => {
    switch (field) {
      case "tagScanEnabled": setTagScanEnabled(value as boolean); break
      case "tagScanStartHour": setTagScanStartHour(value as number); break
      case "tagScanStartMinute": setTagScanStartMinute(value as number); break
      case "tagScanEndHour": setTagScanEndHour(value as number); break
      case "tagScanEndMinute": setTagScanEndMinute(value as number); break
    }
    setTagScanFormDirty(true)
  }, [])

  const handlePauseTagScan = useCallback(async () => {
    setIsTagScanPausing(true)
    try { await pauseTagScan(); toast.info(t("periodicJob.paused")); await loadTagScanStatus() }
    catch (err) { toast.error(err instanceof Error ? err.message : t("tagScan.pauseFailed")) }
    finally { setIsTagScanPausing(false) }
  }, [loadTagScanStatus, t])

  const handleResumeTagScan = useCallback(async () => {
    setIsTagScanPausing(true)
    try { await resumeTagScan(); toast.info(t("tagScan.resumed")); await loadTagScanStatus() }
    catch (err) { toast.error(err instanceof Error ? err.message : t("tagScan.resumeFailed")) }
    finally { setIsTagScanPausing(false) }
  }, [loadTagScanStatus, t])

  return {
    tagScanEnabled,
    tagScanDays,
    tagScanStartHour,
    tagScanStartMinute,
    tagScanEndHour,
    tagScanEndMinute,
    tagScanStatus,
    isTagScanSaving,
    isTagScanPausing,
    tagScanFormDirty,
    initFromSettings,
    loadTagScanStatus,
    handleSaveTagScanSchedule,
    toggleTagScanDay,
    handleTagScanFieldChange,
    handlePauseTagScan,
    handleResumeTagScan,
  }
}

/** State and actions bundle returned by {@link useTagScan}. */
export type UseTagScanResult = ReturnType<typeof useTagScan>