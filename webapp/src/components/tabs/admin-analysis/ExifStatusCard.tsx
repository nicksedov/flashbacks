import { useCallback, useEffect, useState } from "react"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { fetchExifServiceStatus } from "@/api/endpoints"
import { Database, Loader2, RefreshCw } from "lucide-react"
import { useTranslation } from "@/i18n"
import type { ExifServiceStatus } from "@/types"

/** EXIF metadata service status card. */
export function ExifStatusCard() {
  const { t } = useTranslation()
  const [exifStatus, setExifStatus] = useState<ExifServiceStatus | null>(null)
  const [isExifLoading, setIsExifLoading] = useState(false)

  const loadExifStatus = useCallback(async () => {
    try { setIsExifLoading(true); const status = await fetchExifServiceStatus(); setExifStatus(status) }
    catch { setExifStatus(null) } finally { setIsExifLoading(false) }
  }, [])

  // Initial fetch (mirrors loadExifStatus, kept effect-local so the setState
  // calls happen after the await).
  useEffect(() => {
    let cancelled = false
    const load = async () => {
      try { setIsExifLoading(true); const status = await fetchExifServiceStatus(); if (!cancelled) setExifStatus(status) }
      catch { if (!cancelled) setExifStatus(null) }
      finally { if (!cancelled) setIsExifLoading(false) }
    }
    void load()
    return () => { cancelled = true }
  }, [])

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2"><Database className="h-5 w-5" />{t("adminPanel.exif.title")}</CardTitle>
        <CardDescription>{t("adminPanel.exif.description")}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="flex items-center justify-between rounded-lg bg-muted p-3">
          <div className="space-y-1">
            <div className="text-sm font-medium">{t("adminPanel.exif.status")}</div>
            {isExifLoading ? <div className="flex items-center gap-2 text-sm text-muted-foreground"><Loader2 className="h-4 w-4 animate-spin" />{t("common.loading")}</div> : (
              <div className="flex items-center gap-2">
                <span className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium ${
                  exifStatus?.enabled && exifStatus?.health === "healthy" ? "bg-green-100 text-green-800 dark:bg-green-900 dark:text-green-200" :
                  exifStatus?.health === "disabled" ? "bg-yellow-100 text-yellow-800 dark:bg-yellow-900 dark:text-yellow-200" :
                  "bg-red-100 text-red-800 dark:bg-red-900 dark:text-red-200"}`}>
                  {exifStatus?.enabled && exifStatus?.health === "healthy" ? t("adminPanel.exif.statusHealthy") :
                   exifStatus?.health === "disabled" ? t("adminPanel.exif.statusDisabled") :
                   t("adminPanel.exif.statusUnhealthy")}
                </span>
              </div>
            )}
          </div>
          <Button variant="outline" size="sm" onClick={loadExifStatus} disabled={isExifLoading}>
            {isExifLoading ? <Loader2 className="h-4 w-4 animate-spin" /> : <RefreshCw className="h-4 w-4" />}
          </Button>
        </div>
        {exifStatus?.error && <p className="text-xs text-destructive">{exifStatus.error}</p>}
      </CardContent>
    </Card>
  )
}