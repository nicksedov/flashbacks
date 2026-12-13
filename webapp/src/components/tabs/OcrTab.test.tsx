import { describe, it, expect, vi } from "vitest"
import { render, screen } from "@testing-library/react"
import { I18nProvider } from "@/i18n/I18nProvider"
import { OcrTab } from "./OcrTab"
import { useOcrDocuments } from "@/hooks/useOcrDocuments"

vi.mock("@/hooks/useOcrDocuments", () => ({
  useOcrDocuments: vi.fn(),
}))

vi.mock("@/components/gallery/UnifiedLightbox", () => ({
  UnifiedLightbox: () => null,
}))

vi.mock("@/hooks/useIntersectionObserver", () => ({
  useIntersectionObserver: () => ({ current: null }),
}))

function renderEn(node: React.ReactNode) {
  return render(<I18nProvider language="en">{node}</I18nProvider>)
}

const ocrMock = vi.mocked(useOcrDocuments)

describe("OcrTab collection states", () => {
  it("renders the shared empty state through CollectionState when no documents exist", () => {
    ocrMock.mockReturnValue({
      documents: [],
      totalDocuments: 0,
      hasMore: false,
      isLoading: false,
      error: null,
      initialized: true,
      loadMore: vi.fn(),
      reset: vi.fn(),
    })

    renderEn(<OcrTab />)

    // The shared EmptyState structure: icon + title + hint (ocr.empty keys).
    expect(screen.getByText("No text documents found")).toBeTruthy()
    expect(screen.getByText("Run OCR scanning to classify images.")).toBeTruthy()
  })

  // design-system.list-state-loading-skeleton: the initial load renders
  // skeletons rather than a spinner, via the shared CollectionState.
  it("renders skeletons rather than a spinner during the initial load", () => {
    ocrMock.mockReturnValue({
      documents: [],
      totalDocuments: 0,
      hasMore: false,
      isLoading: true,
      error: null,
      initialized: false,
      loadMore: vi.fn(),
      reset: vi.fn(),
    })

    const { container } = renderEn(<OcrTab />)

    const skeletons = container.querySelectorAll(".animate-pulse")
    expect(skeletons.length).toBeGreaterThan(0)
    expect(container.querySelector(".animate-spin")).toBeNull()
  })

  // design-system.list-state-error-banner: a failed page load renders the
  // shared error banner through CollectionState.
  it("renders the shared error banner when the collection load fails", () => {
    ocrMock.mockReturnValue({
      documents: [],
      totalDocuments: 0,
      hasMore: false,
      isLoading: false,
      error: "OCR service unavailable",
      initialized: true,
      loadMore: vi.fn(),
      reset: vi.fn(),
    })

    renderEn(<OcrTab />)

    expect(screen.getByText("OCR service unavailable")).toBeTruthy()
  })
})