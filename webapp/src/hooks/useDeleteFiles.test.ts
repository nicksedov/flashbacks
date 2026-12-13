import { describe, it, expect, vi, beforeEach } from "vitest"
import { renderHook, act } from "@testing-library/react"
import { useDeleteFiles } from "./useDeleteFiles"
import { deleteFiles } from "@/api/endpoints"
import { useSettings } from "@/providers/useSettings"
import { toast } from "sonner"

vi.mock("@/api/endpoints", () => ({
  deleteFiles: vi.fn(),
}))

vi.mock("@/providers/useSettings", () => ({
  useSettings: vi.fn(),
}))

vi.mock("sonner", () => ({
  toast: {
    success: vi.fn(),
    info: vi.fn(),
    error: vi.fn(),
  },
}))

vi.mock("@/i18n", () => ({
  useTranslation: () => ({
    t: (key: string, params?: Record<string, unknown>) =>
      params ? `${key}:${JSON.stringify(params)}` : key,
  }),
}))

function renderDelete(options: Partial<Parameters<typeof useDeleteFiles>[0]> = {}) {
  return renderHook(() =>
    useDeleteFiles({
      filePaths: ["/photos/a.jpg"],
      useTrash: true,
      ...options,
    })
  )
}

describe("useDeleteFiles", () => {
  beforeEach(() => {
    vi.mocked(deleteFiles).mockReset()
    vi.mocked(toast.success).mockReset()
    vi.mocked(toast.info).mockReset()
    vi.mocked(toast.error).mockReset()
    vi.mocked(useSettings).mockReturnValue({
      trashDir: "/data/trash",
    } as ReturnType<typeof useSettings>)
  })

  it("deletes immediately via trash and reports success", async () => {
    vi.mocked(deleteFiles).mockResolvedValue({ success: 1, failed: 0 })
    const onDeleted = vi.fn()
    const { result } = renderDelete({ onDeleted })

    await act(async () => {
      await result.current.confirmDelete()
    })

    expect(deleteFiles).toHaveBeenCalledWith({
      filePaths: ["/photos/a.jpg"],
      trashDir: "/data/trash",
    })
    expect(toast.success).toHaveBeenCalledTimes(1)
    expect(onDeleted).toHaveBeenCalledWith({ success: 1, failed: 0 })
    expect(result.current.isDeleting).toBe(false)
  })

  it("reports partial failures with the successWithFailed toast", async () => {
    vi.mocked(deleteFiles).mockResolvedValue({ success: 1, failed: 1 })
    const { result } = renderDelete()

    await act(async () => {
      await result.current.confirmDelete()
    })

    expect(toast.info).toHaveBeenCalledTimes(1)
    expect(toast.success).not.toHaveBeenCalled()
  })

  it("shows the permanent confirmation instead of deleting when trash is off", async () => {
    const { result } = renderDelete({ useTrash: false })

    await act(async () => {
      await result.current.confirmDelete()
    })

    expect(deleteFiles).not.toHaveBeenCalled()
    expect(result.current.permanentConfirmOpen).toBe(true)
    expect(result.current.isDeleting).toBe(false)
  })

  it("shows the permanent confirmation when trash dir is unset", async () => {
    vi.mocked(useSettings).mockReturnValue({
      trashDir: "",
    } as ReturnType<typeof useSettings>)
    const { result } = renderDelete({ useTrash: true })

    await act(async () => {
      await result.current.confirmDelete()
    })

    expect(deleteFiles).not.toHaveBeenCalled()
    expect(result.current.permanentConfirmOpen).toBe(true)
  })

  it("deletes permanently after confirming with trash off", async () => {
    vi.mocked(deleteFiles).mockResolvedValue({ success: 2, failed: 0 })
    const { result } = renderDelete({ useTrash: false })

    await act(async () => {
      await result.current.confirmDelete()
    })
    expect(deleteFiles).not.toHaveBeenCalled()

    await act(async () => {
      await result.current.confirmDelete()
    })

    expect(deleteFiles).toHaveBeenCalledWith({
      filePaths: ["/photos/a.jpg"],
      trashDir: "",
    })
    expect(result.current.permanentConfirmOpen).toBe(false)
  })

  it("shows an error toast and clears in-flight state on failure", async () => {
    vi.mocked(deleteFiles).mockRejectedValue(new Error("boom"))
    const onDeleted = vi.fn()
    const { result } = renderDelete({ onDeleted })

    await act(async () => {
      await result.current.confirmDelete()
    })

    expect(toast.error).toHaveBeenCalledTimes(1)
    expect(onDeleted).not.toHaveBeenCalled()
    expect(result.current.isDeleting).toBe(false)
  })

  it("does nothing when there are no file paths", async () => {
    const onDeleted = vi.fn()
    const { result } = renderDelete({ filePaths: [], onDeleted })

    await act(async () => {
      await result.current.confirmDelete()
    })

    expect(deleteFiles).not.toHaveBeenCalled()
    expect(onDeleted).not.toHaveBeenCalled()
  })
})