import { describe, it, expect, vi, beforeEach } from "vitest"
import { renderHook } from "@testing-library/react"
import { useRegisteredSelectionActions } from "./useRegisteredSelectionActions"
import { useGallerySelection } from "@/providers/useGallerySelection"

vi.mock("@/providers/useGallerySelection", () => ({
  useGallerySelection: vi.fn(),
}))

const registerActions = vi.fn()

beforeEach(() => {
  registerActions.mockReset()
  vi.mocked(useGallerySelection).mockReturnValue({
    registerActions,
  } as unknown as ReturnType<typeof useGallerySelection>)
})

describe("useRegisteredSelectionActions", () => {
  it("registers clear/del/move actions when the selection count is positive", () => {
    const clear = vi.fn()
    const del = vi.fn()
    const move = vi.fn()

    renderHook(() => useRegisteredSelectionActions(3, { clear, del, move }))

    expect(registerActions).toHaveBeenCalledWith({
      count: 3,
      clear,
      del,
      move,
    })
  })

  it("unregisters (null) when the selection count drops to zero", () => {
    const clear = vi.fn()
    const del = vi.fn()
    const move = vi.fn()

    const { rerender } = renderHook(
      ({ count }: { count: number }) =>
        useRegisteredSelectionActions(count, { clear, del, move }),
      { initialProps: { count: 2 } }
    )

    rerender({ count: 0 })

    expect(registerActions).toHaveBeenLastCalledWith(null)
  })

  it("unregisters on unmount after an active registration", () => {
    const clear = vi.fn()
    const del = vi.fn()
    const move = vi.fn()

    const { unmount } = renderHook(() =>
      useRegisteredSelectionActions(1, { clear, del, move })
    )

    unmount()

    expect(registerActions).toHaveBeenLastCalledWith(null)
  })
})