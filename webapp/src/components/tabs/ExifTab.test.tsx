import { describe, it, expect, vi, beforeEach } from "vitest"
import { render, screen, fireEvent, act, waitFor } from "@testing-library/react"
import { I18nProvider } from "@/i18n/I18nProvider"
import { ExifTab } from "./ExifTab"
import { deleteFiles } from "@/api/endpoints"
import { useSettings } from "@/providers/useSettings"
import type { GalleryImageDTO } from "@/types"

vi.mock("@/components/gallery/ExifMissingImagesView", () => ({
  ExifMissingImagesView: (props: {
    onImageDelete: (image: GalleryImageDTO, removeThumbnail: () => void) => void
  }) => (
    <button
      data-testid="trigger-delete"
      onClick={() =>
        props.onImageDelete(
          { path: "/photos/a.jpg", fileName: "a.jpg" } as GalleryImageDTO,
          () => {}
        )
      }
    >
      delete
    </button>
  ),
}))

vi.mock("@/components/gallery/UnifiedLightbox", () => ({
  UnifiedLightbox: () => null,
}))

vi.mock("@/api/endpoints", () => ({
  deleteFiles: vi.fn(),
}))

vi.mock("@/providers/useSettings", () => ({
  useSettings: vi.fn(),
}))

vi.mock("sonner", () => ({
  toast: { success: vi.fn(), info: vi.fn(), error: vi.fn() },
}))

function renderEn(node: React.ReactNode) {
  return render(<I18nProvider language="en">{node}</I18nProvider>)
}

describe("ExifTab destructive confirmation (design-system.destructive-confirmation)", () => {
  beforeEach(() => {
    vi.mocked(deleteFiles).mockReset()
    vi.mocked(useSettings).mockReturnValue({
      trashDir: "/data/trash",
    } as ReturnType<typeof useSettings>)
  })

  it("renders the shared delete confirmation contract with actions disabled while in flight", async () => {
    let resolveDelete: ((value: { success: number; failed: number }) => void) | undefined
    vi.mocked(deleteFiles).mockImplementation(
      () =>
        new Promise((resolve) => {
          resolveDelete = resolve
        })
    )

    renderEn(<ExifTab />)
    fireEvent.click(screen.getByTestId("trigger-delete"))

    // Shared DeleteConfirmDialog contract.
    expect(screen.getByText("Delete File")).toBeTruthy()
    expect(
      screen.getByText('Are you sure you want to move "a.jpg" to trash?')
    ).toBeTruthy()

    const deleteButton = screen.getByText("Delete")
    fireEvent.click(deleteButton)

    // While the request is in flight the dialog shows the loading label and
    // both actions are disabled.
    await waitFor(() => {
      expect(screen.getByText("Deleting...")).toBeTruthy()
    })
    const buttons = screen.getAllByRole("button")
    const activeDelete = buttons.find((b) => b.textContent === "Deleting...")
    expect(activeDelete?.hasAttribute("disabled")).toBe(true)
    expect(screen.getByText("Cancel").hasAttribute("disabled")).toBe(true)

    // Resolve and let the delete complete.
    await act(async () => {
      resolveDelete?.({ success: 1, failed: 0 })
    })
  })
})