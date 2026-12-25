import { useEffect } from "react"
import { fetchLlmSettings } from "@/api/endpoints"
import { ExifStatusCard } from "./ExifStatusCard"
import { FaceRecognitionCard } from "./FaceRecognitionCard"
import { useFaceRecognition } from "./hooks/useFaceRecognition"
import { useTagScan } from "./hooks/useTagScan"
import { OcrCard } from "./OcrCard"
import { SyncScheduleCard } from "./SyncScheduleCard"
import { TagScanCard } from "./TagScanCard"

/**
 * Admin "Analysis Tools" tab. Composition root: seeds both periodic-job
 * schedule forms from the single LLM-settings fetch, then renders the
 * per-domain cards. The LLM model settings cards live in the separate
 * "LLM models" tab (AdminLlmModelsTab).
 */
export function AdminAnalysisTab() {
  const tagScan = useTagScan()
  const faces = useFaceRecognition()

  const { initFromSettings: seedTagScanForm } = tagScan
  const { initFromSettings: seedFaceForm } = faces

  // Fetch the LLM settings once and seed the schedule forms from them. The
  // init callbacks are mount-stable, so they are intentionally not effect
  // dependencies (that would re-seed the forms on every render).
  useEffect(() => {
    let cancelled = false
    const init = async () => {
      try {
        const s = await fetchLlmSettings()
        if (cancelled || !s) return
        seedTagScanForm(s)
        seedFaceForm(s)
      } catch {
        // The schedule forms keep their defaults when settings are unavailable.
      }
    }
    void init()
    return () => { cancelled = true }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  return (
    <div className="space-y-6">
      {/* Daily Sync Schedule */}
      <SyncScheduleCard />

      {/* OCR Document Search */}
      <OcrCard />

      {/* EXIF Metadata Service */}
      <ExifStatusCard />

      {/* Tag Scan Settings */}
      <TagScanCard tagScan={tagScan} />

      {/* Face Recognition Settings */}
      <FaceRecognitionCard faces={faces} />
    </div>
  )
}