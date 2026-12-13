import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { ConfirmDialog } from "@/components/ui/confirm-dialog"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Label } from "@/components/ui/label"
import { useTranslation } from "@/i18n"
import { useDeleteFiles } from "@/hooks/useDeleteFiles"

export interface DeleteFilesDialogProps {
  /** Number of files selected for deletion. */
  count: number
  /** Whether the dialog is open. */
  open: boolean
  /** Called when the dialog is dismissed without deleting. */
  onCancel: () => void
  /** Called when the user confirms deletion. */
  onConfirm: () => void
  /** Whether to use trash. */
  useTrash: boolean
  /** Called when the useTrash toggle changes. */
  onUseTrashChange: (useTrash: boolean) => void
  /** The configured trash directory path (empty string or undefined if not set). */
  trashDir: string | undefined
  /** Whether a delete operation is in progress. */
  loading?: boolean
  /** Optional unique id suffix for the checkbox (to avoid id conflicts when multiple dialogs exist). */
  idSuffix?: string
  /**
   * When provided, the dialog owns the delete call itself (modal entry
   * point): it runs `deleteFiles` for `selectedPaths`, invokes `onSuccess`
   * with the result message and `onComplete` afterwards. When omitted, the
   * dialog is purely presentational and reports the user's choice through
   * `onConfirm`.
   */
  selectedPaths?: string[]
  /** Success callback for the owned submit path. */
  onSuccess?: (message: string) => void
  /** Cleanup callback for the owned submit path. */
  onComplete?: () => void
}

/**
 * Shared delete confirmation dialog with trash toggle and permanent-delete
 * confirmation. Merged from the former `BulkDeleteDialog` (presentational
 * entry point) and `DeleteFilesModal` (owned-submit entry point); both
 * entry points keep their labels, the `idSuffix` checkbox id and the
 * trash-not-configured hint.
 */
export function DeleteFilesDialog({
  count,
  open,
  onCancel,
  onConfirm,
  useTrash,
  onUseTrashChange,
  trashDir,
  loading = false,
  idSuffix = "",
  selectedPaths,
  onSuccess,
  onComplete,
}: DeleteFilesDialogProps) {
  const { t } = useTranslation()
  const checkboxId = `bulk-delete-use-trash${idSuffix}`

  const deleteWorkflow = useDeleteFiles({
    filePaths: selectedPaths ?? [],
    useTrash,
    onDeleted: (result) => {
      if (!onSuccess || !onComplete) return
      onCancel()
      const message =
        result.failed > 0
          ? t("deleteFiles.successWithFailed", { count: result.success, failed: result.failed })
          : t("deleteFiles.success", { count: result.success })
      onSuccess(message)
      onComplete()
    },
  })

  const busy = loading || deleteWorkflow.isDeleting

  const handleDelete = () => {
    if (selectedPaths && onSuccess && onComplete) {
      void deleteWorkflow.confirmDelete()
      return
    }
    onConfirm()
  }

  return (
    <>
      <Dialog open={open} onOpenChange={(next) => !busy && !next && onCancel()}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("deleteFiles.title")}</DialogTitle>
            <DialogDescription>
              {t("deleteFiles.description", { count })}
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-4">
            <div className="rounded-md bg-destructive/10 border border-destructive/20 p-3 text-sm text-destructive">
              {t("deleteFiles.warning")}
            </div>
            <div className="flex items-center gap-2">
              <Checkbox
                id={checkboxId}
                checked={useTrash}
                onCheckedChange={(checked) => onUseTrashChange(checked === true)}
              />
              <Label htmlFor={checkboxId} className="text-sm cursor-pointer">
                {t("deleteFiles.useTrash")}
              </Label>
            </div>
            {useTrash && !trashDir && (
              <p className="text-xs text-destructive">
                {t("deleteFiles.trashNotConfigured")}
              </p>
            )}
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={onCancel} disabled={busy}>
              {t("common.cancel")}
            </Button>
            <Button variant="destructive" onClick={handleDelete} disabled={busy}>
              {busy ? t("deleteFiles.deleting") : t("deleteFiles.button")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {selectedPaths && onSuccess && onComplete && (
        <ConfirmDialog
          open={deleteWorkflow.permanentConfirmOpen}
          onOpenChange={(next) => !busy && (next ? deleteWorkflow.requestPermanentConfirm() : deleteWorkflow.closePermanentConfirm())}
          title={t("deleteFiles.title")}
          description={t("deleteFiles.confirmPermanent")}
          confirmLabel={busy ? t("deleteFiles.deleting") : t("common.delete")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => void deleteWorkflow.confirmDelete()}
          loading={busy}
          destructive
        />
      )}
    </>
  )
}