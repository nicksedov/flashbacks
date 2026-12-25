import { describe, it, expect, vi, beforeEach } from "vitest"
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react"
import { AdminAnalysisTab } from "./AdminAnalysisTab"
import { hasClass } from "@/test/dom"
import type { FaceStatusResponse, LlmModelDTO, LlmSettingsResponse, TagScanStatusResponse } from "@/types"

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

const chatModel: LlmModelDTO = {
  id: "minicpm-v",
  name: "MiniCPM-V",
  capabilities: ["chat", "tool_calling", "vision"],
  inputModalities: ["text", "image"],
  outputModalities: ["text"],
}

const embeddingOnlyModel: LlmModelDTO = {
  id: "nomic-embed-text",
  name: "Nomic Embed Text",
  capabilities: ["embedding"],
  inputModalities: ["text"],
  outputModalities: ["text"],
}

const chatOnlyModel: LlmModelDTO = {
  id: "llama3",
  name: "llama3",
  capabilities: ["chat"],
  inputModalities: ["text"],
  outputModalities: ["text"],
}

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

// modelsResponse builds a models payload.
function modelsResponse(models: LlmModelDTO[], stale = false) {
  return { success: true, provider: "ollama", models, stale, refreshError: stale ? "provider unreachable" : undefined }
}

// instrumentCard returns the card element that owns an instrument heading, so
// assertions can target one instrument instead of the whole tab.
function instrumentCard(heading: string): HTMLElement {
  const card = screen.getByText(heading).closest(".rounded-lg")
  if (!(card instanceof HTMLElement)) {
    throw new Error(`instrument card ${heading} not found`)
  }
  return card
}

// openModelSearch waits for the card's model control (populated from the stored
// catalog), opens it, and returns its search field. The provider selector is the
// first combobox inside a card, the model control the second; the open panel is
// portaled to document.body.
async function openModelSearch(
  cardHeading: string,
  searchPlaceholder = "Search models…"
): Promise<HTMLInputElement> {
  let comboboxes: HTMLElement[] = []
  await waitFor(() => {
    comboboxes = within(instrumentCard(cardHeading)).getAllByRole("combobox")
    expect(comboboxes.length).toBeGreaterThan(1)
  })
  fireEvent.click(comboboxes[comboboxes.length - 1])
  return screen.getByLabelText(searchPlaceholder) as HTMLInputElement
}

beforeEach(() => {
  vi.clearAllMocks()
  languageState.language = "en"
  endpoints.fetchLlmSettings.mockResolvedValue(settings)
  endpoints.fetchLlmModels.mockResolvedValue(modelsResponse([chatModel]))
})

describe("AdminAnalysisTab", () => {
  it("loads models on mount without forcing a refresh", async () => {
    render(<AdminAnalysisTab />)

    await waitFor(() => expect(endpoints.fetchLlmModels).toHaveBeenCalled())
    expect(endpoints.fetchLlmModels).toHaveBeenCalledWith("ollama_1", false)

    // The instrument dropdowns are filled from the stored catalog without the
    // admin pressing "load models".
    await waitFor(() =>
      expect(screen.getAllByText("Enter model name manually").length).toBeGreaterThan(0)
    )
  })

  it("refresh action replaces the dropdown models", async () => {
    endpoints.fetchLlmModels
      .mockResolvedValueOnce(modelsResponse([chatModel]))
      .mockResolvedValue(modelsResponse([embeddingOnlyModel]))

    render(<AdminAnalysisTab />)

    await waitFor(() =>
      expect(screen.getAllByText("Enter model name manually")).toHaveLength(3)
    )

    fireEvent.click(screen.getAllByRole("button", { name: /Load models/i })[0])

    await waitFor(() => expect(endpoints.fetchLlmModels).toHaveBeenCalledWith("ollama_1", true))

    // The refreshed catalog replaces the previous list: only the embedding
    // instrument still finds a compatible model, so a merge cannot explain this.
    await waitFor(() =>
      expect(screen.getAllByText("Enter model name manually")).toHaveLength(1)
    )
  })

  it("renders the stale notice in English", async () => {
    endpoints.fetchLlmModels.mockResolvedValue(modelsResponse([chatModel], true))

    render(<AdminAnalysisTab />)

    await screen.findAllByText("The model list may be outdated")
    // The instrument card itself must carry the notice, not only the
    // embeddings section.
    expect(
      within(instrumentCard("Chat LLM Settings")).queryByText("The model list may be outdated")
    ).not.toBeNull()
  })

  it("renders the stale notice in Russian", async () => {
    languageState.language = "ru"
    endpoints.fetchLlmModels.mockResolvedValue(modelsResponse([chatModel], true))

    render(<AdminAnalysisTab />)

    await screen.findAllByText("Список моделей может быть устаревшим")
    expect(
      within(instrumentCard("Настройки чат LLM")).queryByText("Список моделей может быть устаревшим")
    ).not.toBeNull()
  })

  it("renders a search field in the chat card model dropdown", async () => {
    render(<AdminAnalysisTab />)

    const search = await openModelSearch("Chat LLM Settings")

    await waitFor(() => expect(screen.getAllByRole("option")).toHaveLength(1))
    expect(search.getAttribute("aria-label")).toBe("Search models…")
    expect(screen.getByRole("listbox")).not.toBeNull()
  })

  it("filters chat models by the typed substring", async () => {
    endpoints.fetchLlmModels.mockResolvedValue(modelsResponse([chatModel, chatOnlyModel]))

    render(<AdminAnalysisTab />)

    const search = await openModelSearch("Chat LLM Settings")
    await waitFor(() => expect(screen.getAllByRole("option")).toHaveLength(2))

    fireEvent.change(search, { target: { value: "llama" } })

    const listed = screen.getAllByRole("option")
    expect(listed).toHaveLength(1)
    expect(listed[0].textContent).toContain("llama3")
  })

  it("matches model labels regardless of letter case", async () => {
    render(<AdminAnalysisTab />)

    const search = await openModelSearch("Chat LLM Settings")
    fireEvent.change(search, { target: { value: "MINI" } })

    const listed = screen.getAllByRole("option")
    expect(listed).toHaveLength(1)
    expect(listed[0].textContent).toContain("MiniCPM-V")
  })

  it("never lists a model incompatible with the instrument", async () => {
    endpoints.fetchLlmModels.mockResolvedValue(
      modelsResponse([chatModel, embeddingOnlyModel])
    )

    render(<AdminAnalysisTab />)

    const search = await openModelSearch("Chat LLM Settings")
    fireEvent.change(search, { target: { value: "Nomic" } })

    // The embedding-only model matches the query but lacks the chat capability,
    // so it can never appear in the chat dropdown.
    expect(screen.queryAllByRole("option")).toHaveLength(0)
    expect(screen.getByText("No models match your search")).not.toBeNull()
  })

  it("restores every compatible model when the query is cleared", async () => {
    endpoints.fetchLlmModels.mockResolvedValue(modelsResponse([chatModel, chatOnlyModel]))

    render(<AdminAnalysisTab />)

    const search = await openModelSearch("Chat LLM Settings")
    await waitFor(() => expect(screen.getAllByRole("option")).toHaveLength(2))
    fireEvent.change(search, { target: { value: "llama" } })
    expect(screen.getAllByRole("option")).toHaveLength(1)

    fireEvent.change(search, { target: { value: "" } })

    expect(screen.getAllByRole("option")).toHaveLength(2)
  })

  it("reopens the dropdown unfiltered", async () => {
    endpoints.fetchLlmModels.mockResolvedValue(modelsResponse([chatModel, chatOnlyModel]))

    render(<AdminAnalysisTab />)

    const search = await openModelSearch("Chat LLM Settings")
    await waitFor(() => expect(screen.getAllByRole("option")).toHaveLength(2))
    fireEvent.change(search, { target: { value: "llama" } })
    fireEvent.keyDown(search, { key: "Escape" })

    const reopened = await openModelSearch("Chat LLM Settings")

    expect(reopened.value).toBe("")
    expect(screen.getAllByRole("option")).toHaveLength(2)
  })

  it("shows the no-match message in English", async () => {
    render(<AdminAnalysisTab />)

    const search = await openModelSearch("Chat LLM Settings")
    fireEvent.change(search, { target: { value: "zzz" } })

    expect(screen.getByText("No models match your search")).not.toBeNull()
  })

  it("shows the no-match message in Russian", async () => {
    languageState.language = "ru"
    render(<AdminAnalysisTab />)

    const search = await openModelSearch("Настройки чат LLM", "Поиск моделей…")
    fireEvent.change(search, { target: { value: "zzz" } })

    expect(screen.getByText("Нет моделей, соответствующих поиску")).not.toBeNull()
  })

  it("keeps the saved model when a filtered dropdown is closed", async () => {
    endpoints.fetchLlmModels.mockResolvedValue(modelsResponse([chatModel, chatOnlyModel]))

    render(<AdminAnalysisTab />)

    const search = await openModelSearch("Chat LLM Settings")
    await waitFor(() => expect(screen.getAllByRole("option")).toHaveLength(2))
    // "llama" hides the saved model, then the dropdown is dismissed.
    fireEvent.change(search, { target: { value: "llama" } })
    fireEvent.keyDown(search, { key: "Escape" })

    expect(screen.queryByRole("listbox")).toBeNull()
    expect(endpoints.updateLlmSettings).not.toHaveBeenCalled()
  })

  it("saves the model chosen from a filtered list", async () => {
    endpoints.fetchLlmModels.mockResolvedValue(modelsResponse([chatModel, chatOnlyModel]))

    render(<AdminAnalysisTab />)

    const search = await openModelSearch("Chat LLM Settings")
    await waitFor(() => expect(screen.getAllByRole("option")).toHaveLength(2))
    fireEvent.change(search, { target: { value: "llama" } })
    fireEvent.click(screen.getByRole("option", { name: "llama3" }))

    await waitFor(() =>
      expect(endpoints.updateLlmSettings).toHaveBeenCalledWith({
        instrumentType: "chat",
        instrumentModel: "llama3",
      })
    )
  })

  it("renders a search field in the embeddings card model dropdown", async () => {
    endpoints.fetchLlmModels.mockResolvedValue(
      modelsResponse([chatModel, embeddingOnlyModel])
    )

    render(<AdminAnalysisTab />)

    const search = await openModelSearch("Embeddings LLM Settings")

    await waitFor(() => expect(screen.getAllByRole("option")).toHaveLength(1))
    expect(search.getAttribute("aria-label")).toBe("Search models…")
    expect(screen.getAllByRole("option")[0].textContent).toContain("Nomic Embed Text")
  })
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
