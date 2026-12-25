import type { ReactNode } from "react"
import { useTranslation } from "@/i18n"
import type { Language } from "@/i18n"
import type { PeriodicJobState } from "@/lib/periodic-job-status"
import { PeriodicJobStatusBadge } from "./PeriodicJobStatusBadge"

interface PeriodicJobStatusSectionProps {
  /** Derived job state, rendered through the shared status badge. */
  state: PeriodicJobState
  /** Pre-localized counter line shown beside the badge. */
  counters: string
  /** The job's lifecycle actions (pause/resume or start/stop). */
  actions: ReactNode
  /** Job progress rendered through the shared indicator; omit when unknown. */
  progress?: ReactNode
  /** RFC 3339 timestamp of the next scheduled run; the line hides when absent. */
  nextRunAt?: string
  /** Item the job is processing right now (for example the tagged image). */
  currentItem?: string
  /** Last error the job recorded. */
  lastError?: string
}

/** Formats the next-run instant in the interface language. */
function formatNextRun(nextRunAt: string, language: Language): string {
  return new Intl.DateTimeFormat(language === "ru" ? "ru-RU" : "en-US", {
    weekday: "short",
    day: "numeric",
    month: "short",
    hour: "2-digit",
    minute: "2-digit",
  }).format(new Date(nextRunAt))
}

/**
 * Shared status section of the periodic background-task cards: one inset
 * status row (badge + counter line + lifecycle actions), then the shared
 * progress indicator, the next-run line and the current-item/last-error
 * stack below it.
 */
export function PeriodicJobStatusSection({
  state,
  counters,
  actions,
  progress,
  nextRunAt,
  currentItem,
  lastError,
}: PeriodicJobStatusSectionProps) {
  const { t, language } = useTranslation()
  return (
    <div className="space-y-2">
      <div data-slot="periodic-job-status-row" className="flex items-center gap-4 rounded-lg bg-muted p-3">
        <PeriodicJobStatusBadge state={state} />
        <div className="flex-1 text-sm text-muted-foreground">{counters}</div>
        <div className="flex gap-2">{actions}</div>
      </div>
      {progress}
      {nextRunAt && (
        <p data-slot="periodic-job-next-run" className="text-xs text-muted-foreground">
          {t("periodicJob.nextRun")}: {formatNextRun(nextRunAt, language)}
        </p>
      )}
      {currentItem && (
        <p className="text-xs text-muted-foreground">
          {t("tagScan.currentImage")}: {currentItem}
        </p>
      )}
      {lastError && (
        <p className="text-xs text-destructive">
          {t("tagScan.lastError")}: {lastError}
        </p>
      )}
    </div>
  )
}