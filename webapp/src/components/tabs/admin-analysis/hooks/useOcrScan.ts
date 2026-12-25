import { useCallback, useEffect, useState } from "react"
import { toast } from "sonner"
import {
  fetchOCRStatus,
  startOcrClassification,
  startOcrClassificationChanges,
  stopOcrClassification,
  fetchOcrClassificationStatus,
  updateSettings,
  fetchSettings,
} from "@/api/endpoints"
import { useTranslation } from "@/i18n"
import type { OCRStatus, OcrClassificationStatusResponse } from "@/types"

/** OCR service status, classification-scan controls and the worker-count setting. */
export function useOcrScan() {
  const { t } = useTranslation()

  const [ocrStatus, setOcrStatus] = useState<OCRStatus | null>(null)
  const [isOcrLoading, setIsOcrLoading] = useState(false)
  const [ocrScanning, setOcrScanning] = useState(false)
  const [ocrScanStatus, setOcrScanStatus] = useState<OcrClassificationStatusResponse | null>(null)
  const [ocrConcurrentWorkers, setOcrConcurrentWorkers] = useState(4)
  const [isSavingWorkers, setIsSavingWorkers] = useState(false)

  const loadOCRStatus = useCallback(async () => {
    try { setIsOcrLoading(true); const r = await fetchOCRStatus(); setOcrStatus(r.status) }
    catch { setOcrStatus(null) } finally { setIsOcrLoading(false) }
  }, [])

  // Initial load: service status first, then resume the progress display when a
  // classification scan is already running.
  useEffect(() => {
    let cancelled = false
    const init = async () => {
      try { setIsOcrLoading(true); const r = await fetchOCRStatus(); if (!cancelled) setOcrStatus(r.status) }
      catch { if (!cancelled) setOcrStatus(null) }
      finally { if (!cancelled) setIsOcrLoading(false) }
      try { const st = await fetchOcrClassificationStatus(); if (!cancelled && st.processing) { setOcrScanning(true); setOcrScanStatus(st) } } catch { /* ignore */ }
    }
    void init()
    return () => { cancelled = true }
  }, [])

  // Poll OCR scan status
  useEffect(() => {
    if (!ocrScanning) return
    let cancelled = false
    const check = async () => {
      try { const s = await fetchOcrClassificationStatus(); if (!cancelled) { setOcrScanStatus(s); setOcrScanning(s.processing) } }
      catch { /* ignore */ }
    }
    check()
    const iv = setInterval(check, 2000)
    return () => { cancelled = true; clearInterval(iv) }
  }, [ocrScanning])

  // Load app settings
  useEffect(() => { fetchSettings().then(s => setOcrConcurrentWorkers(s.ocrConcurrentRequests ?? 4)).catch(() => {}) }, [])

  const handleStartOcrScanAll = useCallback(async () => {
    try { await startOcrClassification(); setOcrScanning(true); toast.success(t("api.ocr.started")) }
    catch (err) { toast.error(err instanceof Error ? err.message : t("api.ocr.failed")) }
  }, [t])

  const handleStartOcrScanChanges = useCallback(async () => {
    try { await startOcrClassificationChanges(); setOcrScanning(true); toast.success(t("api.ocr.started")) }
    catch (err) { toast.error(err instanceof Error ? err.message : t("api.ocr.failed")) }
  }, [t])

  const handleStopOcrScan = useCallback(async () => {
    try { await stopOcrClassification(); toast.info("OCR scanning stopping...") }
    catch (err) { toast.error(err instanceof Error ? err.message : t("api.ocr.failed")) }
  }, [t])

  const handleSaveOcrWorkers = useCallback(async () => {
    setIsSavingWorkers(true)
    try { await updateSettings({ ocrConcurrentRequests: ocrConcurrentWorkers }); toast.success(t("adminPanel.ocr.concurrentWorkersSaved")) }
    catch (err) { toast.error(err instanceof Error ? err.message : t("adminPanel.ocr.concurrentWorkersSaveFailed")) }
    finally { setIsSavingWorkers(false) }
  }, [ocrConcurrentWorkers, t])

  const handleWorkersInputChange = useCallback((value: string) => {
    const n = parseInt(value, 10); if (!isNaN(n) && n >= 0) setOcrConcurrentWorkers(n); else if (value === "") setOcrConcurrentWorkers(0)
  }, [])

  return {
    ocrStatus,
    isOcrLoading,
    ocrScanning,
    ocrScanStatus,
    ocrConcurrentWorkers,
    isSavingWorkers,
    loadOCRStatus,
    handleStartOcrScanAll,
    handleStartOcrScanChanges,
    handleStopOcrScan,
    handleSaveOcrWorkers,
    handleWorkersInputChange,
  }
}