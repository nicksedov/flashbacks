import type { ReactNode } from "react"
import type { LucideIcon } from "lucide-react"
import { GRID_COLUMNS } from "@/lib/constants"

interface GridSectionProps {
  /** Icon rendered on the left of the section header. */
  icon: LucideIcon
  /** Section label (folder name, date label, …). */
  label: string
  /** Optional tooltip for the label (e.g. the raw dirPath or date). */
  title?: string
  /** Item count shown after the label. */
  count: string
  /** Optional action rendered right-aligned in the header (e.g. bulk geo button). */
  action?: ReactNode
  /** Extra class for the wrapping section element (e.g. `mb-6`). */
  className?: string
  /** Id for the wrapping section element (e.g. `trash-date-group-…`). */
  id?: string
  /** The responsive thumbnail grid body. */
  children: ReactNode
}

/**
 * Shared section-grid primitive for grouped image collections (folder-grouped
 * gallery, EXIF groups, calendar date groups, trash date groups). Every
 * grouped collection renders its header and responsive grid through this
 * component so the column classes and header structure stay identical
 * everywhere (design-system.section-grid-* requirements).
 */
export function GridSection({
  icon: Icon,
  label,
  title,
  count,
  action,
  className,
  id,
  children,
}: GridSectionProps) {
  return (
    <div id={id} className={className}>
      <div className="flex items-center gap-2 mb-2 px-0.5">
        <Icon className="h-4 w-4 text-muted-foreground shrink-0" />
        <span className="text-sm font-medium truncate" title={title}>
          {label}
        </span>
        <span className="text-xs text-muted-foreground shrink-0">{count}</span>
        {action}
      </div>
      <div className={GRID_COLUMNS}>{children}</div>
    </div>
  )
}