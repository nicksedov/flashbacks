import { describe, it, expect } from "vitest"
import { groupImagesByDirPath } from "./paths"

interface Item {
  id: number
  dirPath: string
}

describe("groupImagesByDirPath", () => {
  it("groups items by dirPath preserving first-seen directory order", () => {
    const images: Item[] = [
      { id: 1, dirPath: "/gallery/b" },
      { id: 2, dirPath: "/gallery/a" },
      { id: 3, dirPath: "/gallery/b" },
      { id: 4, dirPath: "/gallery/c" },
    ]

    const groups = groupImagesByDirPath(images, (img) => img.dirPath)

    expect(groups.map((g) => g.dirPath)).toEqual(["/gallery/b", "/gallery/a", "/gallery/c"])
    expect(groups[0].images.map((img) => img.id)).toEqual([1, 3])
    expect(groups[1].images.map((img) => img.id)).toEqual([2])
    expect(groups[2].images.map((img) => img.id)).toEqual([4])
  })

  it("returns an empty array for an empty input", () => {
    expect(groupImagesByDirPath([], (img: Item) => img.dirPath)).toEqual([])
  })

  it("uses the dirPathOf callback rather than a fixed field", () => {
    const images = [{ id: 1, folder: "x" }, { id: 2, folder: "y" }, { id: 3, folder: "x" }]
    const groups = groupImagesByDirPath(images, (img) => img.folder)

    expect(groups.map((g) => g.dirPath)).toEqual(["x", "y"])
    expect(groups[0].images.map((img) => img.id)).toEqual([1, 3])
  })
})