/** States of a periodic background job shown in the Analysis tab cards. */
export type PeriodicJobState = "running" | "paused" | "waiting" | "stopped"

/** The job-status fields needed to derive a periodic job's state. */
export interface PeriodicJobStatusInputs {
  /** An explicit pause (tagging-only control) outranks everything. */
  paused?: boolean
  /** Whether the job's background loop is started. */
  running: boolean
  /** Whether the current local time falls inside the job's schedule window. */
  windowOpen: boolean
}

/**
 * derivePeriodicJobState maps a job status payload onto the state the
 * administrator sees, with the same precedence in every periodic
 * background-task card: an explicit pause wins; a job that is not running is
 * stopped regardless of the schedule window; a running job outside the
 * configured window is waiting rather than running, because the loop only
 * works inside the selected weekdays and hours.
 */
export function derivePeriodicJobState(status: PeriodicJobStatusInputs): PeriodicJobState {
  if (status.paused) return "paused"
  if (!status.running) return "stopped"
  if (!status.windowOpen) return "waiting"
  return "running"
}