import { useEffect, useRef } from "react"
import { useGallerySelection } from "@/providers/useGallerySelection"

export interface SelectionActions {
  /** Clear the current selection. */
  clear: () => void
  /** Open the delete flow for the selection. */
  del: () => void
  /** Open the move flow for the selection. */
  move: () => void
}

/**
 * Registers the active selection's actions (clear/delete/move) in the gallery
 * selection context so the header can display the selection toolbar, and
 * unregisters them when the selection becomes empty or the view unmounts.
 *
 * Callbacks are kept in a ref updated after each render so callers can pass
 * fresh closures without re-triggering the registration effect.
 */
export function useRegisteredSelectionActions(
  count: number,
  { clear, del, move }: SelectionActions
): void {
  const { registerActions } = useGallerySelection()
  const latestRef = useRef({ count, clear, del, move })

  // Keep the ref in sync after each render (refs must not be written in render).
  useEffect(() => {
    latestRef.current = { count, clear, del, move }
  })

  useEffect(() => {
    if (count > 0) {
      registerActions({
        count,
        clear: latestRef.current.clear,
        del: latestRef.current.del,
        move: latestRef.current.move,
      })
    } else {
      registerActions(null)
    }
    return () => {
      registerActions(null)
    }
  }, [count, registerActions])
}