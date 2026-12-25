import { useCallback, useEffect, useRef, useState } from "react"
import { toast } from "sonner"
import { fetchLlmSettings, updateLlmSettings, fetchLlmModels, probeEmbeddingDimension } from "@/api/endpoints"
import { useTranslation } from "@/i18n"
import { EMPTY_SETTINGS, PROVIDER_LABELS } from "../constants"
import type { LlmModelDTO, LlmProviderType, LlmSettingsResponse } from "@/types"

/**
 * LLM instrument settings shared by the instrument cards and the embeddings
 * card: provider catalog cache, model cache per provider alias, manual-model
 * input modes and the embedding dimension/batch-size probe state.
 */
export function useLlmInstruments() {
  const { t } = useTranslation()

  const [llmSettings, setLlmSettings] = useState<LlmSettingsResponse>(EMPTY_SETTINGS)
  const [isLlmLoading, setIsLlmLoading] = useState(false)

  // Model cache per provider alias
  const [modelCache, setModelCache] = useState<Record<string, LlmModelDTO[]>>({})
  // Provider aliases whose last catalog refresh failed (backend reported `stale`)
  const [staleCatalogAliases, setStaleCatalogAliases] = useState<Set<string>>(new Set())
  const [loadingModelsAlias, setLoadingModelsAlias] = useState<string | null>(null)
  // Track which instrument has manual model input mode
  const [manualModelInputs, setManualModelInputs] = useState<Set<string>>(new Set())

  const [embeddingDimension, setEmbeddingDimension] = useState<number | null>(null)
  const [embeddingBatchSize, setEmbeddingBatchSize] = useState<number>(50)
  const [isEmbeddingProbing, setIsEmbeddingProbing] = useState(false)
  const [embeddingProbeError, setEmbeddingProbeError] = useState<string | null>(null)

  const isInitialLoad = useRef(true)
  const batchSizeDebounceRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  const probeDimension = useCallback(async (alias: string, model: string) => {
    if (!alias || !model) return
    setIsEmbeddingProbing(true)
    setEmbeddingProbeError(null)
    try {
      const result = await probeEmbeddingDimension(alias, model)
      setEmbeddingDimension(result.dimension)
    } catch {
      setEmbeddingProbeError(t("llm_ocr.embeddingDimensionProbeFailed"))
    } finally {
      setIsEmbeddingProbing(false)
    }
  }, [t])

  const loadSettings = useCallback(async () => {
    try { setIsLlmLoading(true); const s = await fetchLlmSettings(); setLlmSettings(s) }
    catch { setLlmSettings(EMPTY_SETTINGS) } finally { setIsLlmLoading(false) }
  }, [])

  /**
   * Fetch the settings on mount. Returns the payload so the caller can seed the
   * schedule forms; `null` when the fetch failed (settings fall back to empty).
   */
  const loadInitialSettings = useCallback(async (): Promise<LlmSettingsResponse | null> => {
    setIsLlmLoading(true)
    try {
      const s = await fetchLlmSettings()
      setLlmSettings(s)
      return s
    } catch {
      setLlmSettings(EMPTY_SETTINGS)
      return null
    } finally {
      isInitialLoad.current = false
      setIsLlmLoading(false)
    }
  }, [])

  // Load the provider catalog. Reading the stored catalog is the default; only
  // the refresh action asks the backend to re-collect it.
  const loadModels = useCallback(async (alias: string, refresh = false) => {
    if (!alias) return null
    if (!refresh && modelCache[alias]) return modelCache[alias]
    setLoadingModelsAlias(alias)
    try {
      const r = await fetchLlmModels(alias, refresh)
      if (r.success && r.models.length > 0) {
        setModelCache(p => ({ ...p, [alias]: r.models }))
        setStaleCatalogAliases(prev => {
          const next = new Set(prev)
          if (r.stale) next.add(alias)
          else next.delete(alias)
          return next
        })
        return r.models
      }
      return null
    } catch { return null } finally { setLoadingModelsAlias(null) }
  }, [modelCache])

  /** Seed the embedding values from settings and preload every instrument catalog. */
  const initializeFromSettings = useCallback((s: LlmSettingsResponse) => {
    const embInstr = s.instruments.find(i => i.type === "embedding")
    if (embInstr) {
      setEmbeddingDimension(s.embedding?.dimension || 1024)
      setEmbeddingBatchSize(s.embedding?.batchSize || 50)
      if (embInstr.providerAlias && embInstr.model) void probeDimension(embInstr.providerAlias, embInstr.model)
    }
    // Populate every instrument dropdown from the stored provider catalog.
    // No refresh is forced here: the backend re-collects it on its own TTL.
    const aliases = Array.from(new Set(
      s.instruments.map(i => i.providerAlias).filter((a): a is string => Boolean(a))
    ))
    aliases.forEach(alias => { void loadModels(alias, false) })
  }, [loadModels, probeDimension])

  // Save instrument change: type + model + providerId
  const saveInstrument = useCallback(async (type: string, field: string, value: string | number) => {
    const req: Record<string, unknown> = { instrumentType: type }
    if (field === "model") req.instrumentModel = value
    if (field === "providerId") req.providerId = value
    try {
      await updateLlmSettings(req as Parameters<typeof updateLlmSettings>[0])
      toast.success(t("llm_ocr.settingsSaved"))
      await loadSettings()
    } catch { toast.error(t("llm_ocr.settingsSaveFailed")) }
  }, [loadSettings, t])

  // Debounced save for embedding batch size
  useEffect(() => {
    if (isInitialLoad.current) return
    if (batchSizeDebounceRef.current) clearTimeout(batchSizeDebounceRef.current)
    batchSizeDebounceRef.current = setTimeout(() => {
      updateLlmSettings({ embeddingBatchSize }).catch(() => toast.error(t("llm_ocr.settingsSaveFailed")))
    }, 800)
    return () => { if (batchSizeDebounceRef.current) clearTimeout(batchSizeDebounceRef.current) }
  }, [embeddingBatchSize, t])

  const getProviderLabel = (name: LlmProviderType): string => PROVIDER_LABELS[name] ?? name

  return {
    llmSettings,
    isLlmLoading,
    modelCache,
    staleCatalogAliases,
    loadingModelsAlias,
    manualModelInputs,
    setManualModelInputs,
    embeddingDimension,
    embeddingBatchSize,
    setEmbeddingBatchSize,
    isEmbeddingProbing,
    embeddingProbeError,
    loadSettings,
    loadModels,
    loadInitialSettings,
    initializeFromSettings,
    saveInstrument,
    getProviderLabel,
  }
}

/** State and actions bundle returned by {@link useLlmInstruments}. */
export type UseLlmInstrumentsResult = ReturnType<typeof useLlmInstruments>