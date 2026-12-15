import { describe, it, expect, vi } from "vitest"
import { render, screen } from "@testing-library/react"
import { I18nProvider } from "@/i18n/I18nProvider"
import { TrashTab } from "./TrashTab"

vi.mock("@/hooks/useTrashItems", () => ({
  useTrashItems: () => ({
    groups: [],
    totalItems: 0,
    hasMore: false,
    isLoading: false,
    initialized: true,
    error: null,
    loadMore: vi.fn(),
    removeItem: vi.fn(),
    reset: vi.fn(),
  }),
}))

vi.mock("@/components/trash/TrashLightbox", () => ({
  TrashLightbox: () => null,
}))

function renderEn(node: React.ReactNode) {
  return render(<I18nProvider language="en">{node}</I18nProvider>)
}

describe("TrashTab collection states", () => {
  it("renders the shared empty state through CollectionState when the trash is empty", () => {
    renderEn(<TrashTab />)

    // The shared EmptyState structure: icon + title + description (trashTab.empty keys).
    expect(screen.getByText("Trash is empty")).toBeTruthy()
    expect(screen.getByText("Deleted files will appear here when trash is enabled.")).toBeTruthy()
  })
})