import { CalendarDays } from "lucide-react"
import { useTranslation } from "@/i18n"
import type { TrashDateGroup, TrashItemDTO } from "@/types"
import { GridSection } from "@/components/gallery/GridSection"
import { TrashTile } from "./TrashTile"

interface TrashTileGridProps {
  groups: TrashDateGroup[]
  onView: (item: TrashItemDTO) => void
  onRestore: (item: TrashItemDTO) => void
  /** Image loading strategy: "lazy" (default) or "eager". */
  loading?: "lazy" | "eager"
}

/**
 * Responsive thumbnail grid for the Trash view, grouped by deletion date
 * (newest first), using the same breakpoints as the gallery grid.
 */
export function TrashTileGrid({ groups, onView, onRestore, loading = "lazy" }: TrashTileGridProps) {
  const { t } = useTranslation()

  return (
    <div className="space-y-5">
      {groups.map((group) => (
        <GridSection
          key={group.date}
          id={`trash-date-group-${group.date}`}
          icon={CalendarDays}
          label={group.label}
          title={group.date}
          count={t("trashTab.itemCount", { count: group.itemCount.toString() })}
        >
          {group.items.map((item) => (
            <TrashTile
              key={item.id}
              item={item}
              onView={onView}
              onRestore={onRestore}
              loading={loading}
            />
          ))}
        </GridSection>
      ))}
    </div>
  )
}
