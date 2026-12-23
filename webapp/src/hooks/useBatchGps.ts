import { useState, useCallback, useRef } from "react"
import { createGpsBatchJob, getGpsBatchJobStatus, cancelGpsBatchJob } from "@/api/endpoints"
import type { BatchGpsJobStatusResponse } from "@/types"

const POLL_INTERVAL_MS = 500

export interface BatchGpsProgress {
  /** Total number of images to process */
  total: number
  /** Number of images processed so far */
  processed: number
  /** Whether a batch operation is in progress */
  running: boolean
  /** Aggregated success count */
  success: number
  /** Aggregated failed count */
  failed: number
  /** Aggregated skipped count */
  skipped: number
  /** Last error message, if any */
  lastError?: string
}

interface BatchGpsResult {
  response: BatchGpsJobStatusResponse | null
  /** Location name in local language (resolved once by the server) */
  nameLocal: string
  /** Location name in English (resolved once by the server) */
  nameEng: string
}

/**
 * Hook that submits a server-side batch GPS update job and polls its status.
 * The server owns the whole path list: it processes in batches internally,
 * resolves location names once, and reports progress + counters. The client
 * no longer splits the list into chunks or captures names from the first
 * batch.
 */
export function useBatchGps() {
  const [progress, setProgress] = useState<BatchGpsProgress>({
    total: 0,
    processed: 0,
    running: false,
    success: 0,
    failed: 0,
    skipped: 0,
  })
  const [result, setResult] = useState<BatchGpsResult>({
    response: null,
    nameLocal: "",
    nameEng: "",
  })
  const jobIdRef = useRef<string | null>(null)
  const cancelledRef = useRef(false)
  const pollTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  const stopPolling = useCallback(() => {
    if (pollTimerRef.current !== null) {
      clearTimeout(pollTimerRef.current)
      pollTimerRef.current = null
    }
  }, [])

  const run = useCallback(
    async (paths: string[], lat: number, lng: number) => {
      cancelledRef.current = false
      stopPolling()

      const total = paths.length
      setProgress({
        total,
        processed: 0,
        running: true,
        success: 0,
        failed: 0,
        skipped: 0,
      })
      setResult({ response: null, nameLocal: "", nameEng: "" })

      try {
        const accepted = await createGpsBatchJob({ paths, lat, lng })
        jobIdRef.current = accepted.jobId
      } catch (err) {
        const lastError = err instanceof Error ? err.message : String(err)
        setProgress((prev) => ({ ...prev, running: false, lastError }))
        return { success: 0, failed: 0, skipped: 0 }
      }

      return await new Promise<{ success: number; failed: number; skipped: number }>((resolve) => {
        const poll = async () => {
          if (cancelledRef.current) {
            stopPolling()
            setProgress((prev) => ({ ...prev, running: false, lastError: "Cancelled" }))
            resolve({ success: 0, failed: 0, skipped: 0 })
            return
          }

          let status: BatchGpsJobStatusResponse
          try {
            status = await getGpsBatchJobStatus(jobIdRef.current as string)
          } catch (err) {
            // A vanished job (server restart) maps to an error state.
            stopPolling()
            const lastError = err instanceof Error ? err.message : String(err)
            setProgress((prev) => ({ ...prev, running: false, lastError }))
            setResult({ response: null, nameLocal: "", nameEng: "" })
            resolve({ success: 0, failed: 0, skipped: 0 })
            return
          }

          setProgress({
            total: status.total,
            processed: status.processed,
            running: status.status === "running",
            success: status.success,
            failed: status.failed,
            skipped: status.skipped,
            lastError: status.error || undefined,
          })

          if (status.status !== "running") {
            stopPolling()
            setResult({
              response: status,
              nameLocal: status.nameLocal,
              nameEng: status.nameEng,
            })
            resolve({ success: status.success, failed: status.failed, skipped: status.skipped })
            return
          }

          pollTimerRef.current = setTimeout(poll, POLL_INTERVAL_MS)
        }

        poll()
      })
    },
    [stopPolling]
  )

  const cancel = useCallback(() => {
    cancelledRef.current = true
    stopPolling()
    if (jobIdRef.current) {
      // Fire-and-forget: the server stops the job; status is no longer polled.
      void cancelGpsBatchJob(jobIdRef.current).catch(() => {})
    }
    setProgress((prev) => ({ ...prev, running: false, lastError: "Cancelled" }))
  }, [stopPolling])

  const reset = useCallback(() => {
    stopPolling()
    jobIdRef.current = null
    cancelledRef.current = false
    setProgress({
      total: 0,
      processed: 0,
      running: false,
      success: 0,
      failed: 0,
      skipped: 0,
    })
    setResult({ response: null, nameLocal: "", nameEng: "" })
  }, [stopPolling])

  return { progress, result, run, cancel, reset }
}
