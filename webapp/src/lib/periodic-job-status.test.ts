import { describe, expect, it } from "vitest"
import { derivePeriodicJobState } from "./periodic-job-status"
import type { PeriodicJobStatusInputs } from "./periodic-job-status"

// status builds a job-status input with sane defaults for one assertion.
function status(overrides: Partial<PeriodicJobStatusInputs>): PeriodicJobStatusInputs {
  return {
    paused: false,
    running: true,
    windowOpen: true,
    ...overrides,
  }
}

describe("derivePeriodicJobState", () => {
  it("reports running inside the schedule window", () => {
    expect(derivePeriodicJobState(status({ running: true, windowOpen: true }))).toBe("running")
  })

  it("reports waiting outside the schedule window even while the loop is started", () => {
    expect(derivePeriodicJobState(status({ running: true, windowOpen: false }))).toBe("waiting")
  })

  it("keeps an explicit pause over the schedule state", () => {
    expect(derivePeriodicJobState(status({ paused: true, windowOpen: false }))).toBe("paused")
    expect(derivePeriodicJobState(status({ paused: true, windowOpen: true }))).toBe("paused")
  })

  it("reports stopped when the manager is not running inside an open window", () => {
    expect(derivePeriodicJobState(status({ running: false, windowOpen: true }))).toBe("stopped")
  })

  it("reports stopped outside the window instead of waiting", () => {
    expect(derivePeriodicJobState(status({ running: false, windowOpen: false }))).toBe("stopped")
  })
})