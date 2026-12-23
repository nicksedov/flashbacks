import { useCallback, useEffect, useRef, useState } from "react"
import { rejectEnhancement, replaceEnhancement, saveCopyEnhancement } from "@/api/endpoints"
import type { ChatMessage } from "@/types"

export interface UseEnhancementReturn {
  /** Cache-busting version bumped after a replace so the stage refetches. */
  standardImageVersion: number
  /** Path of the pending AI-enhanced image, or null when none. */
  enhancedPath: string | null
  isReplacing: boolean
  isSavingCopy: boolean
  isRejecting: boolean
  /** Replace the original with the enhanced image. */
  handleReplaceEnhancement: () => Promise<void>
  /** Save the enhanced image as a copy, keeping the original. */
  handleSaveCopyEnhancement: () => Promise<void>
  /** Reject the enhanced image; the stage returns to the original. */
  handleRejectEnhancement: () => Promise<void>
  /** Discard the enhanced path (per-image reset and close). */
  resetEnhancement: () => void
}

/**
 * AI image enhancement state for the lightbox: watches the chat message stream
 * for completed `enhance_image_quality` tool calls and owns the approval flow
 * (replace / save copy / reject) with cache-busting of the original image.
 */
export function useEnhancement(
  imagePath: string | null,
  messages: ChatMessage[],
): UseEnhancementReturn {
  // Image version counter for cache-busting after enhancement
  const [standardImageVersion, setStandardImageVersion] = useState(0)
  const processedEnhanceRef = useRef<Set<string>>(new Set())
  const [enhancedPath, setEnhancedPath] = useState<string | null>(null)
  const [isReplacing, setIsReplacing] = useState(false)
  const [isSavingCopy, setIsSavingCopy] = useState(false)
  const [isRejecting, setIsRejecting] = useState(false)

  // Reset the enhancement-processing dedupe cache when the image changes.
  // Kept in an effect because refs must not be mutated during render.
  useEffect(() => {
    processedEnhanceRef.current = new Set()
  }, [imagePath])

  // Watch for completed enhance_image_quality tool calls.
  // The state updates here intentionally mirror the external message stream
  // (a new completed tool call), so the set-state-in-effect rule is disabled.
  useEffect(() => {
    for (const msg of messages) {
      if (msg.role !== "assistant" || !msg.toolCalls) continue
      for (let i = 0; i < msg.toolCalls.length; i++) {
        const tc = msg.toolCalls[i]
        if (tc.name === "enhance_image_quality" && tc.result) {
          const key = `${msg.id}-${i}`
          if (!processedEnhanceRef.current.has(key)) {
            processedEnhanceRef.current.add(key)
            /* eslint-disable react-hooks/set-state-in-effect */
            setStandardImageVersion(v => v + 1)
            // Parse the JSON result to extract enhanced path
            try {
              const parsed = JSON.parse(tc.result)
              if (parsed.enhancedPath && parsed.status === "pending_approval") {
                setEnhancedPath(parsed.enhancedPath)
              }
            } catch {
              // Result is not JSON (legacy format or no_change status)
            }
            /* eslint-enable react-hooks/set-state-in-effect */
          }
        }
      }
    }
  }, [messages])

  const handleReplaceEnhancement = useCallback(async () => {
    if (!imagePath) return
    setIsReplacing(true)
    try {
      await replaceEnhancement({ imagePath })
      setEnhancedPath(null)
      setStandardImageVersion(v => v + 1)
    } catch {
      // Error is handled silently - image stays in comparison mode
    } finally {
      setIsReplacing(false)
    }
  }, [imagePath])

  const handleSaveCopyEnhancement = useCallback(async () => {
    if (!imagePath) return
    setIsSavingCopy(true)
    try {
      await saveCopyEnhancement({ imagePath })
      setEnhancedPath(null)
      // No need to bump image version — original is unchanged
    } catch {
      // Error is handled silently
    } finally {
      setIsSavingCopy(false)
    }
  }, [imagePath])

  const handleRejectEnhancement = useCallback(async () => {
    if (!imagePath) return
    setIsRejecting(true)
    try {
      await rejectEnhancement({ imagePath })
      setEnhancedPath(null)
    } catch {
      // Error is handled silently
    } finally {
      setIsRejecting(false)
    }
  }, [imagePath])

  const resetEnhancement = useCallback(() => {
    setEnhancedPath(null)
  }, [])

  return {
    standardImageVersion,
    enhancedPath,
    isReplacing,
    isSavingCopy,
    isRejecting,
    handleReplaceEnhancement,
    handleSaveCopyEnhancement,
    handleRejectEnhancement,
    resetEnhancement,
  }
}