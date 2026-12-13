import { useRef } from "react"
import type { ReactNode } from "react"
import { describe, it, expect } from "vitest"
import { render, screen } from "@testing-library/react"
import { FolderOpen } from "lucide-react"
import { I18nProvider } from "@/i18n/I18nProvider"
import { CollectionState } from "./collection-state"

function renderEn(node: ReactNode) {
  return render(<I18nProvider language="en">{node}</I18nProvider>)
}

describe("CollectionState", () => {
  it("renders skeletons while the first load has not finished", () => {
    const { container } = renderEn(
      <CollectionState initialized={false} isLoading={true} isEmpty={false} skeletonCount={3}>
        <div data-testid="content" />
      </CollectionState>
    )

    const skeletons = container.querySelectorAll(".animate-pulse")
    expect(skeletons.length).toBe(3)
    expect(skeletons[0].className).toContain("h-40")
    expect(screen.queryByTestId("content")).toBeNull()
  })

  it("renders the shared error banner above the content when a load failed", () => {
    renderEn(
      <CollectionState initialized={true} isLoading={false} error="Network error" isEmpty={false}>
        <div data-testid="content" />
      </CollectionState>
    )

    const banner = screen.getByText("Network error")
    expect(banner.className).toContain("border-destructive/20")
    expect(banner.className).toContain("bg-destructive/10")
    expect(screen.getByTestId("content")).toBeTruthy()
  })

  it("renders the shared empty state when the collection holds no items", () => {
    renderEn(
      <CollectionState
        initialized={true}
        isLoading={false}
        isEmpty={true}
        empty={{ icon: FolderOpen, title: "Nothing here", description: "Add some items", bordered: true }}
      >
        <div data-testid="content" />
      </CollectionState>
    )

    expect(screen.getByText("Nothing here")).toBeTruthy()
    expect(screen.getByText("Add some items")).toBeTruthy()
    expect(screen.queryByTestId("content")).toBeNull()
    // Empty state owns the screen — no sentinel or pagination footer.
    expect(screen.queryByText(/images loaded/i)).toBeNull()
  })

  it("renders content, sentinel slot and pagination footer for a loaded collection", () => {
    function Harness() {
      const sentinelRef = useRef<HTMLDivElement>(null)
      return (
        <CollectionState
          initialized={true}
          isLoading={true}
          isEmpty={false}
          hasMore={true}
          totalCount={42}
          sentinelRef={sentinelRef}
        >
          <div data-testid="content" />
        </CollectionState>
      )
    }

    const { container } = renderEn(<Harness />)

    expect(screen.getByTestId("content")).toBeTruthy()
    expect(screen.getByText("Loading more images...")).toBeTruthy()
    // Sentinel div is mounted between the content and the footer.
    const sentinel = container.querySelector("div.h-4")
    expect(sentinel).not.toBeNull()
    const footer = screen.getByText("Loading more images...").closest("div.min-h-12")
    expect(footer).not.toBeNull()
  })

  it("shows the all-loaded footer text when there are no more items", () => {
    renderEn(
      <CollectionState initialized={true} isLoading={false} isEmpty={false} hasMore={false} totalCount={7}>
        <div data-testid="content" />
      </CollectionState>
    )

    expect(screen.getByText(/images loaded/i)).toBeTruthy()
  })

  it("keeps the collection area usable on error: content still renders", () => {
    renderEn(
      <CollectionState initialized={true} isLoading={false} error="boom" isEmpty={false} hasMore={false} totalCount={3}>
        <div data-testid="content" />
      </CollectionState>
    )

    expect(screen.getByText("boom")).toBeTruthy()
    expect(screen.getByTestId("content")).toBeTruthy()
  })
})