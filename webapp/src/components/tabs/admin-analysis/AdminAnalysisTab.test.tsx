import { describe, it, expect, vi, beforeEach } from "vitest"
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react"
import { AdminAnalysisTab } from "./AdminAnalysisTab"
import { hasClass } from "@/test/dom"
import type { FaceStatusResponse, LlmSettingsResponse, TagScanStatusResponse } from "@/types"

// Controls which locale the mocked translator resolves.
const languageState = vi.hoisted(() => ({ language: "en" as "en" | "ru" }))

const endpoints = vi.hoisted(() => ({
  fetchLlmSettings: vi.fn(),
  fetchLlmModels: vi.fn(),
  updateLlmSettings: vi.fn(() => Promise.resolve({ message: "ok" })),
  fetchOCRStatus: vi.fn(() => Promise.resolve({ status: { enabled: false, health: "unknown" } })),
  fetchOcrClassificationStatus: vi.fn(() =>
    Promise.resolve({ processing: false, progress: "", filesProcessed: 0, totalFiles: 0 })
  ),
  startOcrClassification: vi.fn(),
  startOcrClassificationChanges: vi.fn(),
  stopOcrClassification: vi.fn(),
  fetchSettings: vi.fn(() => Promise.resolve({ ocrConcurrentRequests: 4 })),
  updateSettings: vi.fn(() => Promise.resolve({})),
  fetchSyncStatus: vi.fn(() => Promise.resolve({ running: false, syncInProgress: false })),
  fetchExifServiceStatus: vi.fn(() => Promise.resolve({ enabled: false, health: "unknown" })),
  fetchTagScanStatus: vi.fn((): Promise<TagScanStatusResponse | null> => Promise.resolve(null)),
  pauseTagScan: vi.fn(),
  resumeTagScan: vi.fn(),
  fetchFacesStatus: vi.fn((): Promise<FaceStatusResponse | null> => Promise.resolve(null)),
  startFaces: vi.fn(() => Promise.resolve({ message: "ok" })),
  stopFaces: vi.fn(() => Promise.resolve({ message: "ok" })),
  probeEmbeddingDimension: vi.fn(() => Promise.resolve({ dimension: 1024 })),
}))

vi.mock("@/api/endpoints", () => endpoints)

// Resolve real strings so the stale-notice assertions check the shipped copy.
// `translate` is created once so `t` keeps a stable identity across renders;
// an unstable `t` would re-trigger the tab's initial-load effect.
vi.mock("@/i18n", async () => {
  const en = await import("@/i18n/translations.en")
  const ru = await import("@/i18n/translations.ru")
  const translate = (key: string, vars?: Record<string, unknown>) => {
    const dictionary = (
      languageState.language === "ru" ? ru.translationsRu : en.translationsEn
    ) as Record<string, string>
    const text = dictionary[key] ?? key
    if (!vars) return text
    return text.replace(/\{\{?\s*(\w+)\s*\}?\}/g, (_match, name: string) => String(vars[name] ?? ""))
  }
  const useTranslation = () => ({ language: languageState.language, t: translate })
  return { useTranslation }
})

vi.mock("sonner", () => ({
  toast: { success: vi.fn(), error: vi.fn(), info: vi.fn() },
}))

vi.mock("@/components/settings/SyncHistoryDialog", () => ({
  SyncHistoryDialog: () => null,
}))

const settings: LlmSettingsResponse = {
  instruments: [
    { type: "chat", providerId: 1, model: "minicpm-v", providerAlias: "ollama_1", providerName: "ollama" },
    { type: "vl", providerId: 1, model: "minicpm-v", providerAlias: "ollama_1", providerName: "ollama" },
    { type: "ocr", providerId: 1, model: "minicpm-v", providerAlias: "ollama_1", providerName: "ollama" },
    { type: "image_edit", providerId: 1, model: "minicpm-v", providerAlias: "ollama_1", providerName: "ollama" },
    { type: "embedding", providerId: 1, model: "qwen3-embedding:4b", providerAlias: "ollama_1", providerName: "ollama" },
  ],
  tagScan: { enabled: false, days: "1,2,3", startHour: 23, startMinute: 0, endHour: 7, endMinute: 0, timezoneOffset: 0 },
  faceRecognition: { enabled: false, days: "1,2,3,4,5", startHour: 22, startMinute: 0, endHour: 7, endMinute: 0, timezoneOffset: 0 },
  embedding: { dimension: 1024, batchSize: 50 },
  providers: [
    { id: 1, alias: "ollama_1", name: "ollama", apiUrl: "http://localhost:11434", apiKey: "", cachedModels: null },
  ],
}

beforeEach(() => {
  vi.clearAllMocks()
  languageState.language = "en"
  endpoints.fetchLlmSettings.mockResolvedValue(settings)
})

describe("AdminAnalysisTab tagging schedule", () => {
  // taggingCard returns the Automatic Image Tagging card element.
  async function taggingCard(): Promise<HTMLElement> {
    const title = await screen.findByText("Automatic Image Tagging")
    const card = title.closest(".rounded-lg")
    if (!(card instanceof HTMLElement)) {
      throw new Error("tagging card not found")
    }
    return card
  }

  // design-system.schedule-editor-shared (tagging side)
  it("renders the tagging schedule through the shared schedule editor", async () => {
    endpoints.fetchLlmSettings.mockResolvedValue({
      ...settings,
      tagScan: { ...settings.tagScan, enabled: true },
    })

    render(<AdminAnalysisTab />)

    const card = await taggingCard()
    expect(within(card).queryByText("Automatic Image Tagging")).not.toBeNull()
    expect(card.querySelector('[data-slot="schedule-editor"]')).not.toBeNull()
  })

  // tag-scan-schedule.days-saved-from-ui
  it("saves the selected weekday together with the tagging schedule", async () => {
    endpoints.fetchLlmSettings.mockResolvedValue({
      ...settings,
      tagScan: { ...settings.tagScan, enabled: true },
    })

    render(<AdminAnalysisTab />)

    const card = await taggingCard()
    const thursday = within(card).getByLabelText("Thu")
    fireEvent.click(thursday)

    const saveButton = within(card).getByRole("button", { name: "Save" })
    // The save action sits in the schedule editor's time row, like the sync
    // section, and matches the h-9 hour/minute select fields.
    expect(saveButton.closest('[data-slot="schedule-time-row"]')).not.toBeNull()
    expect(hasClass(saveButton, "h-9")).toBe(true)

    fireEvent.click(saveButton)

    await waitFor(() =>
      expect(endpoints.updateLlmSettings).toHaveBeenCalledWith(
        expect.objectContaining({ tagScanDays: "1,2,3,4" })
      )
    )
  })

  // tag-scan-schedule.waiting-outside-window
  it("shows the waiting status outside the scheduling window", async () => {
    endpoints.fetchLlmSettings.mockResolvedValue({
      ...settings,
      tagScan: { ...settings.tagScan, enabled: true },
    })
    endpoints.fetchTagScanStatus.mockResolvedValue({
      running: true,
      paused: false,
      enabled: true,
      schedule: "23:00 - 07:00",
      windowOpen: false,
      scanned: 12,
      remaining: 40,
      total: 52,
    })

    render(<AdminAnalysisTab />)

    const card = await taggingCard()
    expect(await within(card).findByText("Waiting")).not.toBeNull()
    expect(within(card).queryByText("Running")).toBeNull()
    // The pause action stays visible but cannot be used until scanning starts.
    const pauseButton = within(card).getByRole("button", { name: "Pause" })
    expect((pauseButton as HTMLButtonElement).disabled).toBe(true)
  })

  // tag-scan-schedule.running-inside-window
  it("shows the running status inside the scheduling window", async () => {
    endpoints.fetchLlmSettings.mockResolvedValue({
      ...settings,
      tagScan: { ...settings.tagScan, enabled: true },
    })
    endpoints.fetchTagScanStatus.mockResolvedValue({
      running: true,
      paused: false,
      enabled: true,
      schedule: "23:00 - 07:00",
      windowOpen: true,
      scanned: 12,
      remaining: 40,
      total: 52,
    })

    render(<AdminAnalysisTab />)

    const card = await taggingCard()
    expect(await within(card).findByText("Running")).not.toBeNull()
    const pauseButton = within(card).getByRole("button", { name: "Pause" })
    expect((pauseButton as HTMLButtonElement).disabled).toBe(false)
  })

  // tag-scan-schedule.paused-wins-over-window
  it("keeps the paused status when paused outside the scheduling window", async () => {
    endpoints.fetchLlmSettings.mockResolvedValue({
      ...settings,
      tagScan: { ...settings.tagScan, enabled: true },
    })
    endpoints.fetchTagScanStatus.mockResolvedValue({
      running: true,
      paused: true,
      enabled: true,
      schedule: "23:00 - 07:00",
      windowOpen: false,
      scanned: 12,
      remaining: 40,
      total: 52,
    })

    render(<AdminAnalysisTab />)

    const card = await taggingCard()
    expect(await within(card).findByText("Paused")).not.toBeNull()
  })
})

describe("periodic task cards", () => {
  // bothCardsEnabled seeds the schedule forms with both periodic jobs enabled
  // so their status sections render.
  function bothCardsEnabled() {
    endpoints.fetchLlmSettings.mockResolvedValue({
      ...settings,
      tagScan: { ...settings.tagScan, enabled: true },
      faceRecognition: { ...settings.faceRecognition, enabled: true },
    })
  }

  // cardByTitle returns the card element that owns a card heading.
  async function cardByTitle(title: string): Promise<HTMLElement> {
    const heading = await screen.findByText(title)
    const card = heading.closest(".rounded-lg")
    if (!(card instanceof HTMLElement)) {
      throw new Error(`card ${title} not found`)
    }
    return card
  }

  // statusBadge returns the shared status badge inside a card.
  function statusBadge(card: HTMLElement): HTMLElement {
    const badge = card.querySelector('[data-slot="periodic-job-status-badge"]')
    if (!(badge instanceof HTMLElement)) {
      throw new Error("periodic-job-status-badge not found")
    }
    return badge
  }

  // tagStatus builds a tagging status payload with sane defaults.
  function tagStatus(overrides: Partial<TagScanStatusResponse> = {}): TagScanStatusResponse {
    return {
      running: true,
      paused: false,
      enabled: true,
      schedule: "23:00 - 07:00",
      windowOpen: true,
      scanned: 12,
      remaining: 40,
      total: 52,
      ...overrides,
    }
  }

  // faceStatus builds a face recognition status payload with sane defaults.
  function faceStatus(overrides: Partial<FaceStatusResponse> = {}): FaceStatusResponse {
    return { running: true, processed: 5, total: 10, windowOpen: true, ...overrides }
  }

  // design-system.periodic-card-waiting-outside-window
  it("renders a running job outside its window as waiting", async () => {
    bothCardsEnabled()
    endpoints.fetchTagScanStatus.mockResolvedValue(tagStatus({ windowOpen: false }))
    endpoints.fetchFacesStatus.mockResolvedValue(faceStatus({ windowOpen: false }))

    render(<AdminAnalysisTab />)

    const tagging = await cardByTitle("Automatic Image Tagging")
    const faces = await cardByTitle("Face Recognition")
    // The running loop outside the window reads as waiting, not running.
    expect(statusBadge(tagging).textContent).toBe("Waiting")
    expect(statusBadge(tagging).getAttribute("data-state")).toBe("waiting")
    expect(statusBadge(faces).textContent).toBe("Waiting")
    expect(statusBadge(faces).getAttribute("data-state")).toBe("waiting")
  })

  // design-system.periodic-card-stopped
  it("renders a stopped job as stopped inside and outside its window", async () => {
    bothCardsEnabled()
    // Stopped inside the window (tagging card) and stopped outside it (face
    // card): the stopped state outranks the schedule window in both cases.
    endpoints.fetchTagScanStatus.mockResolvedValue(tagStatus({ running: false, windowOpen: true }))
    endpoints.fetchFacesStatus.mockResolvedValue(faceStatus({ running: false, windowOpen: false }))

    render(<AdminAnalysisTab />)

    const tagging = await cardByTitle("Automatic Image Tagging")
    const faces = await cardByTitle("Face Recognition")
    expect(statusBadge(tagging).textContent).toBe("Stopped")
    expect(statusBadge(tagging).getAttribute("data-state")).toBe("stopped")
    expect(statusBadge(faces).textContent).toBe("Stopped")
    expect(statusBadge(faces).getAttribute("data-state")).toBe("stopped")
  })

  // design-system.periodic-card-shared-badge
  it("renders the same status badge primitive on both cards", async () => {
    bothCardsEnabled()
    endpoints.fetchTagScanStatus.mockResolvedValue(tagStatus())
    endpoints.fetchFacesStatus.mockResolvedValue(faceStatus())

    render(<AdminAnalysisTab />)

    await cardByTitle("Face Recognition")
    // One shared badge primitive per periodic card …
    expect(document.querySelectorAll('[data-slot="periodic-job-status-badge"]')).toHaveLength(2)
    // … and the hand-rolled tagging-only badge is gone.
    expect(document.querySelectorAll('[data-slot="tag-scan-status-badge"]')).toHaveLength(0)
  })

  // design-system.periodic-card-status-row
  it("keeps badge, counters and actions in one inset status row", async () => {
    bothCardsEnabled()
    endpoints.fetchTagScanStatus.mockResolvedValue(
      tagStatus({ windowOpen: false, nextRunAt: "2026-10-22T22:00:00+03:00" })
    )
    endpoints.fetchFacesStatus.mockResolvedValue(faceStatus())

    render(<AdminAnalysisTab />)

    const tagging = await cardByTitle("Automatic Image Tagging")
    const row = tagging.querySelector('[data-slot="periodic-job-status-row"]')
    expect(row).not.toBeNull()
    const rowElement = row as HTMLElement
    // Badge, counter line and lifecycle actions share the one inset row …
    expect(within(rowElement).queryByText("Waiting")).not.toBeNull()
    expect(within(rowElement).queryByText("12 of 52 images")).not.toBeNull()
    expect(within(rowElement).queryByRole("button", { name: "Pause" })).not.toBeNull()
    // … while the progress indicator and the next-run line stack below it.
    expect(rowElement.querySelector('[data-slot="progress-indicator"]')).toBeNull()
    expect(rowElement.querySelector('[data-slot="periodic-job-next-run"]')).toBeNull()
    expect(tagging.querySelector('[data-slot="progress-indicator"]')).not.toBeNull()
    expect(tagging.querySelector('[data-slot="periodic-job-next-run"]')).not.toBeNull()
  })

  // design-system.periodic-card-progress
  it("renders the face progress through the shared progress indicator", async () => {
    bothCardsEnabled()
    endpoints.fetchTagScanStatus.mockResolvedValue(tagStatus())
    endpoints.fetchFacesStatus.mockResolvedValue(faceStatus({ processed: 5, total: 10 }))

    render(<AdminAnalysisTab />)

    const faces = await cardByTitle("Face Recognition")
    const indicator = faces.querySelector('[data-slot="progress-indicator"]')
    expect(indicator).not.toBeNull()
    expect((indicator as HTMLElement).getAttribute("data-state")).toBe("determinate")
  })

  // design-system.periodic-card-next-run
  it("shows the next run date and time from the status", async () => {
    bothCardsEnabled()
    const nextRunAt = "2026-10-22T22:00:00+03:00"
    endpoints.fetchTagScanStatus.mockResolvedValue(tagStatus({ windowOpen: false, nextRunAt }))
    endpoints.fetchFacesStatus.mockResolvedValue(faceStatus())

    render(<AdminAnalysisTab />)

    const tagging = await cardByTitle("Automatic Image Tagging")
    const line = tagging.querySelector('[data-slot="periodic-job-next-run"]')
    expect(line).not.toBeNull()
    // Assert through the same Intl call the component uses, not a literal, so
    // the test does not depend on the ICU build.
    const expected = new Intl.DateTimeFormat("en-US", {
      weekday: "short",
      day: "numeric",
      month: "short",
      hour: "2-digit",
      minute: "2-digit",
    }).format(new Date(nextRunAt))
    expect(line!.textContent).toContain("Next run")
    expect(line!.textContent).toContain(expected)
  })

  // design-system.periodic-card-labels-localized
  it("shows status and next-run labels in Russian", async () => {
    languageState.language = "ru"
    bothCardsEnabled()
    endpoints.fetchTagScanStatus.mockResolvedValue(
      tagStatus({ windowOpen: false, nextRunAt: "2026-10-22T22:00:00+03:00" })
    )
    endpoints.fetchFacesStatus.mockResolvedValue(faceStatus({ windowOpen: false }))

    render(<AdminAnalysisTab />)

    const tagging = await cardByTitle("Автоматическое тегирование изображений")
    expect(statusBadge(tagging).textContent).toBe("Ожидает")
    const line = tagging.querySelector('[data-slot="periodic-job-next-run"]')
    expect(line).not.toBeNull()
    expect(line!.textContent).toContain("Следующий запуск")
  })
})
describe("AdminAnalysisTab sync schedule", () => {
  // design-system.schedule-editor-shared (sync side)
  it("renders the sync schedule through the shared schedule editor", () => {
    const { container } = render(<AdminAnalysisTab />)

    const editor = container.querySelector('[data-slot="schedule-editor"]')
    expect(editor).not.toBeNull()
    expect(container.querySelectorAll('[data-slot="schedule-day"]')).toHaveLength(7)

    // The save action sits in the schedule editor's time row and matches the
    // h-9 hour/minute select fields.
    const saveButton = within(editor as HTMLElement).getByRole("button", { name: "Save" })
    expect(saveButton.closest('[data-slot="schedule-time-row"]')).not.toBeNull()
    expect(hasClass(saveButton, "h-9")).toBe(true)
  })

  it("describes the background sync steps and change handling", () => {
    render(<AdminAnalysisTab />)

    const details = document.querySelector('[data-slot="sync-schedule-details"]')
    expect(details).not.toBeNull()
    expect(details?.textContent).toContain("How the background sync works")
    expect(details?.textContent).toContain("New file")
    expect(details?.textContent).toContain("Modified file")
    expect(details?.textContent).toContain("Moved file")
    expect(details?.textContent).toContain("Deleted file")
  })
})
