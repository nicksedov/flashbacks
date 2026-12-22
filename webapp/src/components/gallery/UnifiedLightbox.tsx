import { useCallback, useEffect, useRef, useState } from "react"
import { Info } from "lucide-react"
import { useTranslation } from "@/i18n"
import { LightboxDialog } from "./lightbox/LightboxDialog"
import { buildImageUrl } from "@/utils/buildImageUrl"
import { OcrImagePanel } from "./lightbox/OcrImagePanel"
import { OcrResultPanel } from "./lightbox/OcrResultPanel"
import { PeopleImagePanel } from "./lightbox/PeopleImagePanel"
import { PeoplePanel } from "./lightbox/PeoplePanel"
import { PeopleFaceActionDialog } from "./lightbox/PeopleFaceActionDialog"
import { TagsPanel } from "./lightbox/TagsPanel"
import { ChatPanel } from "./lightbox/ChatPanel"
import { ImageCompareSlider } from "./lightbox/ImageCompareSlider"
import { MobileDetailPanel } from "./lightbox/MobileDetailPanel"
import { useOcrState } from "@/hooks/useOcrState"
import { useTagsState } from "@/hooks/useTagsState"
import { useImageFaces } from "@/hooks/useImageFaces"
import { useImageDimensions } from "@/hooks/useImageDimensions"
import { useFileExport } from "@/hooks/useFileExport"
import { useChatAgent } from "@/hooks/useChatAgent"
import { useImageMetadata } from "@/hooks/useImageMetadata"
import {
  assignFaceToPerson,
  createPerson,
  fetchPeople,
  fetchPersonSuggestions,
  fetchThumbnail,
  mergePeople,
  renamePerson,
  replaceEnhancement,
  saveCopyEnhancement,
  rejectEnhancement,
} from "@/api/endpoints"
import { Skeleton } from "@/components/ui/skeleton"
import { Button } from "@/components/ui/button"
import { Camera, MapPin, MapPinPlus, Image as ImageIcon, Pencil, FileText, ArrowLeft } from "lucide-react"
import { GeoSearchForm } from "./GeoSearchForm"
import {
  CreatePersonDialog,
  PersonNameConflictDialog,
  PersonPickerDialog,
  RenamePersonDialog,
} from "@/components/people/PeopleDialogs"
import type { PersonNameConflictMode } from "@/components/people/PeopleDialogs"
import { findPersonNameConflict, nameConflictFromError } from "@/lib/person-name"
import { showToastError } from "@/lib/toast-utils"
import type { ImageFaceDTO, ImageMetadataDTO, PersonDTO } from "@/types"
import { LightboxTabBar } from "./lightbox/lightboxChrome"
import type { LightboxMode } from "./lightbox/lightboxChrome"
import { LightboxNavigation } from "./lightbox/LightboxNavigation"

export type { LightboxMode }

interface UnifiedLightboxProps {
  imagePath: string | null
  initialMode?: LightboxMode
  onClose: () => void
  showGeoForm?: boolean
  onShowGeoFormChange?: (show: boolean) => void
  /** Called after a catalog correction, so a host view can reload its people. */
  onPeopleChanged?: () => void
  /** Ordered image paths of the host view; enables the prev/next chevrons. */
  imagePaths?: string[]
  /** Navigate to the previous image in the host view's order. */
  onNavigatePrev?: () => void
  /** Navigate to the next image in the host view's order. */
  onNavigateNext?: () => void
}

export function UnifiedLightbox({
  imagePath,
  initialMode = "ai",
  onClose,
  showGeoForm,
  onShowGeoFormChange,
  onPeopleChanged,
  imagePaths = [],
  onNavigatePrev,
  onNavigateNext,
}: UnifiedLightboxProps) {
  const { t, language } = useTranslation()
  const [activeMode, setActiveMode] = useState<LightboxMode>(initialMode)
  // A chat search result previewed in the image stage. Local to the lightbox
  // session: discarded on host image change or close. The preview keeps its
  // cached thumbnail once the full-size image fails to load (for example a
  // stale search result whose file was deleted while its thumbnail remained).
  const [preview, setPreview] = useState<{ path: string; fallbackUrl?: string } | null>(null)
  const previewedPath = preview?.path ?? null
  const previewFallbackUrl = preview?.fallbackUrl ?? null
  const isPreviewing = previewedPath !== null && previewedPath !== imagePath

  // Keyboard navigation effect
  useEffect(() => {
    // Host navigation is suspended while a chat result is previewed.
    if (!imagePath || imagePaths.length <= 1 || isPreviewing) return

    const handleKeyDown = (e: KeyboardEvent) => {
      const currentIndex = imagePaths.indexOf(imagePath)

      if (e.key === "ArrowLeft" && currentIndex > 0 && onNavigatePrev) {
        e.preventDefault()
        onNavigatePrev()
      } else if (e.key === "ArrowRight" && currentIndex < imagePaths.length - 1 && onNavigateNext) {
        e.preventDefault()
        onNavigateNext()
      }
    }

    window.addEventListener("keydown", handleKeyDown)
    return () => window.removeEventListener("keydown", handleKeyDown)
  }, [imagePath, imagePaths, onNavigatePrev, onNavigateNext, isPreviewing])
  const [internalShowGeoForm, setInternalShowGeoForm] = useState(false)
  const [standardImageLoaded, setStandardImageLoaded] = useState(false)
  const [panelOpen, setPanelOpen] = useState(false)
  const isGeoFormVisible = showGeoForm ?? internalShowGeoForm

  // Catalog corrections: a selected face opens its actions, and each action
  // re-reads the photo so the boxes and the people list stay in step. Declared
  // before the per-image reset block, which clears them.
  const [selectedFaceId, setSelectedFaceId] = useState<number | null>(null)
  const [assignPickerOpen, setAssignPickerOpen] = useState(false)
  const [createFromFaceOpen, setCreateFromFaceOpen] = useState(false)
  const [renameTarget, setRenameTarget] = useState<{ personId: number; name: string } | null>(null)
  const [catalog, setCatalog] = useState<PersonDTO[]>([])
  // Named people only, loaded when the rename dialog opens. It is far smaller
  // than the full catalog, so the suggestion chips appear without waiting for
  // the listing that counts photos for every person.
  const [suggestionCatalog, setSuggestionCatalog] = useState<PersonDTO[]>([])
  const [catalogBusy, setCatalogBusy] = useState(false)
  // A taken name is never saved: the conflict dialog offers joining the person
  // that holds it or returning to the input.
  const [nameConflict, setNameConflict] = useState<{
    pendingName: string
    conflict: PersonDTO
    mode: PersonNameConflictMode
  } | null>(null)

  const handleShowGeoForm = useCallback((show: boolean) => {
    if (onShowGeoFormChange) {
      onShowGeoFormChange(show)
    } else {
      setInternalShowGeoForm(show)
    }
  }, [onShowGeoFormChange])

  // Image version counter for cache-busting after enhancement
  const [standardImageVersion, setStandardImageVersion] = useState(0)
  const processedEnhanceRef = useRef<Set<string>>(new Set())
  const [enhancedPath, setEnhancedPath] = useState<string | null>(null)
  const [isReplacing, setIsReplacing] = useState(false)
  const [isSavingCopy, setIsSavingCopy] = useState(false)
  const [isRejecting, setIsRejecting] = useState(false)

  // Reset per-image state when imagePath changes (during render, not in effect)
  const [prevImagePath, setPrevImagePath] = useState(imagePath)
  const [prevInitialMode, setPrevInitialMode] = useState(initialMode)
  if (imagePath !== prevImagePath || initialMode !== prevInitialMode) {
    setPrevImagePath(imagePath)
    setPrevInitialMode(initialMode)
    setActiveMode(initialMode)
    setInternalShowGeoForm(false)
    setStandardImageLoaded(false)
    setEnhancedPath(null)
    setPanelOpen(false)
    setSelectedFaceId(null)
    setAssignPickerOpen(false)
    setCreateFromFaceOpen(false)
    setRenameTarget(null)
    setNameConflict(null)
    setPreview(null)
  }

  // Reset the enhancement-processing dedupe cache when the image changes.
  // Kept in an effect because refs must not be mutated during render.
  useEffect(() => {
    processedEnhanceRef.current = new Set()
  }, [imagePath, initialMode])

  // The People tab loads the catalog so a typed name can be checked against
  // every person before any request; the server stays authoritative.
  useEffect(() => {
    if (activeMode !== "people") return
    let cancelled = false
    fetchPeople()
      .then((response) => {
        if (!cancelled) setCatalog(response.people ?? [])
      })
      .catch(() => {
        if (!cancelled) setCatalog([])
      })
    return () => {
      cancelled = true
    }
  }, [activeMode, imagePath])

  // OCR state
  const { ocrData, llmData, loading: ocrLoading, recognizing, resetState: resetOcr, handleRecognize } = useOcrState(
    activeMode === "ocr" ? imagePath : null
  )

  // Tags state
  const { tagsData, loading: tagsLoading, generating: tagsGenerating, error: tagsError, resetState: resetTags, handleGenerate: handleGenerateTags } = useTagsState(
    activeMode === "tags" ? imagePath : null
  )
  const isTextDocument = ocrData?.isTextDocument ?? false
  const isOcrRotated = isTextDocument && ocrData?.angle !== undefined
  const ocrImageUrl = imagePath
    ? isOcrRotated
      ? buildImageUrl(imagePath, "/api/ocr-image", { angle: ocrData.angle })
      : buildImageUrl(imagePath, "/api/image")
    : ""
  const { imageRef, displayDimensions, naturalDimensions, imageLoaded, handleImageLoad } = useImageDimensions(ocrImageUrl)
  const { handleSaveMd, handleSaveHtml } = useFileExport(llmData?.markdownContent, imagePath)

  // People mode: the faces of this photo, fetched only while the tab is open.
  const {
    faces,
    people,
    loading: facesLoading,
    error: facesError,
    refresh: refreshFaces,
  } = useImageFaces(imagePath, activeMode === "people")

  const selectedFace = selectedFaceId === null ? null : faces.find((face) => face.id === selectedFaceId) ?? null
  const selectedPerson =
    selectedFace && selectedFace.personId !== 0
      ? people.find((person) => person.personId === selectedFace.personId) ?? null
      : null
  const selectedPersonLabel = selectedPerson
    ? selectedPerson.name || t("people.unnamed", { id: selectedPerson.personId })
    : ""

  const openFaceActions = useCallback((face: ImageFaceDTO) => {
    setSelectedFaceId(face.id)
  }, [])

  const closeFaceActions = useCallback(() => {
    setSelectedFaceId(null)
    setAssignPickerOpen(false)
    setCreateFromFaceOpen(false)
  }, [])

  const openAssignPicker = useCallback(() => {
    setAssignPickerOpen(true)
    fetchPeople()
      .then((response) => setCatalog(response.people ?? []))
      .catch(() => setCatalog([]))
  }, [])

  const handleAssignToPerson = useCallback(
    async (personId: number) => {
      if (!selectedFace) return
      setCatalogBusy(true)
      try {
        await assignFaceToPerson(selectedFace.id, personId)
        closeFaceActions()
        refreshFaces()
        onPeopleChanged?.()
      } catch {
        showToastError(t("lightbox.people.actionFailed"))
      } finally {
        setCatalogBusy(false)
      }
    },
    [closeFaceActions, onPeopleChanged, refreshFaces, selectedFace, t],
  )

  const handleDetachFace = useCallback(async () => {
    if (!selectedFace) return
    setCatalogBusy(true)
    try {
      await assignFaceToPerson(selectedFace.id, 0)
      closeFaceActions()
      refreshFaces()
      onPeopleChanged?.()
    } catch {
      showToastError(t("lightbox.people.actionFailed"))
    } finally {
      setCatalogBusy(false)
    }
  }, [closeFaceActions, onPeopleChanged, refreshFaces, selectedFace, t])

  const handleCreateFromFace = useCallback(
    async (name: string) => {
      if (!selectedFace) return
      const conflict = findPersonNameConflict(name, catalog)
      if (conflict) {
        setNameConflict({ pendingName: name, conflict, mode: "attach-faces" })
        return
      }

      setCatalogBusy(true)
      try {
        await createPerson({
          ...(name.trim() ? { name: name.trim() } : {}),
          faceIds: [selectedFace.id],
        })
        closeFaceActions()
        refreshFaces()
        onPeopleChanged?.()
      } catch (err) {
        const holder = nameConflictFromError(err)
        if (holder) {
          setNameConflict({ pendingName: name, conflict: holder, mode: "attach-faces" })
          return
        }
        showToastError(t("lightbox.people.actionFailed"))
      } finally {
        setCatalogBusy(false)
      }
    },
    [catalog, closeFaceActions, onPeopleChanged, refreshFaces, selectedFace, t],
  )

  const handleRenamePerson = useCallback(
    async (name: string) => {
      if (!renameTarget) return
      const personId = renameTarget.personId

      const conflict = findPersonNameConflict(name, catalog, [personId])
      if (conflict) {
        // Keep the typed value so "choose another name" reopens the input with it.
        setRenameTarget({ personId, name })
        setNameConflict({ pendingName: name, conflict, mode: "merge-person" })
        return
      }

      setCatalogBusy(true)
      try {
        await renamePerson(personId, name)
        setRenameTarget(null)
        refreshFaces()
        onPeopleChanged?.()
      } catch (err) {
        const holder = nameConflictFromError(err)
        if (holder) {
          setRenameTarget({ personId, name })
          setNameConflict({ pendingName: name, conflict: holder, mode: "merge-person" })
          return
        }
        showToastError(t("lightbox.people.actionFailed"))
      } finally {
        setCatalogBusy(false)
      }
    },
    [catalog, onPeopleChanged, refreshFaces, renameTarget, t],
  )

  // The merge alternative of the conflict dialog: the cluster or the face joins
  // the person that already holds the name, and that person disappears as a
  // separate row.
  const handleNameConflictMerge = useCallback(async () => {
    const pending = nameConflict
    if (!pending) return

    setCatalogBusy(true)
    try {
      if (pending.mode === "attach-faces") {
        if (selectedFace) {
          await assignFaceToPerson(selectedFace.id, pending.conflict.id)
          closeFaceActions()
        }
      } else if (renameTarget) {
        await mergePeople({
          targetPersonId: pending.conflict.id,
          sourcePersonIds: [renameTarget.personId],
        })
        setRenameTarget(null)
      }
      setNameConflict(null)
      refreshFaces()
      onPeopleChanged?.()
    } catch {
      showToastError(t("lightbox.people.actionFailed"))
    } finally {
      setCatalogBusy(false)
    }
  }, [closeFaceActions, nameConflict, onPeopleChanged, refreshFaces, renameTarget, selectedFace, t])

  // "Choose another name": drop the conflict and let the user type again.
  const handleNameConflictChangeName = useCallback(() => {
    const pending = nameConflict
    if (!pending) return
    setNameConflict(null)
    if (pending.mode === "attach-faces") setCreateFromFaceOpen(true)
  }, [nameConflict])

  // Closing the conflict dialog abandons the whole attempt: nothing is saved.
  const handleNameConflictCancel = useCallback(() => {
    const pending = nameConflict
    setNameConflict(null)
    if (pending?.mode === "attach-faces") {
      setCreateFromFaceOpen(false)
      return
    }
    setRenameTarget(null)
  }, [nameConflict])

  // AI Chat state
  const {
    conversation,
    conversations,
    messages,
    isStreaming,
    error: chatError,
    tokenCount,
    maxTokens,
    isTokenLimitReached,
    currentImagePath,
    createNewConversation,
    loadConversation,
    loadConversations,
    removeConversation,
    sendMessage,
    abortStream,
    resetForImage,
    promptTokens,
    completionTokens,
    promptCacheHitTokens,
    promptCacheMissTokens,
    reasoningTokens,
  } = useChatAgent(language)

  // Reset conversation state and load/create when image changes
  useEffect(() => {
    if (!imagePath || activeMode !== "ai") return

    // Reset state for the image (clears conversation and messages)
    resetForImage(imagePath)

    // Load existing conversations for this image
    loadConversations(imagePath)
  }, [imagePath, activeMode, resetForImage, loadConversations])

  // Create new conversation if none exists for current image
  useEffect(() => {
    if (!imagePath || activeMode !== "ai") return
    if (currentImagePath !== imagePath) return // Wait for reset to complete
    if (conversation) return // Already have a conversation
    if (conversations.length > 0) return // User can select from history

    // No conversations for this image - create a new one
    createNewConversation(imagePath)
  }, [imagePath, activeMode, currentImagePath, conversation, conversations.length, createNewConversation])

  const handleNewConversation = useCallback(() => {
    createNewConversation(imagePath || undefined)
  }, [imagePath, createNewConversation])

  const handleDeleteConversation = useCallback(() => {
    if (conversation) {
      removeConversation(conversation.id)
    }
  }, [conversation, removeConversation])

  const handleLoadConversation = useCallback((id: number) => {
    loadConversation(id)
  }, [loadConversation])

  // EXIF metadata state (always loaded - needed for geo form date resolution)
  const { metadata, isLoading: metadataLoading, reload: reloadMetadata } = useImageMetadata(imagePath)

  const handleGpsSaved = useCallback(() => {
    reloadMetadata()
    handleShowGeoForm(false)
  }, [reloadMetadata, handleShowGeoForm])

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

  // Enhanced image URL for comparison
  const enhancedImageUrl = enhancedPath && imagePath
    ? buildImageUrl(imagePath, "/api/image-enhanced")
    : ""

  // URLs
  const cacheParam = standardImageVersion > 0 ? { _t: standardImageVersion } : undefined
  const standardImageUrl = imagePath ? buildImageUrl(imagePath, "/api/image", cacheParam) : ""
  // The default stage shows the previewed result while one is open; the
  // cache-busting version belongs to the original image and is not applied.
  // Once the full-size image fails to load, the cached thumbnail keeps the
  // preview visible instead of snapping back to the original image.
  const displayedImageUrl = isPreviewing && previewedPath
    ? previewFallbackUrl ?? buildImageUrl(previewedPath, "/api/image")
    : standardImageUrl

  // Reset the load spinner when the displayed path changes (preview open/close,
  // or the full-size preview falling back to its thumbnail).
  const [prevDisplayedImageUrl, setPrevDisplayedImageUrl] = useState(displayedImageUrl)
  if (displayedImageUrl !== prevDisplayedImageUrl) {
    setPrevDisplayedImageUrl(displayedImageUrl)
    setStandardImageLoaded(false)
  }

  const handlePreviewImage = useCallback(
    (path: string) => {
      // Activating the original image's own thumbnail is a no-op.
      if (path === imagePath) return
      setPreview({ path })
      // Collapse the mobile detail sheet so the result is visible.
      setPanelOpen(false)
    },
    [imagePath],
  )

  const handleReturnToOriginal = useCallback(() => {
    setPreview(null)
  }, [])

  // The full-size image may be gone while the thumbnail cache still holds a
  // copy (stale search result). Keep the preview open with the cached thumbnail
  // and only discard it when no thumbnail can be shown either.
  const handlePreviewImageError = useCallback(() => {
    if (!preview || preview.path === imagePath) return
    const failedPath = preview.path
    if (preview.fallbackUrl) {
      setPreview(null)
      return
    }
    void fetchThumbnail(failedPath)
      .then((response) => {
        if (!response.thumbnail) throw new Error("No cached thumbnail available")
        setPreview((current) =>
          current && current.path === failedPath && !current.fallbackUrl
            ? { ...current, fallbackUrl: response.thumbnail }
            : current,
        )
      })
      .catch(() => {
        setPreview((current) =>
          current && current.path === failedPath && !current.fallbackUrl ? null : current,
        )
      })
  }, [imagePath, preview])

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

  const handleClose = useCallback(() => {
    abortStream()
    resetOcr()
    resetTags()
    resetForImage("")
    setInternalShowGeoForm(false)
    setPreview(null)
    onClose()
  }, [abortStream, resetOcr, resetTags, resetForImage, onClose])

  const formatProcessingTime = (ms?: number) => {
    if (!ms) return ""
    if (ms < 1000) return t("llm_ocr.milliseconds", { ms })
    return t("llm_ocr.seconds", { seconds: (ms / 1000).toFixed(1) })
  }

  if (!imagePath) return null

  return (
    <LightboxDialog
      open={!!imagePath}
      onOpenChange={() => handleClose()}
      titleKey="lightbox.title"
      descriptionKey="lightbox.description"
    >
      <div className="flex h-full relative">
        {/* Left: Image panel */}
        {activeMode === "people" ? (
          <PeopleImagePanel
            imageUrl={standardImageUrl}
            faces={faces}
            people={people}
            loading={facesLoading}
            imageRef={imageRef}
            displayDimensions={displayDimensions}
            sourceDimensions={naturalDimensions}
            imageLoaded={imageLoaded}
            handleImageLoad={handleImageLoad}
            selectedFaceId={selectedFaceId}
            onSelectFace={openFaceActions}
            className="flex-1 flex items-center justify-center relative h-full min-w-0 min-h-0"
          />
        ) : activeMode === "ocr" ? (
          <OcrImagePanel
            imageUrl={ocrImageUrl}
            ocrData={ocrData}
            isTextDocument={isTextDocument}
            loading={ocrLoading}
            isRotated={isOcrRotated}
            imageRef={imageRef}
            displayDimensions={displayDimensions}
            imageLoaded={imageLoaded}
            handleImageLoad={handleImageLoad}
            className="flex-1 flex items-center justify-center relative h-full min-w-0 min-h-0"
          />
        ) : isPreviewing ? (
          <div className="flex-1 flex items-center justify-center bg-black min-h-[300px] min-w-0 h-full relative">
            {!standardImageLoaded && (
              <div className="absolute inset-0 flex items-center justify-center">
                <div className="h-8 w-8 animate-spin rounded-full border-4 border-primary border-t-transparent" />
              </div>
            )}
            <img
              src={displayedImageUrl}
              alt={t("lightbox.alt")}
              className={`max-w-full max-h-full object-contain ${standardImageLoaded ? "" : "invisible"}`}
              onLoad={() => setStandardImageLoaded(true)}
              onError={handlePreviewImageError}
            />
            {/* Floating panel over the image stage, top-right corner: the
                preview hint text with the return button directly below it.
                Offset below the close control (`right-2 top-2`) so the two
                never overlap. z-40 keeps the panel above every sibling
                overlay (mobile scrim z-10, chevrons/panel z-20, close
                control z-30) so the image can never cover it. */}
            <div
              data-slot="chat-return-original"
              role="group"
              aria-label={t("chat.return_to_original")}
              className="absolute right-2 top-16 z-40 flex w-60 max-w-[calc(100%-1rem)] flex-col items-stretch gap-2 rounded-lg bg-background/95 p-3 shadow ring-1 ring-border md:right-3 md:top-14"
            >
              <p className="text-xs text-muted-foreground">{t("chat.previewing_hint")}</p>
              <Button
                type="button"
                variant="outline"
                size="sm"
                data-slot="chat-return-original-button"
                className="w-full justify-center gap-1.5 text-xs font-medium"
                onClick={handleReturnToOriginal}
              >
                <ArrowLeft className="h-4 w-4 shrink-0" />
                {t("chat.return_to_original")}
              </Button>
            </div>
          </div>
        ) : enhancedPath ? (
          <div className="flex-1 flex items-center justify-center bg-black min-h-[300px] min-w-0 h-full relative p-4">
            {imagePaths.length > 1 && (
              <LightboxNavigation
                onPrev={onNavigatePrev ?? (() => {})}
                onNext={onNavigateNext ?? (() => {})}
                hasPrev={imagePaths.indexOf(imagePath) > 0}
                hasNext={imagePaths.indexOf(imagePath) < imagePaths.length - 1}
              />
            )}
            <ImageCompareSlider
              originalUrl={standardImageUrl}
              enhancedUrl={enhancedImageUrl}
              onReplace={handleReplaceEnhancement}
              onSaveCopy={handleSaveCopyEnhancement}
              onReject={handleRejectEnhancement}
              isReplacing={isReplacing}
              isSavingCopy={isSavingCopy}
              isRejecting={isRejecting}
            />
          </div>
        ) : (
          <div className="flex-1 flex items-center justify-center bg-black min-h-[300px] min-w-0 h-full relative">
            {imagePaths.length > 1 && (
              <LightboxNavigation
                onPrev={onNavigatePrev ?? (() => {})}
                onNext={onNavigateNext ?? (() => {})}
                hasPrev={imagePaths.indexOf(imagePath) > 0}
                hasNext={imagePaths.indexOf(imagePath) < imagePaths.length - 1}
              />
            )}
            {!standardImageLoaded && (
              <div className="absolute inset-0 flex items-center justify-center">
                <div className="h-8 w-8 animate-spin rounded-full border-4 border-primary border-t-transparent" />
              </div>
            )}
            <img
              src={displayedImageUrl}
              alt={t("lightbox.alt")}
              className={`max-w-full max-h-full object-contain ${standardImageLoaded ? "" : "invisible"}`}
              onLoad={() => setStandardImageLoaded(true)}
            />
          </div>
        )}

        {/* Right: Panel with mode tabs — collapsible overlay below md */}
        <MobileDetailPanel open={panelOpen} onOpenChange={setPanelOpen}>
          <div className="pt-2">
            <LightboxTabBar value={activeMode} onValueChange={setActiveMode} />
          </div>

          {/* Panel content */}
          <div className="flex-1 min-h-0 overflow-hidden flex flex-col">
            {activeMode === "ai" && (
              <ChatPanelContent
                messages={messages}
                isStreaming={isStreaming}
                error={chatError}
                hasConversation={conversation !== null}
                imagePath={imagePath}
                tokenCount={tokenCount}
                maxTokens={maxTokens}
                isTokenLimitReached={isTokenLimitReached}
                conversations={conversations}
                activeConversationId={conversation?.id}
                onSendMessage={sendMessage}
                onAbortStream={abortStream}
                onNewConversation={handleNewConversation}
                onDeleteConversation={handleDeleteConversation}
                onLoadConversation={handleLoadConversation}
                promptTokens={promptTokens}
                completionTokens={completionTokens}
                promptCacheHitTokens={promptCacheHitTokens}
                promptCacheMissTokens={promptCacheMissTokens}
                reasoningTokens={reasoningTokens}
                isPreviewing={isPreviewing}
                onPreviewImage={handlePreviewImage}
                onReturnToOriginal={handleReturnToOriginal}
              />
            )}
            {activeMode === "exif" && (
              <ExifPanelContent
                metadata={metadata}
                isLoading={metadataLoading}
                imagePath={imagePath}
                showGeoForm={isGeoFormVisible}
                onShowGeoForm={() => handleShowGeoForm(true)}
                onGpsSaved={handleGpsSaved}
              />
            )}
            {activeMode === "ocr" && (
              <OcrResultPanel
                ocrData={ocrData}
                llmData={llmData}
                recognizing={recognizing}
                onRecognize={handleRecognize}
                onSaveMd={handleSaveMd}
                onSaveHtml={handleSaveHtml}
                formatProcessingTime={formatProcessingTime}
                className="w-full bg-card p-4 h-full flex flex-col"
              />
            )}
            {activeMode === "people" && (
              <PeoplePanel
                people={people}
                loading={facesLoading}
                error={facesError}
                onRename={(personId) => {
                  const person = people.find((entry) => entry.personId === personId)
                  if (!person) return
                  setRenameTarget({ personId: person.personId, name: person.name })
                  fetchPersonSuggestions()
                    .then((response) => setSuggestionCatalog(response.people ?? []))
                    .catch(() => setSuggestionCatalog([]))
                }}
                className="w-full bg-card p-4 h-full flex flex-col"
              />
            )}
            {activeMode === "tags" && (
              <TagsPanel
                tagsData={tagsData}
                loading={tagsLoading}
                generating={tagsGenerating}
                error={tagsError}
                onGenerate={handleGenerateTags}
                formatProcessingTime={formatProcessingTime}
                className="w-full bg-card p-4 h-full flex flex-col"
              />
            )}
          </div>
        </MobileDetailPanel>
      </div>

      {selectedFace && !assignPickerOpen && !createFromFaceOpen && (
        <PeopleFaceActionDialog
          face={selectedFace}
          personLabel={selectedPersonLabel}
          busy={catalogBusy}
          onCancel={closeFaceActions}
          onAssign={openAssignPicker}
          onDetach={() => void handleDetachFace()}
          onCreate={() => setCreateFromFaceOpen(true)}
        />
      )}

      {selectedFace && assignPickerOpen && (
        <PersonPickerDialog
          title={t("lightbox.people.assignTitle")}
          people={catalog}
          loading={catalogBusy}
          onCancel={() => setAssignPickerOpen(false)}
          onPick={(personId) => void handleAssignToPerson(personId)}
        />
      )}

      {selectedFace && createFromFaceOpen && !nameConflict && (
        <CreatePersonDialog
          loading={catalogBusy}
          onCancel={() => setCreateFromFaceOpen(false)}
          onSubmit={(name) => void handleCreateFromFace(name)}
        />
      )}

      {renameTarget && !nameConflict && (
        <RenamePersonDialog
          initialName={renameTarget.name}
          people={suggestionCatalog.length > 0 ? suggestionCatalog : catalog}
          excludePersonId={renameTarget.personId}
          loading={catalogBusy}
          onCancel={() => setRenameTarget(null)}
          onSubmit={(name) => void handleRenamePerson(name)}
        />
      )}

      {nameConflict && (
        <PersonNameConflictDialog
          pendingName={nameConflict.pendingName}
          conflict={nameConflict.conflict}
          mode={nameConflict.mode}
          loading={catalogBusy}
          onMerge={() => void handleNameConflictMerge()}
          onChangeName={handleNameConflictChangeName}
          onCancel={handleNameConflictCancel}
        />
      )}
    </LightboxDialog>
  )
}

// Wrapper to adapt ChatPanel to the unified layout (removes its own border-l and width)
function ChatPanelContent(props: {
  messages: import("@/types").ChatMessage[]
  isStreaming: boolean
  error: string | null
  hasConversation: boolean
  imagePath: string | null
  tokenCount: number
  maxTokens: number
  isTokenLimitReached: boolean
  conversations: import("@/types").Conversation[]
  activeConversationId?: number
  onSendMessage: (content: string) => void
  onAbortStream: () => void
  onNewConversation: () => void
  onDeleteConversation: () => void
  onLoadConversation: (id: number) => void
  promptTokens?: number
  completionTokens?: number
  promptCacheHitTokens?: number
  promptCacheMissTokens?: number
  reasoningTokens?: number
  isPreviewing?: boolean
  onPreviewImage?: (path: string) => void
  onReturnToOriginal?: () => void
}) {
  return (
    <ChatPanel
      {...props}
      className="w-full h-full flex flex-col bg-card"
    />
  )
}

// EXIF panel content (adapted from ImageLightbox's MetadataContent)
function ExifPanelContent({
  metadata,
  isLoading,
  imagePath,
  showGeoForm,
  onShowGeoForm,
  onGpsSaved,
}: {
  metadata: ImageMetadataDTO | null
  isLoading: boolean
  imagePath: string
  showGeoForm: boolean
  onShowGeoForm: () => void
  onGpsSaved: () => void
}) {
  const { t } = useTranslation()

  return (
    <div className="h-full overflow-y-auto p-4">
      <h3 className="text-sm font-semibold mb-3">{t("metadata.title")}</h3>
      {isLoading ? (
        <MetadataSkeleton />
      ) : metadata ? (
        <MetadataContent
          metadata={metadata}
          imagePath={imagePath}
          showGeoForm={showGeoForm}
          onShowGeoForm={onShowGeoForm}
          onGpsSaved={onGpsSaved}
        />
      ) : (
        <div className="space-y-4">
          <p className="text-xs text-muted-foreground">{t("metadata.noData")}</p>
          <div>
            <div className="flex items-center gap-1.5 mb-2">
              <span className="text-muted-foreground"><FileText className="h-3.5 w-3.5" /></span>
              <span className="text-xs font-medium text-muted-foreground uppercase tracking-wider">{t("metadata.sectionFile")}</span>
            </div>
            <div className="flex justify-between items-baseline gap-2 text-xs">
              <span className="text-muted-foreground shrink-0">{t("metadata.file")}</span>
              <span className="font-medium text-right break-all" title={imagePath}>{imagePath}</span>
            </div>
          </div>
          <div>
            <div className="flex items-center gap-1.5 mb-2">
              <MapPin className="h-3.5 w-3.5 text-muted-foreground" />
              <span className="text-xs font-medium text-muted-foreground uppercase tracking-wider">{t("metadata.sectionLocation")}</span>
            </div>
            {showGeoForm ? (
              <GeoSearchForm imagePath={imagePath} onGpsSaved={onGpsSaved} />
            ) : (
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="w-full text-xs"
                onClick={onShowGeoForm}
              >
                <MapPinPlus className="h-3.5 w-3.5 mr-1.5" />
                {t("geo.addLocation")}
              </Button>
            )}
          </div>
        </div>
      )}
    </div>
  )
}

function MetadataSkeleton() {
  return (
    <div className="space-y-3">
      {Array.from({ length: 6 }).map((_, i) => (
        <div key={i} className="flex justify-between">
          <Skeleton className="h-3 w-20" />
          <Skeleton className="h-3 w-24" />
        </div>
      ))}
    </div>
  )
}

interface MetadataContentProps {
  metadata: ImageMetadataDTO
  imagePath: string
  showGeoForm: boolean
  onShowGeoForm: () => void
  onGpsSaved: () => void
}

function MetadataContent({ metadata, imagePath, showGeoForm, onShowGeoForm, onGpsSaved }: MetadataContentProps) {
  const { t } = useTranslation()

  const imageFields = buildFields([
    [t("metadata.dimensions"), metadata.dimensions],
  ])

  const cameraFields = buildFields([
    [t("metadata.camera"), metadata.cameraModel],
    [t("metadata.lens"), metadata.lensModel],
    [t("metadata.iso"), metadata.iso ? String(metadata.iso) : ""],
    [t("metadata.aperture"), metadata.aperture],
    [t("metadata.shutterSpeed"), metadata.shutterSpeed],
    [t("metadata.focalLength"), metadata.focalLength],
    [t("metadata.dateTaken"), metadata.dateTaken],
  ])

  const technicalFields = buildFields([
    [t("metadata.colorSpace"), metadata.colorSpace],
    [t("metadata.software"), metadata.software],
    [t("metadata.orientation"), metadata.orientation ? String(metadata.orientation) : ""],
  ])

  const coordsLabel =
    metadata.hasGps && metadata.gpsLatitude != null && metadata.gpsLongitude != null
      ? `${metadata.gpsLatitude.toFixed(4)}\u00b0, ${metadata.gpsLongitude.toFixed(4)}\u00b0`
      : ""
  const locationFields = buildFields([
    [t("metadata.nameLocal"), metadata.nameLocal],
    [t("metadata.nameEng"), metadata.nameEng],
    [t("metadata.coordinates"), coordsLabel],
  ])

  const hasAnything =
    imageFields.length > 0 ||
    cameraFields.length > 0 ||
    technicalFields.length > 0 ||
    locationFields.length > 0 ||
    !metadata.hasGps

  if (!hasAnything) {
    return <p className="text-xs text-muted-foreground">{t("metadata.noData")}</p>
  }

  return (
    <div className="space-y-4">
      {/* File section */}
      <div>
        <div className="flex items-center gap-1.5 mb-2">
          <span className="text-muted-foreground"><FileText className="h-3.5 w-3.5" /></span>
          <span className="text-xs font-medium text-muted-foreground uppercase tracking-wider">{t("metadata.sectionFile")}</span>
        </div>
        <div className="space-y-1.5">
          <div className="flex justify-between items-baseline gap-2 text-xs">
            <span className="text-muted-foreground shrink-0">{t("metadata.file")}</span>
            <span className="font-medium text-right break-all" title={imagePath}>
              {imagePath}
            </span>
          </div>
        </div>
      </div>

      {imageFields.length > 0 && (
        <MetadataSection icon={<ImageIcon className="h-3.5 w-3.5" />} title={t("metadata.sectionImage")} fields={imageFields} />
      )}
      {cameraFields.length > 0 && (
        <MetadataSection icon={<Camera className="h-3.5 w-3.5" />} title={t("metadata.sectionCamera")} fields={cameraFields} />
      )}
      {technicalFields.length > 0 && (
        <MetadataSection icon={<Info className="h-3.5 w-3.5" />} title={t("metadata.sectionTechnical")} fields={technicalFields} />
      )}

      {/* Location section */}
      <div>
        <div className="flex items-center gap-1.5 mb-2">
          <MapPin className="h-3.5 w-3.5 text-muted-foreground" />
          <span className="text-xs font-medium text-muted-foreground uppercase tracking-wider">{t("metadata.sectionLocation")}</span>
        </div>

        {showGeoForm ? (
          <GeoSearchForm imagePath={imagePath} date={metadata.dateTaken.slice(0, 10)} onGpsSaved={onGpsSaved} />
        ) : metadata.hasGps ? (
          <>
            <div className="space-y-1.5">
              {locationFields.map(([label, value]) => (
                <div key={label} className="flex justify-between items-baseline gap-2 text-xs">
                  <span className="text-muted-foreground shrink-0">{label}</span>
                  <span className="font-medium text-right truncate" title={value}>
                    {value}
                  </span>
                </div>
              ))}
            </div>
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="w-full text-xs mt-2"
              onClick={onShowGeoForm}
            >
              <Pencil className="h-3.5 w-3.5 mr-1.5" />
              {t("geo.editLocation")}
            </Button>
          </>
        ) : (
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="w-full text-xs"
            onClick={onShowGeoForm}
          >
            <MapPinPlus className="h-3.5 w-3.5 mr-1.5" />
            {t("geo.addLocation")}
          </Button>
        )}
      </div>
    </div>
  )
}

function MetadataSection({
  icon,
  title,
  fields,
}: {
  icon: React.ReactNode
  title: string
  fields: [string, string][]
}) {
  return (
    <div>
      <div className="flex items-center gap-1.5 mb-2">
        <span className="text-muted-foreground">{icon}</span>
        <span className="text-xs font-medium text-muted-foreground uppercase tracking-wider">{title}</span>
      </div>
      <div className="space-y-1.5">
        {fields.map(([label, value]) => (
          <div key={label} className="flex justify-between items-baseline gap-2 text-xs">
            <span className="text-muted-foreground shrink-0">{label}</span>
            <span className="font-medium text-right truncate" title={value}>
              {value}
            </span>
          </div>
        ))}
      </div>
    </div>
  )
}

function buildFields(entries: [string, string][]): [string, string][] {
  return entries.filter(([, value]) => value !== "" && value !== "0")
}
