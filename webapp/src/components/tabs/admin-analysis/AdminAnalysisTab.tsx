import { useEffect } from "react"
import { EmbeddingsCard } from "./EmbeddingsCard"
import { ExifStatusCard } from "./ExifStatusCard"
import { FaceRecognitionCard } from "./FaceRecognitionCard"
import { useFaceRecognition } from "./hooks/useFaceRecognition"
import { useLlmInstruments } from "./hooks/useLlmInstruments"
import { useTagScan } from "./hooks/useTagScan"
import { InstrumentCard } from "./InstrumentCard"
import { OcrCard } from "./OcrCard"
import { TagScanCard } from "./TagScanCard"

/**
 * Admin "Analysis" tab. Composition root: owns the shared LLM-instrument state
 * and seeds both schedule forms from the single settings fetch, then renders
 * the per-domain cards.
 */
export function AdminAnalysisTab() {
  const llm = useLlmInstruments()
  const tagScan = useTagScan()
  const faces = useFaceRecognition()

  const { loadInitialSettings, initializeFromSettings } = llm
  const { initFromSettings: seedTagScanForm } = tagScan
  const { initFromSettings: seedFaceForm } = faces

  // Fetch the LLM settings once and seed the schedule forms from them. The init
  // callbacks are mount-stable, but initializeFromSettings depends on the model
  // cache, so it must not become an effect dependency (that would re-fetch on
  // every catalog load).
  useEffect(() => {
    let cancelled = false
    const init = async () => {
      const s = await loadInitialSettings()
      if (cancelled || !s) return
      seedTagScanForm(s)
      seedFaceForm(s)
      initializeFromSettings(s)
    }
    void init()
    return () => { cancelled = true }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  return (
    <div className="space-y-6">
      {/* OCR Document Search */}
      <OcrCard />

      {/* EXIF Metadata Service */}
      <ExifStatusCard />

      {/* Instrument Cards: Chat, VL, OCR, Image Edit */}
      <InstrumentCard llm={llm} type="chat" />
      <InstrumentCard llm={llm} type="vl" />
      <InstrumentCard llm={llm} type="ocr" />
      <InstrumentCard llm={llm} type="image_edit" />

      {/* Embeddings LLM Settings */}
      <EmbeddingsCard llm={llm} />

      {/* Tag Scan Settings */}
      <TagScanCard tagScan={tagScan} />

      {/* Face Recognition Settings */}
      <FaceRecognitionCard faces={faces} />
    </div>
  )
}