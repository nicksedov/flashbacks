export const PAGE_SIZES = [50, 100, 250, 500] as const
export const DEFAULT_PAGE_SIZE = 50
export const SCAN_POLL_INTERVAL = 1000

/**
 * Single source of truth for the responsive thumbnail-grid columns used by
 * every grouped image collection (gallery folders, EXIF groups, calendar
 * date groups, trash date groups). Components must reference this constant
 * instead of copying the class list.
 */
export const GRID_COLUMNS = "grid grid-cols-3 sm:grid-cols-4 md:grid-cols-6 lg:grid-cols-7 xl:grid-cols-8 gap-1.5"
