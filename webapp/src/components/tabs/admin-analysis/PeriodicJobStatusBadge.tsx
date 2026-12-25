import { useTranslation } from "@/i18n"
import type { PeriodicJobState } from "@/lib/periodic-job-status"
import { PERIODIC_JOB_STATE_CLASSES, PERIODIC_JOB_STATE_LABELS } from "./constants"

/** Shared status badge of the periodic background-task cards. */
export function PeriodicJobStatusBadge({ state }: { state: PeriodicJobState }) {
  const { t } = useTranslation()
  return (
    <span
      data-slot="periodic-job-status-badge"
      data-state={state}
      className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium ${PERIODIC_JOB_STATE_CLASSES[state]}`}
    >
      {t(PERIODIC_JOB_STATE_LABELS[state])}
    </span>
  )
}