import { useTranslation } from "@/i18n"
import { deriveTagScanState } from "@/lib/tag-scan-status"
import type { TagScanStatusResponse } from "@/types"
import { TAG_SCAN_STATE_CLASSES, TAG_SCAN_STATE_LABELS } from "./constants"

/** Status badge of the automatic image tagging job. */
export function TagScanStatusBadge({ status }: { status: TagScanStatusResponse }) {
  const { t } = useTranslation()
  const state = deriveTagScanState(status)
  return (
    <span
      data-slot="tag-scan-status-badge"
      data-state={state}
      className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium ${TAG_SCAN_STATE_CLASSES[state]}`}
    >
      {t(TAG_SCAN_STATE_LABELS[state])}
    </span>
  )
}