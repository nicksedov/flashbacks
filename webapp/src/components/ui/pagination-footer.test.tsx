import type { ReactNode } from "react"
import { describe, it, expect } from "vitest"
import { render, screen } from "@testing-library/react"
import { I18nProvider } from "@/i18n/I18nProvider"
import { PaginationFooter } from "./pagination-footer"

function renderEn(node: ReactNode) {
  return render(<I18nProvider language="en">{node}</I18nProvider>)
}

function footerContainer(node: ReactNode) {
  return renderEn(node).container.firstElementChild
}

describe("PaginationFooter", () => {
  it("renders nothing for a truly empty idle list", () => {
    const { container } = renderEn(
      <PaginationFooter isLoading={false} hasMore={false} totalCount={0} />
    )

    expect(container.innerHTML).toBe("")
  })

  it("reserves the footer height while idle with more items available", () => {
    const { container } = renderEn(
      <PaginationFooter isLoading={false} hasMore={true} totalCount={100} />
    )

    const wrapper = container.firstElementChild
    expect(wrapper).not.toBeNull()
    expect(wrapper?.className).toContain("min-h-12")
    // Idle shows no indicator text — only the reserved space stays mounted.
    expect(container.textContent).toBe("")
  })

  it("shows the loading indicator while loading", () => {
    renderEn(<PaginationFooter isLoading={true} hasMore={true} totalCount={100} />)

    expect(screen.getByText("Loading more images...")).toBeTruthy()
  })

  it("shows the all-loaded text when there are no more items", () => {
    renderEn(<PaginationFooter isLoading={false} hasMore={false} totalCount={42} />)

    expect(screen.getByText("All 42 images loaded")).toBeTruthy()
  })

  it("keeps the same reserved-height container across idle, loading and all-loaded states", () => {
    const idle = footerContainer(
      <PaginationFooter isLoading={false} hasMore={true} totalCount={100} />
    )
    const loading = footerContainer(
      <PaginationFooter isLoading={true} hasMore={true} totalCount={100} />
    )
    const allLoaded = footerContainer(
      <PaginationFooter isLoading={false} hasMore={false} totalCount={100} />
    )

    // The container must persist (same element class) in every non-empty
    // state, otherwise the page geometry shifts on each page load.
    for (const wrapper of [idle, loading, allLoaded]) {
      expect(wrapper?.className).toContain("min-h-12")
    }
    expect(idle?.className).toBe(loading?.className)
    expect(loading?.className).toBe(allLoaded?.className)
  })
})
