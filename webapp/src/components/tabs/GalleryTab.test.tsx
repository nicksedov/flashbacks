import { describe, it, expect, vi, beforeEach } from "vitest"
import { render, screen, fireEvent, waitFor } from "@testing-library/react"
import { I18nProvider } from "@/i18n/I18nProvider"
import { GalleryTab } from "./GalleryTab"
import { deleteFiles } from "@/api/endpoints"
import { useSettings } from "@/providers/useSettings"
import type { GalleryImageDTO } from "@/types"

vi.mock("@/components/gallery/GalleryAllImagesView", () => ({
  GalleryAllImagesView: (props: {
    onImageDelete: (image: GalleryImageDTO, removeThumbnail: () => void) => void
    onBulkDelete: (images: GalleryImageDTO[], cleanup: () => void) => void
  }) => (
    <div>
      <button
        data-testid="trigger-single-delete"
        onClick={() =>
          props.onImageDelete(
            { path: "/photos/a.jpg", fileName: "a.jpg" } as GalleryImageDTO,
            () => {}
          )
        }
      >
        single
      </button>
      <button
        data-testid="trigger-bulk-delete"
        onClick={() =>
          props.onBulkDelete(
            [
              { path: "/photos/a.jpg", fileName: "a.jpg" } as GalleryImageDTO,
              { path: "/photos/b.jpg", fileName: "b.jpg" } as GalleryImageDTO,
            ],
            () => {}
          )
        }
      >
        bulk
      </button>
    </div>
  ),
}))

vi.mock("@/components/gallery/GalleryCalendarView", () => ({
  GalleryCalendarView: () => null,
}))
vi.mock("@/components/gallery/GalleryFoldersView", () => ({
  GalleryFoldersView: (props: { onImageClick: (image: unknown, index?: number, images?: unknown[]) => void }) => (
    <div>
      <button
        data-testid="trigger-folder-image"
        onClick={() =>
          props.onImageClick(
            { path: "/photos/a.jpg", fileName: "a.jpg" },
            undefined,
            [
              { path: "/photos/a.jpg", fileName: "a.jpg" },
              { path: "/photos/b.jpg", fileName: "b.jpg" },
            ]
          )
        }
      >
        folder image
      </button>
    </div>
  ),
}))
vi.mock("@/components/gallery/GalleryGeolocationView", () => ({
  GalleryGeolocationView: () => null,
}))
vi.mock("@/components/gallery/UnifiedLightbox", () => ({
  UnifiedLightbox: (props: { imagePaths?: string[]; onNavigatePrev?: () => void; onNavigateNext?: () => void }) => (
    <div data-testid="lightbox-mock">
      <span data-testid="image-paths">{JSON.stringify(props.imagePaths ?? [])}</span>
      <button data-testid="lightbox-prev" onClick={props.onNavigatePrev}>prev</button>
      <button data-testid="lightbox-next" onClick={props.onNavigateNext}>next</button>
    </div>
  ),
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

describe("GalleryTab destructive confirmation (design-system.destructive-confirmation)", () => {
  beforeEach(() => {
    vi.mocked(deleteFiles).mockReset()
    vi.mocked(useSettings).mockReturnValue({
      trashDir: "/data/trash",
    } as ReturnType<typeof useSettings>)
  })

  it("renders the shared single-delete confirmation and disables actions in flight", async () => {
    vi.mocked(deleteFiles).mockReturnValue(new Promise(() => {}))

    renderEn(<GalleryTab galleryMode="allImages" />)
    fireEvent.click(screen.getByTestId("trigger-single-delete"))

    // Shared DeleteConfirmDialog contract.
    expect(screen.getByText("Delete File")).toBeTruthy()
    expect(
      screen.getByText('Are you sure you want to move "a.jpg" to trash?')
    ).toBeTruthy()

    fireEvent.click(screen.getByText("Delete"))

    // Both actions are disabled while the request is in flight.
    await waitFor(() => {
      expect(screen.getByText("Deleting...").hasAttribute("disabled")).toBe(true)
    })
    expect(screen.getByText("Cancel").hasAttribute("disabled")).toBe(true)
  })

  it("shows the permanent-delete warning before removing when trash is off", async () => {
    vi.mocked(useSettings).mockReturnValue({
      trashDir: "",
    } as ReturnType<typeof useSettings>)
    vi.mocked(deleteFiles).mockResolvedValue({ success: 2, failed: 0 })

    renderEn(<GalleryTab galleryMode="allImages" />)
    fireEvent.click(screen.getByTestId("trigger-bulk-delete"))

    // Bulk dialog opens first (shared DeleteFilesDialog contract).
    expect(screen.getByText("Delete Selected Files")).toBeTruthy()

    // Uncheck "Move to trash" so the permanent path is taken.
    const trashCheckbox = document.getElementById("bulk-delete-use-trash") as HTMLInputElement
    fireEvent.click(trashCheckbox)

    fireEvent.click(screen.getByText("Delete Files"))

    // The permanent warning must appear BEFORE any removal request.
    await waitFor(() => {
      expect(
        screen.getByText(
          "Trash is disabled. Files will be PERMANENTLY deleted. Continue?"
        )
      ).toBeTruthy()
    })
    expect(deleteFiles).not.toHaveBeenCalled()

    // Confirming triggers the permanent delete with an empty trash dir.
    fireEvent.click(screen.getByText("Delete"))
    await waitFor(() => {
      expect(deleteFiles).toHaveBeenCalledWith({
        filePaths: ["/photos/a.jpg", "/photos/b.jpg"],
        trashDir: "",
      })
    })
  })
})

describe("GalleryTab lightbox navigation list (gallery-browsing.folders-lightbox-no-stale-list)", () => {
  beforeEach(() => {
    vi.mocked(deleteFiles).mockReset()
    vi.mocked(useSettings).mockReturnValue({
      trashDir: "/data/trash",
    } as ReturnType<typeof useSettings>)
  })

  it("passes the folder images list to the lightbox when opened from a folder", () => {
    renderEn(<GalleryTab galleryMode="folders" />)
    fireEvent.click(screen.getByTestId("trigger-folder-image"))

    // The mock lightbox receives the imagePaths from currentImages
    const imagePaths = JSON.parse(screen.getByTestId("image-paths").textContent ?? "[]")
    expect(imagePaths).toEqual(["/photos/a.jpg", "/photos/b.jpg"])
  })
})