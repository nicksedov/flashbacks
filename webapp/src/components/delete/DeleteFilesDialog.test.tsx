import { describe, it, expect, vi, beforeEach } from "vitest"
import { render, screen, fireEvent, waitFor } from "@testing-library/react"
import { I18nProvider } from "@/i18n/I18nProvider"
import { DeleteFilesDialog } from "./DeleteFilesDialog"
import { deleteFiles } from "@/api/endpoints"

vi.mock("@/api/endpoints", () => ({
  deleteFiles: vi.fn(),
}))

vi.mock("@/providers/useSettings", () => ({
  useSettings: () => ({ trashDir: "/data/trash" }),
}))

beforeEach(() => {
  vi.mocked(deleteFiles).mockReset()
})

function renderEn(node: React.ReactNode) {
  return render(<I18nProvider language="en">{node}</I18nProvider>)
}

describe("DeleteFilesDialog", () => {
  it("presents the shared contract with the trash toggle and warning", () => {
    renderEn(
      <DeleteFilesDialog
        count={3}
        open={true}
        onCancel={vi.fn()}
        onConfirm={vi.fn()}
        useTrash={true}
        onUseTrashChange={vi.fn()}
        trashDir="/data/trash"
      />
    )

    expect(screen.getByText("Delete Selected Files")).toBeTruthy()
    expect(screen.getByText("This action will delete 3 file(s).")).toBeTruthy()
    expect(screen.getByText("Move to trash")).toBeTruthy()
    // Warning block is present with the destructive styling.
    const warning = screen.getByText(/cannot be easily recovered/)
    expect(warning.closest(".bg-destructive\\/10")).not.toBeNull()
  })

  it("shows the trash-not-configured hint when trash is enabled but unset", () => {
    renderEn(
      <DeleteFilesDialog
        count={1}
        open={true}
        onCancel={vi.fn()}
        onConfirm={vi.fn()}
        useTrash={true}
        onUseTrashChange={vi.fn()}
        trashDir={undefined}
      />
    )

    expect(
      screen.getByText("Trash directory is not configured. Set it in Settings.")
    ).toBeTruthy()
  })

  it("keeps the idSuffix on the trash checkbox id", () => {
    renderEn(
      <DeleteFilesDialog
        count={2}
        open={true}
        onCancel={vi.fn()}
        onConfirm={vi.fn()}
        useTrash={true}
        onUseTrashChange={vi.fn()}
        trashDir="/data/trash"
        idSuffix="-smart"
      />
    )

    const checkbox = document.getElementById("bulk-delete-use-trash-smart")
    expect(checkbox).not.toBeNull()
    // The label points at the suffixed checkbox.
    const label = screen.getByText("Move to trash")
    expect((label as HTMLLabelElement).htmlFor).toBe("bulk-delete-use-trash-smart")
  })

  it("reports the trash choice through onConfirm in presentational mode", () => {
    const onConfirm = vi.fn()
    renderEn(
      <DeleteFilesDialog
        count={2}
        open={true}
        onCancel={vi.fn()}
        onConfirm={onConfirm}
        useTrash={true}
        onUseTrashChange={vi.fn()}
        trashDir="/data/trash"
      />
    )

    fireEvent.click(screen.getByRole("button", { name: "Delete Files" }))
    expect(onConfirm).toHaveBeenCalledTimes(1)
    expect(deleteFiles).not.toHaveBeenCalled()
  })

  it("owns the delete call and toasts the result in modal mode", async () => {
    vi.mocked(deleteFiles).mockResolvedValue({ success: 2, failed: 0 } as never)
    const onSuccess = vi.fn()
    const onComplete = vi.fn()
    const onCancel = vi.fn()

    renderEn(
      <DeleteFilesDialog
        count={2}
        open={true}
        onCancel={onCancel}
        onConfirm={vi.fn()}
        useTrash={true}
        onUseTrashChange={vi.fn()}
        trashDir="/data/trash"
        selectedPaths={["/photos/a.jpg", "/photos/b.jpg"]}
        onSuccess={onSuccess}
        onComplete={onComplete}
      />
    )

    fireEvent.click(screen.getByRole("button", { name: "Delete Files" }))

    await waitFor(() =>
      expect(deleteFiles).toHaveBeenCalledWith({
        filePaths: ["/photos/a.jpg", "/photos/b.jpg"],
        trashDir: "/data/trash",
      })
    )
    await waitFor(() => expect(onSuccess).toHaveBeenCalledTimes(1))
    expect(onSuccess.mock.calls[0][0]).toContain("2")
    expect(onComplete).toHaveBeenCalledTimes(1)
    expect(onCancel).toHaveBeenCalledTimes(1)
  })

  it("asks for permanent confirmation before deleting when trash is off", () => {
    renderEn(
      <DeleteFilesDialog
        count={1}
        open={true}
        onCancel={vi.fn()}
        onConfirm={vi.fn()}
        useTrash={false}
        onUseTrashChange={vi.fn()}
        trashDir="/data/trash"
        selectedPaths={["/photos/a.jpg"]}
        onSuccess={vi.fn()}
        onComplete={vi.fn()}
      />
    )

    fireEvent.click(screen.getByRole("button", { name: "Delete Files" }))

    // No delete yet — the permanent confirmation is shown instead.
    expect(deleteFiles).not.toHaveBeenCalled()
    expect(
      screen.getByText(
        "Trash is disabled. Files will be PERMANENTLY deleted. Continue?"
      )
    ).toBeTruthy()
  })
})