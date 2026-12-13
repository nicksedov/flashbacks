import { ChevronLeft, ChevronRight } from "lucide-react"
import { useTranslation } from "@/i18n"
import { cn } from "@/lib/utils"

interface LightboxNavigationProps {
  onPrev: () => void
  onNext: () => void
  hasPrev: boolean
  hasNext: boolean
}

/**
 * Navigation chevrons overlaid on the lightbox image stage. They flip through
 * the images in the order the host view lists them, and disappear on the
 * boundary sides so the stage only offers the moves that exist.
 */
export function LightboxNavigation({ onPrev, onNext, hasPrev, hasNext }: LightboxNavigationProps) {
  const { t } = useTranslation()

  return (
    <>
      {hasPrev && (
        <button
          type="button"
          data-testid="lightbox-prev"
          aria-label={t("lightbox.nav.prev")}
          onClick={onPrev}
          className={cn(
            "absolute left-2 top-1/2 -translate-y-1/2 z-20",
            "flex h-11 w-11 items-center justify-center rounded-full",
            "bg-black/40 text-white hover:bg-black/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white",
            "transition-colors md:h-9 md:w-9"
          )}
        >
          <ChevronLeft className="h-6 w-6 md:h-5 md:w-5" />
        </button>
      )}
      {hasNext && (
        <button
          type="button"
          data-testid="lightbox-next"
          aria-label={t("lightbox.nav.next")}
          onClick={onNext}
          className={cn(
            "absolute right-2 top-1/2 -translate-y-1/2 z-20",
            "flex h-11 w-11 items-center justify-center rounded-full",
            "bg-black/40 text-white hover:bg-black/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white",
            "transition-colors md:h-9 md:w-9"
          )}
        >
          <ChevronRight className="h-6 w-6 md:h-5 md:w-5" />
        </button>
      )}
    </>
  )
}