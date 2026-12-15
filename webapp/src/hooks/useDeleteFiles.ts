import { useCallback, useEffect, useRef, useState } from "react"
import { toast } from "sonner"
import { deleteFiles } from "@/api/endpoints"
import { useSettings } from "@/providers/useSettings"
import { useTranslation } from "@/i18n"

export interface UseDeleteFilesOptions {
  /** File paths to delete. */
  filePaths: string[]
  /** Whether to move to trash; permanent delete when false or trash unset. */
  useTrash: boolean
  /** Called after a successful delete (before toasts). */
  onDeleted?: (result: { success: number; failed: number }) => void
  /** Called when the user cancels the permanent confirmation. */
  onPermanentCancel?: () => void
  /** Id suffix for the permanent-confirm checkbox id (reserved for callers). */
  idSuffix?: string
}

export interface UseDeleteFilesResult {
  /** Whether a delete request is in flight. */
  isDeleting: boolean
  /** Whether the permanent-delete confirmation dialog is open. */
  permanentConfirmOpen: boolean
  /** Open the permanent-delete confirmation. */
  requestPermanentConfirm: () => void
  /** Close the permanent-delete confirmation. */
  closePermanentConfirm: () => void
  /**
   * Execute the delete. When trash is enabled and configured it deletes
   * immediately; otherwise it opens the permanent confirmation first.
   */
  confirmDelete: () => Promise<void>
}

/**
 * Shared delete workflow hook: owns the in-flight state, the trash toggle
 * effect and the permanent-delete confirmation gate around `deleteFiles`,
 * and reports success/failure through the existing toast keys.
 */
export function useDeleteFiles({
  filePaths,
  useTrash,
  onDeleted,
  onPermanentCancel,
}: UseDeleteFilesOptions): UseDeleteFilesResult {
  const { trashDir } = useSettings()
  const { t } = useTranslation()
  const [isDeleting, setIsDeleting] = useState(false)
  const [permanentConfirmOpen, setPermanentConfirmOpen] = useState(false)
  const latestRef = useRef({ filePaths, useTrash, onDeleted, onPermanentCancel })

  // Keep the ref in sync after each render (refs must not be written in render).
  useEffect(() => {
    latestRef.current = { filePaths, useTrash, onDeleted, onPermanentCancel }
  })

  const executeDelete = useCallback(async () => {
    const { filePaths: paths, useTrash: trash, onDeleted: deleted } = latestRef.current
    if (paths.length === 0) return
    setPermanentConfirmOpen(false)
    setIsDeleting(true)
    try {
      const result = await deleteFiles({
        filePaths: paths,
        trashDir: trash ? trashDir ?? "" : "",
      })
      if (result.failed > 0) {
        toast.info(t("deleteFiles.successWithFailed", { count: result.success, failed: result.failed }))
      } else {
        toast.success(t("deleteFiles.success", { count: result.success }))
      }
      deleted?.(result)
    } catch (err) {
      console.error("Failed to delete files:", err)
      toast.error(t("deleteFiles.errorFailed"))
    } finally {
      setIsDeleting(false)
    }
  }, [trashDir, t])

  const confirmDelete = useCallback(async () => {
    const { useTrash: trash } = latestRef.current
    // Second pass: confirmation already open (or explicitly re-confirmed).
    if (permanentConfirmOpen) {
      await executeDelete()
      return
    }
    if (!trash || !trashDir) {
      setPermanentConfirmOpen(true)
      return
    }
    await executeDelete()
  }, [executeDelete, trashDir, permanentConfirmOpen])

  const requestPermanentConfirm = useCallback(() => {
    setPermanentConfirmOpen(true)
  }, [])

  const closePermanentConfirm = useCallback(() => {
    setPermanentConfirmOpen(false)
    onPermanentCancel?.()
  }, [onPermanentCancel])

  return {
    isDeleting,
    permanentConfirmOpen,
    requestPermanentConfirm,
    closePermanentConfirm,
    confirmDelete,
  }
}