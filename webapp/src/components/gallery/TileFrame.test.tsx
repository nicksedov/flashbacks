import { describe, it, expect, vi } from "vitest"
import { render, screen, fireEvent } from "@testing-library/react"
import { TileThumbnail } from "./TileFrame"

vi.mock("@/i18n", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}))

describe("TileThumbnail", () => {
  it("shows a placeholder frame while the thumbnail image has not loaded", () => {
    const { container } = render(<TileThumbnail src="/thumb.jpg" alt="a.jpg" />)

    // The placeholder frame is present before the image fires `load`.
    const placeholder = container.querySelector('[data-slot="thumbnail-placeholder"]')
    expect(placeholder).not.toBeNull()
    // The image is rendered but hidden behind the placeholder.
    const img = screen.getByAltText("a.jpg") as HTMLImageElement
    expect(img).toBeTruthy()
    expect(img.className).toContain("opacity-0")
  })

  it("replaces the placeholder with the loaded thumbnail", () => {
    const { container } = render(<TileThumbnail src="/thumb.jpg" alt="a.jpg" />)

    const img = screen.getByAltText("a.jpg")
    fireEvent.load(img)

    // After load the placeholder is removed and the image is visible.
    expect(container.querySelector('[data-slot="thumbnail-placeholder"]')).toBeNull()
    expect((img as HTMLImageElement).className).not.toContain("opacity-0")
  })

  it("hides the placeholder when the image fails to load", () => {
    const { container } = render(<TileThumbnail src="/missing.jpg" alt="a.jpg" />)

    const img = screen.getByAltText("a.jpg")
    fireEvent.error(img)

    // An error also clears the placeholder so the tile is not stuck shimmering.
    expect(container.querySelector('[data-slot="thumbnail-placeholder"]')).toBeNull()
  })

  it("renders the no-preview fallback when there is no source", () => {
    render(<TileThumbnail alt="a.jpg" />)

    expect(screen.getByText("gallery.noPreview")).toBeTruthy()
  })
})