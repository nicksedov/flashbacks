import { ProgressIndicator } from "@/components/ui/progress"

interface PeriodicJobProgressProps {
  /** Items the job has processed in the current pass. */
  processed: number
  /** Items of the current pass; 0 or unknown renders an indeterminate bar. */
  total: number
  /** Pre-localized statistics text shown beside the bar (e.g. "12 of 52 images"). */
  statsText: string
}

/**
 * Shared progress display of the periodic background-task cards. Renders
 * through the common {@link ProgressIndicator} primitive so the bars stay in
 * sync with every other scan-style progress display.
 */
export function PeriodicJobProgress({ processed, total, statsText }: PeriodicJobProgressProps) {
  const value = total > 0 ? Math.min(100, Math.round((processed / total) * 100)) : undefined
  return <ProgressIndicator value={value} statsText={statsText} />
}