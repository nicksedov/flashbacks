import type { LlmInstrumentType, LlmModelDTO, LlmProviderType, LlmSettingsResponse } from "@/types"
import type { TranslationKey } from "@/i18n"
import type { PeriodicJobState } from "@/lib/periodic-job-status"

export const PROVIDER_LABELS: Record<LlmProviderType, string> = {
  ollama: "Ollama",
  ollama_cloud: "Ollama Cloud",
  openai: "OpenAI API compatible",
  deepseek: "DeepSeek",
  alibaba: "Alibaba Cloud",
}

export const INSTRUMENT_LABELS: Record<LlmInstrumentType, string> = {
  chat: "llm_ocr.chatSettings",
  vl: "llm_ocr.vlSettings",
  embedding: "llm_ocr.embeddingSettings",
  image_edit: "llm_ocr.imgEditSettings",
  ocr: "llm_ocr.ocrSettings",
}

export const INSTRUMENT_DESCRIPTIONS: Record<LlmInstrumentType, string> = {
  chat: "llm_ocr.chatSettingsDescription",
  vl: "llm_ocr.vlSettingsDescription",
  embedding: "llm_ocr.embeddingSettingsDescription",
  image_edit: "llm_ocr.imgEditSettingsDescription",
  ocr: "llm_ocr.ocrSettingsDescription"
}

/** Dropdown label for a model: its name plus the size suffix when the catalog reports one. */
export function formatModelLabel(model: LlmModelDTO): string {
  return `${model.name}${model.size ? ` (${(model.size / 1073741824).toFixed(1)} GB)` : ""}`
}

export const EMPTY_SETTINGS: LlmSettingsResponse = {
  instruments: [],
  tagScan: { enabled: false, days: "1,2,3,4,5", startHour: 23, startMinute: 0, endHour: 7, endMinute: 0, timezoneOffset: 0 },
  faceRecognition: { enabled: false, days: "1,2,3,4,5", startHour: 22, startMinute: 0, endHour: 7, endMinute: 0, timezoneOffset: 0 },
  embedding: { dimension: 1024, batchSize: 50 },
  providers: [],
}

/** Shared status-badge vocabulary of the periodic background-task cards. */
export const PERIODIC_JOB_STATE_LABELS: Record<PeriodicJobState, TranslationKey> = {
  running: "periodicJob.running",
  paused: "periodicJob.paused",
  waiting: "periodicJob.waiting",
  stopped: "periodicJob.stopped",
}

export const PERIODIC_JOB_STATE_CLASSES: Record<PeriodicJobState, string> = {
  running: "bg-green-100 text-green-800 dark:bg-green-900 dark:text-green-200",
  paused: "bg-yellow-100 text-yellow-800 dark:bg-yellow-900 dark:text-yellow-200",
  waiting: "bg-blue-100 text-blue-800 dark:bg-blue-900 dark:text-blue-200",
  stopped: "bg-gray-100 text-gray-800 dark:bg-gray-900 dark:text-gray-200",
}