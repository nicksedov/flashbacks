import { describe, it, expect, vi, beforeEach } from "vitest"
import { renderHook, act, waitFor } from "@testing-library/react"
import { useBatchGps } from "./useBatchGps"
import { createGpsBatchJob, getGpsBatchJobStatus, cancelGpsBatchJob } from "@/api/endpoints"
import type { BatchGpsJobStatusResponse } from "@/types"

vi.mock("@/api/endpoints", () => ({
  createGpsBatchJob: vi.fn(),
  getGpsBatchJobStatus: vi.fn(),
  cancelGpsBatchJob: vi.fn(),
}))

function status(partial: Partial<BatchGpsJobStatusResponse>): BatchGpsJobStatusResponse {
  return {
    status: "running",
    total: 3,
    processed: 1,
    success: 1,
    failed: 0,
    skipped: 0,
    nameLocal: "Москва",
    nameEng: "Moscow",
    ...partial,
  }
}

describe("useBatchGps", () => {
  beforeEach(() => {
    vi.mocked(createGpsBatchJob).mockReset()
    vi.mocked(getGpsBatchJobStatus).mockReset()
    vi.mocked(cancelGpsBatchJob).mockReset()
    vi.mocked(cancelGpsBatchJob).mockResolvedValue({ message: "cancelled" })
  })

  it("submits the job once and drives progress from polled status", async () => {
    vi.mocked(createGpsBatchJob).mockResolvedValue({ jobId: "job-1", total: 3 })
    vi.mocked(getGpsBatchJobStatus)
      .mockResolvedValueOnce(status({ processed: 1, success: 1 }))
      .mockResolvedValueOnce(
        status({ status: "completed", processed: 3, success: 2, failed: 1, skipped: 0 })
      )

    const { result } = renderHook(() => useBatchGps())

    let done: { success: number; failed: number; skipped: number } | undefined
    await act(async () => {
      done = await result.current.run(["/a.jpg", "/b.jpg", "/c.jpg"], 55.7, 37.6)
    })

    // Job submitted with the full path list (no client-side chunking).
    expect(createGpsBatchJob).toHaveBeenCalledWith({
      paths: ["/a.jpg", "/b.jpg", "/c.jpg"],
      lat: 55.7,
      lng: 37.6,
    })

    expect(result.current.progress.running).toBe(false)
    expect(result.current.progress.processed).toBe(3)
    expect(result.current.progress.success).toBe(2)
    expect(result.current.progress.failed).toBe(1)
    expect(result.current.result.nameLocal).toBe("Москва")
    expect(result.current.result.nameEng).toBe("Moscow")
    expect(done).toEqual({ success: 2, failed: 1, skipped: 0 })
  })

  it("cancel stops polling and reports the cancelled state", async () => {
    vi.mocked(createGpsBatchJob).mockResolvedValue({ jobId: "job-2", total: 10 })
    // Always-running job: the poll loop keeps going until cancel.
    vi.mocked(getGpsBatchJobStatus).mockResolvedValue(status({ processed: 2, total: 10 }))

    const { result } = renderHook(() => useBatchGps())

    // Start the run without awaiting it; cancel() resolves the poll loop.
    void result.current.run(Array.from({ length: 10 }, (_, i) => `/img${i}.jpg`), 55.7, 37.6)

    await waitFor(() => expect(result.current.progress.processed).toBe(2))

    act(() => {
      result.current.cancel()
    })

    await waitFor(() => expect(result.current.progress.running).toBe(false))
    expect(cancelGpsBatchJob).toHaveBeenCalledWith("job-2")
    expect(result.current.progress.lastError).toBe("Cancelled")
  })

  it("maps a vanished job (server restart) to an error state", async () => {
    vi.mocked(createGpsBatchJob).mockResolvedValue({ jobId: "job-3", total: 5 })
    vi.mocked(getGpsBatchJobStatus).mockRejectedValue(new Error("job not found"))

    const { result } = renderHook(() => useBatchGps())

    void result.current.run(["/a.jpg", "/b.jpg"], 55.7, 37.6)

    // Wait for the poll rejection to land: lastError is the terminal signal
    // (waiting on running=false would pass immediately on the initial state).
    await waitFor(() => expect(result.current.progress.lastError).toBe("job not found"))
    expect(result.current.result.response).toBeNull()
  })

  it("reset clears progress and result", async () => {
    vi.mocked(createGpsBatchJob).mockResolvedValue({ jobId: "job-4", total: 1 })
    vi.mocked(getGpsBatchJobStatus).mockResolvedValue(
      status({ status: "completed", processed: 1, success: 1, total: 1 })
    )

    const { result } = renderHook(() => useBatchGps())

    void result.current.run(["/a.jpg"], 55.7, 37.6)

    await waitFor(() => expect(result.current.result.response).not.toBeNull())

    act(() => {
      result.current.reset()
    })

    expect(result.current.progress.total).toBe(0)
    expect(result.current.progress.running).toBe(false)
    expect(result.current.result.response).toBeNull()
  })
})