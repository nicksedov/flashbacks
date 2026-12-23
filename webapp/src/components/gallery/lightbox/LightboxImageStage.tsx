import { useTranslation } from "@/i18n"
import { Button } from "@/components/ui/button"
import { ArrowLeft } from "lucide-react"
import { PeopleImagePanel } from "./PeopleImagePanel"
import { OcrImagePanel } from "./OcrImagePanel"
import { ImageCompareSlider } from "./ImageCompareSlider"
import { LightboxNavigation } from "./LightboxNavigation"
import type { LightboxMode } from "./lightboxChrome"
import type { ImagePerson } from "@/hooks/useImageFaces"
import type { ImageFaceDTO, OcrDataResponse } from "@/types"

export interface LightboxImageStageProps {
  activeMode: LightboxMode
  /** The host image path; used for the navigation chevrons. */
  imagePath: string
  /** Ordered image paths of the host view; enables the prev/next chevrons. */
  imagePaths: string[]
  onNavigatePrev?: () => void
  onNavigateNext?: () => void

  // Default / preview stage
  standardImageUrl: string
  displayedImageUrl: string
  standardImageLoaded: boolean
  onImageLoaded: () => void
  /** True while a chat search result (not the host image) is on the stage. */
  isPreviewing: boolean
  onPreviewImageError: () => void
  onReturnToOriginal: () => void

  // Enhancement compare stage
  enhancedPath: string | null
  enhancedImageUrl: string
  onReplaceEnhancement: () => void
  onSaveCopyEnhancement: () => void
  onRejectEnhancement: () => void
  isReplacing: boolean
  isSavingCopy: boolean
  isRejecting: boolean

  // People stage
  faces: ImageFaceDTO[]
  people: ImagePerson[]
  facesLoading: boolean
  imageRef: React.RefObject<HTMLImageElement | null>
  displayDimensions: { width: number; height: number } | null
  naturalDimensions: { width: number; height: number } | null
  imageLoaded: boolean
  handleImageLoad: () => void
  selectedFaceId: number | null
  onSelectFace: (face: ImageFaceDTO) => void

  // OCR stage
  ocrImageUrl: string
  ocrData: OcrDataResponse | null
  isTextDocument: boolean
  ocrLoading: boolean
  isOcrRotated: boolean
}

/**
 * The left image panel of the lightbox: the photo with the mode-specific
 * overlay (face boxes, OCR boxes), the chat preview with its return control,
 * or the enhancement comparison slider. Purely presentational — every value
 * arrives through props.
 */
export function LightboxImageStage({
  activeMode,
  imagePath,
  imagePaths,
  onNavigatePrev,
  onNavigateNext,
  standardImageUrl,
  displayedImageUrl,
  standardImageLoaded,
  onImageLoaded,
  isPreviewing,
  onPreviewImageError,
  onReturnToOriginal,
  enhancedPath,
  enhancedImageUrl,
  onReplaceEnhancement,
  onSaveCopyEnhancement,
  onRejectEnhancement,
  isReplacing,
  isSavingCopy,
  isRejecting,
  faces,
  people,
  facesLoading,
  imageRef,
  displayDimensions,
  naturalDimensions,
  imageLoaded,
  handleImageLoad,
  selectedFaceId,
  onSelectFace,
  ocrImageUrl,
  ocrData,
  isTextDocument,
  ocrLoading,
  isOcrRotated,
}: LightboxImageStageProps) {
  const { t } = useTranslation()

  return (
    <>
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
          onSelectFace={onSelectFace}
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
            onLoad={onImageLoaded}
            onError={onPreviewImageError}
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
              onClick={onReturnToOriginal}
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
            onReplace={onReplaceEnhancement}
            onSaveCopy={onSaveCopyEnhancement}
            onReject={onRejectEnhancement}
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
            onLoad={onImageLoaded}
          />
        </div>
      )}
    </>
  )
}