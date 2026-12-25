import { useCallback, useEffect, useState } from "react"
import { toast } from "sonner"
import { fetchFacesStatus, startFaces, stopFaces, updateLlmSettings } from "@/api/endpoints"
import { useTranslation } from "@/i18n"
import { daysToString, parseDaysString } from "@/lib/schedule"
import type { FaceStatusResponse, LlmSettingsResponse } from "@/types"

/** Schedule form, live status and start/stop controls of face recognition. */
export function useFaceRecognition() {
  const { t } = useTranslation()

  const [faceEnabled, setFaceEnabled] = useState(false)
  const [faceDays, setFaceDays] = useState<boolean[]>([false, true, true, true, true, true, false])
  const [faceStartHour, setFaceStartHour] = useState(22)
  const [faceStartMinute, setFaceStartMinute] = useState(0)
  const [faceEndHour, setFaceEndHour] = useState(7)
  const [faceEndMinute, setFaceEndMinute] = useState(0)
  const [faceStatus, setFaceStatus] = useState<FaceStatusResponse | null>(null)
  const [isFaceSaving, setIsFaceSaving] = useState(false)
  const [isFaceStarting, setIsFaceStarting] = useState(false)
  const [faceFormDirty, setFaceFormDirty] = useState(false)

  const loadFaceStatus = useCallback(async () => {
    try { const s = await fetchFacesStatus(); setFaceStatus(s) } catch { setFaceStatus(null) }
  }, [])

  // Seed the schedule form from the freshly loaded LLM settings.
  const initFromSettings = useCallback((s: LlmSettingsResponse) => {
    setFaceEnabled(s.faceRecognition?.enabled ?? false)
    setFaceDays(parseDaysString(s.faceRecognition?.days ?? "1,2,3,4,5"))
    setFaceStartHour(s.faceRecognition?.startHour ?? 22)
    setFaceStartMinute(s.faceRecognition?.startMinute ?? 0)
    setFaceEndHour(s.faceRecognition?.endHour ?? 7)
    setFaceEndMinute(s.faceRecognition?.endMinute ?? 0)
  }, [])

  // Initial status fetch (mirrors loadFaceStatus, kept effect-local so the
  // setState calls happen after the await).
  useEffect(() => {
    let cancelled = false
    const load = async () => {
      try { const s = await fetchFacesStatus(); if (!cancelled) setFaceStatus(s) }
      catch { if (!cancelled) setFaceStatus(null) }
    }
    void load()
    return () => { cancelled = true }
  }, [])

  const handleSaveFaceSchedule = useCallback(async () => {
    setIsFaceSaving(true)
    try {
      await updateLlmSettings({ faceRecognitionEnabled: faceEnabled, faceRecognitionDays: daysToString(faceDays), faceRecognitionStartHour: faceStartHour, faceRecognitionStartMinute: faceStartMinute, faceRecognitionEndHour: faceEndHour, faceRecognitionEndMinute: faceEndMinute, faceRecognitionTimezoneOffset: new Date().getTimezoneOffset() })
      toast.success(t("tagScan.saved"))
      setFaceFormDirty(false); await loadFaceStatus()
    } catch (err) { toast.error(err instanceof Error ? err.message : t("tagScan.saveFailed")) }
    finally { setIsFaceSaving(false) }
  }, [faceEnabled, faceDays, faceStartHour, faceStartMinute, faceEndHour, faceEndMinute, loadFaceStatus, t])

  const toggleFaceDay = useCallback((dayIndex: number) => {
    setFaceDays(prev => {
      const next = [...prev]
      next[dayIndex] = !next[dayIndex]
      return next
    })
    setFaceFormDirty(true)
  }, [])

  const handleFaceFieldChange = useCallback((field: string, value: string | boolean | number) => {
    switch (field) {
      case "faceEnabled": setFaceEnabled(value as boolean); break
      case "faceStartHour": setFaceStartHour(value as number); break
      case "faceStartMinute": setFaceStartMinute(value as number); break
      case "faceEndHour": setFaceEndHour(value as number); break
      case "faceEndMinute": setFaceEndMinute(value as number); break
    }
    setFaceFormDirty(true)
  }, [])

  const handleStartFaces = useCallback(async () => {
    setIsFaceStarting(true)
    try { await startFaces(); toast.success(t("faces.started")); await loadFaceStatus() }
    catch (err) { toast.error(err instanceof Error ? err.message : t("faces.stopped")) }
    finally { setIsFaceStarting(false) }
  }, [loadFaceStatus, t])

  const handleStopFaces = useCallback(async () => {
    setIsFaceStarting(true)
    try { await stopFaces(); toast.success(t("faces.stopped")); await loadFaceStatus() }
    catch (err) { toast.error(err instanceof Error ? err.message : t("faces.stopped")) }
    finally { setIsFaceStarting(false) }
  }, [loadFaceStatus, t])

  return {
    faceEnabled,
    faceDays,
    faceStartHour,
    faceStartMinute,
    faceEndHour,
    faceEndMinute,
    faceStatus,
    isFaceSaving,
    isFaceStarting,
    faceFormDirty,
    initFromSettings,
    loadFaceStatus,
    handleSaveFaceSchedule,
    toggleFaceDay,
    handleFaceFieldChange,
    handleStartFaces,
    handleStopFaces,
  }
}

/** State and actions bundle returned by {@link useFaceRecognition}. */
export type UseFaceRecognitionResult = ReturnType<typeof useFaceRecognition>