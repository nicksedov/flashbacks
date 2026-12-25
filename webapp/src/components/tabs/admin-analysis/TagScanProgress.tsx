import { ProgressIndicator } from "@/components/ui/progress"
import { useTranslation } from "@/i18n"
import type { TagScanStatusResponse } from "@/types"

/**
 * Shared Automatic Image Tagging progress display. Renders through the common
 * {@link ProgressIndicator} primitive so the scan and tagging bars stay in sync.
 */
export function TagScanProgress({ status }: { status: TagScanStatusResponse }) {
  const { t } = useTranslation()
  const value =
    status.total > 0 ? Math.min(100, Math.round((status.scanned / status.total) * 100)) : undefined
  const statsText = `${status.scanned} ${t("tagScan.of")} ${status.total} ${t("tagScan.images")}`
  return <ProgressIndicator value={value} statsText={statsText} />
}