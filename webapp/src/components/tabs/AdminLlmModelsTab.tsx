import { useEffect } from "react"
import { EmbeddingsCard } from "./admin-analysis/EmbeddingsCard"
import { InstrumentCard } from "./admin-analysis/InstrumentCard"
import { useLlmInstruments } from "./admin-analysis/hooks/useLlmInstruments"

/**
 * Admin "LLM models" tab. Composition root of the per-instrument model
 * settings (chat, VL, OCR, image edit) plus the embeddings model: it owns the
 * shared LLM-instrument state and seeds every dropdown from the stored
 * provider catalog on mount.
 */
export function AdminLlmModelsTab() {
  const llm = useLlmInstruments()
  const { loadInitialSettings, initializeFromSettings } = llm

  // Fetch the LLM settings once and seed the instrument/embedding controls
  // from them. The init callbacks are mount-stable, but initializeFromSettings
  // depends on the model cache, so it must not become an effect dependency
  // (that would re-fetch on every catalog load).
  useEffect(() => {
    let cancelled = false
    const init = async () => {
      const s = await loadInitialSettings()
      if (cancelled || !s) return
      initializeFromSettings(s)
    }
    void init()
    return () => { cancelled = true }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  return (
    <div className="space-y-6">
      {/* Instrument Cards: Chat, VL, OCR, Image Edit */}
      <InstrumentCard llm={llm} type="chat" />
      <InstrumentCard llm={llm} type="vl" />
      <InstrumentCard llm={llm} type="ocr" />
      <InstrumentCard llm={llm} type="image_edit" />

      {/* Embeddings LLM Settings */}
      <EmbeddingsCard llm={llm} />
    </div>
  )
}