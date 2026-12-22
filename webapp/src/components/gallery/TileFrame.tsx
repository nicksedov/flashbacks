import { type ReactNode, useState } from "react"
import { useTranslation } from "@/i18n"
import { cn } from "@/lib/utils"

interface TileFrameProps {
  fileName: string
  /** Thumbnail image or custom content rendered in the tile body. */
  children: ReactNode
  onClick: () => void
  selected?: boolean
  /** Custom container class for the thumbnail area (defaults to gallery grid style). */
  className?: string
}

/**
 * Shared image tile frame: clickable aspect-square thumbnail, optional selection
 * ring, and a fileName caption. Used by ImageTile, ExifImageTile, and other tiles.
 */
export function TileFrame({ fileName, children, onClick, selected, className }: TileFrameProps) {
  return (
    <div
      role="button"
      tabIndex={0}
      className="group flex flex-col cursor-pointer"
      data-slot="gallery-tile"
      data-file-name={fileName}
      onClick={onClick}
      onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); onClick(); } }}
    >
      <div
        className={`relative aspect-square overflow-hidden rounded-lg border transition-all ${
          className ?? "bg-muted"
        } ${selected ? "ring-2 ring-primary border-primary" : "hover:ring-2 hover:ring-ring"}`}
      >
        {children}
      </div>
      <p className="text-[11px] text-muted-foreground truncate mt-1 px-0.5 w-full text-center" title={fileName}>
        {fileName}
      </p>
    </div>
  )
}

/**
 * Default thumbnail body with a shimmering placeholder frame while the image
 * streams in, and a "no preview" fallback when there is no source. The
 * placeholder matches the tile's aspect-square frame so the grid fills in
 * tile by tile instead of popping in after the fetch resolves.
 */
export function TileThumbnail({ src, alt, loading = "lazy" }: { src?: string; alt: string; loading?: "lazy" | "eager" }) {
  const { t } = useTranslation()
  const [loaded, setLoaded] = useState(false)

  if (!src) {
    return (
      <div className="flex h-full items-center justify-center text-xs text-muted-foreground">
        {t("gallery.noPreview")}
      </div>
    )
  }

  return (
    <>
      {!loaded && (
        <div
          data-slot="thumbnail-placeholder"
          className="absolute inset-0 aspect-square animate-pulse bg-muted"
          aria-hidden="true"
        />
      )}
      <img
        src={src}
        alt={alt}
        className={cn("h-full w-full object-cover", !loaded && "opacity-0")}
        loading={loading}
        onLoad={() => setLoaded(true)}
        onError={() => setLoaded(true)}
      />
    </>
  )
}
