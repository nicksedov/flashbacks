import { describe, it, expect, vi } from "vitest"
import { render, screen } from "@testing-library/react"
import { Folder } from "lucide-react"
import { I18nProvider } from "@/i18n/I18nProvider"
import { GRID_COLUMNS } from "@/lib/constants"
import { GridSection } from "./GridSection"
import { GalleryImageGrid } from "./GalleryImageGrid"
import { TrashTileGrid } from "@/components/trash/TrashTileGrid"
import type { GalleryImageDTO, TrashItemDTO } from "@/types"

function renderEn(node: React.ReactNode) {
  return render(<I18nProvider language="en">{node}</I18nProvider>)
}

describe("GridSection", () => {
  it("renders the grid body with the shared responsive column classes", () => {
    const { container } = renderEn(
      <GridSection icon={Folder} label="Photos" count="3 items">
        <div data-testid="tile-a" />
        <div data-testid="tile-b" />
      </GridSection>
    )

    const grid = screen.getByTestId("tile-a").parentElement
    expect(grid?.className).toBe(GRID_COLUMNS)
    expect(grid?.className).toContain("grid-cols-3")
    expect(grid?.className).toContain("sm:grid-cols-4")
    expect(grid?.className).toContain("md:grid-cols-6")
    expect(grid?.className).toContain("lg:grid-cols-7")
    expect(grid?.className).toContain("xl:grid-cols-8")
    expect(container.querySelectorAll("span").length).toBeGreaterThanOrEqual(2)
  })

  it("renders the header as icon + label + count with the shared structure", () => {
    renderEn(
      <GridSection icon={Folder} label="Holiday 2026" title="/gallery/holiday" count="12 items">
        <div />
      </GridSection>
    )

    const header = screen.getByText("Holiday 2026").closest("div.flex")
    expect(header?.className).toBe("flex items-center gap-2 mb-2 px-0.5")

    const icon = header?.querySelector("svg")
    expect(icon?.classList.contains("h-4")).toBe(true)
    expect(icon?.classList.contains("w-4")).toBe(true)
    expect(icon?.classList.contains("text-muted-foreground")).toBe(true)

    const label = screen.getByText("Holiday 2026")
    expect(label.className).toBe("text-sm font-medium truncate")
    expect(label.getAttribute("title")).toBe("/gallery/holiday")

    const count = screen.getByText("12 items")
    expect(count.className).toBe("text-xs text-muted-foreground shrink-0")
  })

  it("renders no action slot when no action is provided", () => {
    renderEn(
      <GridSection icon={Folder} label="Photos" count="1 item">
        <div />
      </GridSection>
    )

    expect(screen.queryByText("Bulk action")).toBeNull()
  })

  it("renders the action right-aligned when provided", () => {
    renderEn(
      <GridSection icon={Folder} label="Photos" count="1 item" action={<button>Bulk action</button>}>
        <div />
      </GridSection>
    )

    // The action slot renders the caller-provided node directly inside the
    // header; right alignment is the caller's wrapper (as in CalendarImageGrid).
    const action = screen.getByText("Bulk action")
    expect(action.closest(".flex.items-center")).not.toBeNull()
    expect(action.parentElement?.tagName).toBe("DIV")
  })

  it("passes the section id and extra class through to the wrapper", () => {
    const { container } = renderEn(
      <GridSection icon={Folder} label="Photos" count="1 item" id="date-group-2026-01-01" className="mb-6">
        <div />
      </GridSection>
    )

    const wrapper = container.firstElementChild
    expect(wrapper?.id).toBe("date-group-2026-01-01")
    expect(wrapper?.classList.contains("mb-6")).toBe(true)
  })
})

// ── Section-grid parity between the folder-grouped gallery and trash grids ──

vi.mock("./ImageTile", () => ({
  ImageTile: ({ image }: { image: GalleryImageDTO }) => (
    <div data-slot="gallery-tile" data-testid={`tile-${image.id}`} />
  ),
}))

vi.mock("@/components/trash/TrashTile", () => ({
  TrashTile: ({ item }: { item: TrashItemDTO }) => (
    <div data-slot="gallery-tile" data-testid={`trash-tile-${item.id}`} />
  ),
}))

function makeImage(id: number, dirPath: string): GalleryImageDTO {
  return {
    id,
    filename: `${id}.jpg`,
    path: `${dirPath}/${id}.jpg`,
    dirPath,
    size: 1024,
    modifiedAt: "2026-01-01T00:00:00Z",
    thumbnailPath: `/api/image/thumb/${id}`,
    missingGps: false,
  } as unknown as GalleryImageDTO
}

describe("section-grid parity (design-system.section-grid-*)", () => {
  it("folder-grouped gallery and trash groups render identical column classes", () => {
    const { container: galleryContainer } = renderEn(
      <GalleryImageGrid
        images={[makeImage(1, "/gallery/a"), makeImage(2, "/gallery/b")]}
        onImageClick={() => {}}
      />
    )
    const { container: trashContainer } = renderEn(
      <TrashTileGrid
        groups={[
          {
            date: "2026-01-01",
            label: "January 1, 2026",
            itemCount: 1,
            items: [
              {
                id: 10,
                filename: "10.jpg",
                path: "/trash/10.jpg",
                dirPath: "/trash",
                size: 1024,
                deletedAt: "2026-01-01T00:00:00Z",
              } as unknown as TrashItemDTO,
            ],
          },
        ]}
        onView={() => {}}
        onRestore={() => {}}
      />
    )

    const galleryGrids = [...galleryContainer.querySelectorAll('[class*="grid-cols-3"]')]
    const trashGrids = [...trashContainer.querySelectorAll('[class*="grid-cols-3"]')]
    expect(galleryGrids.length).toBe(2)
    expect(trashGrids.length).toBe(1)
    for (const grid of galleryGrids) {
      expect(grid.className).toBe(GRID_COLUMNS)
    }
    for (const grid of trashGrids) {
      expect(grid.className).toBe(GRID_COLUMNS)
    }
    // Identical responsive column set at every breakpoint.
    expect(galleryGrids[0].className).toBe(trashGrids[0].className)
  })

  it("folder-grouped gallery and trash groups render the same header structure", () => {
    const { container: galleryContainer } = renderEn(
      <GalleryImageGrid
        images={[makeImage(1, "/gallery/a")]}
        onImageClick={() => {}}
      />
    )
    const { container: trashContainer } = renderEn(
      <TrashTileGrid
        groups={[
          {
            date: "2026-01-01",
            label: "January 1, 2026",
            itemCount: 1,
            items: [
              {
                id: 10,
                filename: "10.jpg",
                path: "/trash/10.jpg",
                dirPath: "/trash",
                size: 1024,
                deletedAt: "2026-01-01T00:00:00Z",
              } as unknown as TrashItemDTO,
            ],
          },
        ]}
        onView={() => {}}
        onRestore={() => {}}
      />
    )

    const galleryHeader = galleryContainer.querySelector("div.flex.items-center.gap-2") as HTMLElement
    const trashHeader = trashContainer.querySelector("div.flex.items-center.gap-2") as HTMLElement
    expect(galleryHeader).not.toBeNull()
    expect(trashHeader).not.toBeNull()

    // Same element structure: icon + label + count, differing only in content.
    expect(galleryHeader.className).toBe(trashHeader.className)
    expect(galleryHeader.children.length).toBe(trashHeader.children.length)
    expect(galleryHeader.children[0].tagName).toBe(trashHeader.children[0].tagName)
    // Same icon element structure and styling classes (lucide adds an
    // icon-name class that legitimately differs per section icon).
    const iconClasses = (el: Element) =>
      [...el.classList].filter((c) => c !== "lucide" && !c.startsWith("lucide-")).sort().join(" ")
    expect(iconClasses(galleryHeader.children[0])).toBe(iconClasses(trashHeader.children[0]))
    expect(galleryHeader.children[1].className).toBe(trashHeader.children[1].className)
    expect(galleryHeader.children[2].className).toBe(trashHeader.children[2].className)
    expect(galleryHeader.children[1].textContent).not.toBe(trashHeader.children[1].textContent)
  })
})