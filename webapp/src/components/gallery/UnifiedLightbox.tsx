import { useCallback, useEffect, useState } from "react"
import { useTranslation } from "@/i18n"
import { LightboxDialog } from "./lightbox/LightboxDialog"
import { buildImageUrl } from "@/utils/buildImageUrl"
import { OcrResultPanel } from "./lightbox/OcrResultPanel"
import { PeoplePanel } from "./lightbox/PeoplePanel"
import { PeopleFaceActionDialog } from "./lightbox/PeopleFaceActionDialog"
import { TagsPanel } from "./lightbox/TagsPanel"
import { ChatPanel } from "./lightbox/ChatPanel"
import { MobileDetailPanel } from "./lightbox/MobileDetailPanel"
import { LightboxImageStage } from "./lightbox/LightboxImageStage"
import { ExifPanelContent } from "./lightbox/MetadataPanel"
import { useOcrState } from "@/hooks/useOcrState"
import { useTagsState } from "@/hooks/useTagsState"
import { useImageFaces } from "@/hooks/useImageFaces"
import { useImageDimensions } from "@/hooks/useImageDimensions"
import { useFileExport } from "@/hooks/useFileExport"
import { useChatAgent } from "@/hooks/useChatAgent"
import { useImageMetadata } from "@/hooks/useImageMetadata"
import { useLightboxPeopleCatalog } from "./hooks/useLightboxPeopleCatalog"
import { useEnhancement } from "./hooks/useEnhancement"
import { useChatImagePreview } from "./hooks/useChatImagePreview"
import {
  CreatePersonDialog,
  PersonNameConflictDialog,
  PersonPickerDialog,
  RenamePersonDialog,
} from "@/components/people/PeopleDialogs"
import { LightboxTabBar } from "./lightbox/lightboxChrome"
import type { LightboxMode } from "./lightbox/lightboxChrome"
import type { ChatMessage, Conversation } from "@/types"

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
  const [internalShowGeoForm, setInternalShowGeoForm] = useState(false)
  const [standardImageLoaded, setStandardImageLoaded] = useState(false)
  const [panelOpen, setPanelOpen] = useState(false)
  const isGeoFormVisible = showGeoForm ?? internalShowGeoForm

  // Chat search result preview on the image stage. Declared early because the
  // keyboard navigation effect below suspends host navigation while a preview
  // is open, and the per-image reset block clears it.
  const {
    isPreviewing,
    previewedPath,
    previewFallbackUrl,
    handlePreviewImage,
    handleReturnToOriginal,
    handlePreviewImageError,
    resetPreview,
  } = useChatImagePreview(imagePath, () => setPanelOpen(false))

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

  const handleShowGeoForm = useCallback((show: boolean) => {
    if (onShowGeoFormChange) {
      onShowGeoFormChange(show)
    } else {
      setInternalShowGeoForm(show)
    }
  }, [onShowGeoFormChange])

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

  // People catalog management (assign/create/rename/merge, name conflicts).
  // The hook owns the selected face; the orchestrator resolves the person
  // label from the faces list it already loads.
  const {
    catalog,
    suggestionCatalog,
    catalogBusy,
    selectedFace,
    assignPickerOpen,
    createFromFaceOpen,
    renameTarget,
    nameConflict,
    openFaceActions,
    closeFaceActions,
    openAssignPicker,
    handleAssignToPerson,
    handleDetachFace,
    handleCreateFromFace,
    handleRenamePerson,
    handleNameConflictMerge,
    handleNameConflictChangeName,
    handleNameConflictCancel,
    startRename,
    setCreateFromFaceOpen,
    setAssignPickerOpen,
    setRenameTarget,
    resetCatalog,
  } = useLightboxPeopleCatalog({
    imagePath,
    activeMode,
    refreshFaces,
    onPeopleChanged,
    t,
  })

  const selectedPerson =
    selectedFace && selectedFace.personId !== 0
      ? people.find((person) => person.personId === selectedFace.personId) ?? null
      : null
  const selectedPersonLabel = selectedPerson
    ? selectedPerson.name || t("people.unnamed", { id: selectedPerson.personId })
    : ""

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

  // Reset conversation state and load/create when the image changes. Keyed on
  // imagePath only: switching away from the AI tab and back must NOT wipe the
  // in-progress conversation, or the chat disappears after a tab round-trip.
  useEffect(() => {
    if (!imagePath) return

    // Reset state for the image (clears conversation and messages)
    resetForImage(imagePath)

    // Load existing conversations for this image
    loadConversations(imagePath)
  }, [imagePath, resetForImage, loadConversations])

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

  // AI image enhancement (enhanced-path approval flow + cache busting).
  const {
    standardImageVersion,
    enhancedPath,
    isReplacing,
    isSavingCopy,
    isRejecting,
    handleReplaceEnhancement,
    handleSaveCopyEnhancement,
    handleRejectEnhancement,
    resetEnhancement,
  } = useEnhancement(imagePath, messages)

  // Reset per-image state when imagePath changes (during render, not in effect)
  const [prevImagePath, setPrevImagePath] = useState(imagePath)
  const [prevInitialMode, setPrevInitialMode] = useState(initialMode)
  if (imagePath !== prevImagePath || initialMode !== prevInitialMode) {
    setPrevImagePath(imagePath)
    setPrevInitialMode(initialMode)
    setActiveMode(initialMode)
    setInternalShowGeoForm(false)
    setStandardImageLoaded(false)
    setPanelOpen(false)
    resetCatalog()
    resetEnhancement()
    resetPreview()
  }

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

  const handleClose = useCallback(() => {
    abortStream()
    resetOcr()
    resetTags()
    resetForImage("")
    setInternalShowGeoForm(false)
    resetPreview()
    onClose()
  }, [abortStream, resetOcr, resetTags, resetForImage, resetPreview, onClose])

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
        <LightboxImageStage
          activeMode={activeMode}
          imagePath={imagePath}
          imagePaths={imagePaths}
          onNavigatePrev={onNavigatePrev}
          onNavigateNext={onNavigateNext}
          standardImageUrl={standardImageUrl}
          displayedImageUrl={displayedImageUrl}
          standardImageLoaded={standardImageLoaded}
          onImageLoaded={() => setStandardImageLoaded(true)}
          isPreviewing={isPreviewing}
          onPreviewImageError={handlePreviewImageError}
          onReturnToOriginal={handleReturnToOriginal}
          enhancedPath={enhancedPath}
          enhancedImageUrl={enhancedImageUrl}
          onReplaceEnhancement={handleReplaceEnhancement}
          onSaveCopyEnhancement={handleSaveCopyEnhancement}
          onRejectEnhancement={handleRejectEnhancement}
          isReplacing={isReplacing}
          isSavingCopy={isSavingCopy}
          isRejecting={isRejecting}
          faces={faces}
          people={people}
          facesLoading={facesLoading}
          imageRef={imageRef}
          displayDimensions={displayDimensions}
          naturalDimensions={naturalDimensions}
          imageLoaded={imageLoaded}
          handleImageLoad={handleImageLoad}
          selectedFaceId={selectedFace?.id ?? null}
          onSelectFace={openFaceActions}
          ocrImageUrl={ocrImageUrl}
          ocrData={ocrData}
          isTextDocument={isTextDocument}
          ocrLoading={ocrLoading}
          isOcrRotated={isOcrRotated}
        />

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
                  startRename(person)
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
function ChatPanelContent(props: ChatPanelContentProps) {
  return (
    <ChatPanel
      {...props}
      className="w-full h-full flex flex-col bg-card"
    />
  )
}

interface ChatPanelContentProps {
  messages: ChatMessage[]
  isStreaming: boolean
  error: string | null
  hasConversation: boolean
  imagePath: string | null
  tokenCount: number
  maxTokens: number
  isTokenLimitReached: boolean
  conversations: Conversation[]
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
}
