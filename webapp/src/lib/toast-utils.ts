import { toast } from "sonner"

/**
 * Show a success toast notification.
 */
export function showToastSuccess(message: string): void {
  toast.success(message)
}

/**
 * Show an error toast notification.
 */
export function showToastError(error: string | Error): void {
  const message = error instanceof Error ? error.message : error
  toast.error(message)
}
