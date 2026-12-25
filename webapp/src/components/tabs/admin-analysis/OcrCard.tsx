import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Loader2, Play, RefreshCw, Shield, Square, Zap } from "lucide-react"
import { useTranslation } from "@/i18n"
import { useOcrScan } from "./hooks/useOcrScan"

/** OCR document-search service card: health status, worker count and scan controls. */
export function OcrCard() {
  const { t } = useTranslation()
  const {
    ocrStatus,
    isOcrLoading,
    ocrScanning,
    ocrScanStatus,
    ocrConcurrentWorkers,
    isSavingWorkers,
    loadOCRStatus,
    handleStartOcrScanAll,
    handleStartOcrScanChanges,
    handleStopOcrScan,
    handleSaveOcrWorkers,
    handleWorkersInputChange,
  } = useOcrScan()

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <Shield className="h-5 w-5" />
          {t("adminPanel.ocr.title")}
        </CardTitle>
        <CardDescription>{t("adminPanel.ocr.description")}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="flex items-center justify-between rounded-lg bg-muted p-3">
          <div className="space-y-1">
            <div className="text-sm font-medium">{t("adminPanel.ocr.status")}</div>
            {isOcrLoading ? (
              <div className="flex items-center gap-2 text-sm text-muted-foreground"><Loader2 className="h-4 w-4 animate-spin" />{t("common.loading")}</div>
            ) : (
              <div className="flex items-center gap-2">
                <span className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium ${
                  ocrStatus?.enabled && ocrStatus?.health === "healthy" ? "bg-green-100 text-green-800 dark:bg-green-900 dark:text-green-200" :
                  ocrStatus?.error || (ocrStatus?.enabled && ocrStatus?.health !== "healthy") ? "bg-red-100 text-red-800 dark:bg-red-900 dark:text-red-200" :
                  "bg-yellow-100 text-yellow-800 dark:bg-yellow-900 dark:text-yellow-200"}`}>
                  {ocrStatus?.enabled && ocrStatus?.health === "healthy" ? t("adminPanel.ocr.statusHealthy") :
                   ocrStatus?.error || (ocrStatus?.enabled && ocrStatus?.health !== "healthy") ? t("adminPanel.ocr.statusError") :
                   t("adminPanel.ocr.statusDisabled")}
                </span>
              </div>
            )}
          </div>
          <Button variant="outline" size="sm" onClick={loadOCRStatus} disabled={isOcrLoading}>
            {isOcrLoading ? <Loader2 className="h-4 w-4 animate-spin" /> : <RefreshCw className="h-4 w-4" />}
          </Button>
        </div>
        <div className="space-y-2">
          <Label htmlFor="ocr-workers-input">{t("adminPanel.ocr.concurrentWorkers")}</Label>
          <p className="text-xs text-muted-foreground">{t("adminPanel.ocr.concurrentWorkersDescription")}</p>
          <div className="flex gap-2">
            <Input id="ocr-workers-input" type="number" min={0} value={ocrConcurrentWorkers} onChange={e => handleWorkersInputChange(e.target.value)} className="w-24" />
            <Button onClick={handleSaveOcrWorkers} disabled={isSavingWorkers} size="default">{isSavingWorkers ? t("common.saving") : t("common.save")}</Button>
          </div>
        </div>
        {ocrScanning && ocrScanStatus && (
          <div className="p-4 bg-muted rounded-lg">
            <div className="flex items-center gap-2"><Loader2 className="h-4 w-4 animate-spin" /><span className="text-sm">{t("ocr.filesProcessed", { count: ocrScanStatus.filesProcessed, total: ocrScanStatus.totalFiles })}</span></div>
            <p className="text-xs text-muted-foreground mt-1">{ocrScanStatus.progress}</p>
          </div>
        )}
        <div className="flex gap-2">
          <Button onClick={handleStartOcrScanChanges} disabled={ocrScanning} variant="outline" size="sm"><Zap className={`mr-1.5 h-3.5 w-3.5 ${ocrScanning ? "animate-spin" : ""}`} />{t("adminPanel.ocr.scanChanges")}</Button>
          <Button onClick={handleStartOcrScanAll} disabled={ocrScanning} variant="outline" size="sm"><Play className={`mr-1.5 h-3.5 w-3.5 ${ocrScanning ? "animate-spin" : ""}`} />{t("adminPanel.ocr.scanAll")}</Button>
          {ocrScanning && <Button onClick={handleStopOcrScan} variant="destructive" size="sm"><Square className="mr-1.5 h-3.5 w-3.5" />{t("adminPanel.ocr.stopScanning")}</Button>}
        </div>
      </CardContent>
    </Card>
  )
}