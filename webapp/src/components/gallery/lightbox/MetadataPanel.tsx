import { Camera, MapPin, MapPinPlus, Image as ImageIcon, Pencil, FileText, Info } from "lucide-react"
import { useTranslation } from "@/i18n"
import { GeoSearchForm } from "../GeoSearchForm"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import type { ImageMetadataDTO } from "@/types"

export interface ExifPanelContentProps {
  metadata: ImageMetadataDTO | null
  isLoading: boolean
  imagePath: string
  showGeoForm: boolean
  onShowGeoForm: () => void
  onGpsSaved: () => void
}

/**
 * EXIF panel of the lightbox: file, image, camera, technical and location
 * sections. Purely presentational — every value arrives through props.
 */
export function ExifPanelContent({
  metadata,
  isLoading,
  imagePath,
  showGeoForm,
  onShowGeoForm,
  onGpsSaved,
}: ExifPanelContentProps) {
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