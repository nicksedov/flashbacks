import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Checkbox } from "@/components/ui/checkbox"
import { Label } from "@/components/ui/label"
import { ScheduleEditor } from "@/components/ui/schedule-editor"
import { Loader2, Play, Square, Wand2 } from "lucide-react"
import { useTranslation } from "@/i18n"
import { deriveTagScanState } from "@/lib/tag-scan-status"
import { TagScanProgress } from "./TagScanProgress"
import { TagScanStatusBadge } from "./TagScanStatusBadge"
import type { UseTagScanResult } from "./hooks/useTagScan"

interface TagScanCardProps {
  tagScan: UseTagScanResult
}

/** Automatic image tagging card: schedule form plus live job status controls. */
export function TagScanCard({ tagScan }: TagScanCardProps) {
  const { t } = useTranslation()
  const {
    tagScanEnabled,
    tagScanDays,
    tagScanStartHour,
    tagScanStartMinute,
    tagScanEndHour,
    tagScanEndMinute,
    tagScanStatus,
    isTagScanSaving,
    isTagScanPausing,
    tagScanFormDirty,
    handleSaveTagScanSchedule,
    toggleTagScanDay,
    handleTagScanFieldChange,
    handlePauseTagScan,
    handleResumeTagScan,
  } = tagScan
  const tagState = tagScanStatus ? deriveTagScanState(tagScanStatus) : null

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2"><Wand2 className="h-5 w-5" />{t("tagScan.title")}</CardTitle>
        <CardDescription>{t("tagScan.description")}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="flex items-center space-x-2 rounded-lg bg-muted p-3">
          <Checkbox id="tag-scan-enabled" checked={tagScanEnabled} onCheckedChange={checked => handleTagScanFieldChange("tagScanEnabled", checked === true)} />
          <div className="space-y-0.5"><Label htmlFor="tag-scan-enabled">{t("tagScan.enabled")}</Label><p className="text-xs text-muted-foreground">{t("tagScan.description")}</p></div>
        </div>
        {tagScanEnabled && (
          <>
            <p className="text-xs text-muted-foreground">{t("tagScan.scheduleHint")}</p>
            <ScheduleEditor
              mode="window"
              idPrefix="tag-scan"
              days={tagScanDays}
              onToggleDay={toggleTagScanDay}
              startHour={tagScanStartHour}
              startMinute={tagScanStartMinute}
              endHour={tagScanEndHour}
              endMinute={tagScanEndMinute}
              onStartHourChange={v => handleTagScanFieldChange("tagScanStartHour", v)}
              onStartMinuteChange={v => handleTagScanFieldChange("tagScanStartMinute", v)}
              onEndHourChange={v => handleTagScanFieldChange("tagScanEndHour", v)}
              onEndMinuteChange={v => handleTagScanFieldChange("tagScanEndMinute", v)}
              action={
                <Button onClick={handleSaveTagScanSchedule} disabled={isTagScanSaving || !tagScanFormDirty}>
                  {isTagScanSaving ? <><Loader2 className="mr-2 h-4 w-4 animate-spin" />{t("common.saving")}</> : t("common.save")}
                </Button>
              }
            />
            {tagScanStatus && (
              <div className="space-y-2">
                <Label>{t("tagScan.status")}</Label>
                <div className="flex items-center gap-4 rounded-lg bg-muted p-3">
                  <div className="flex items-center gap-2">
                    <TagScanStatusBadge status={tagScanStatus} />
                  </div>
                  <div className="flex-1 text-sm text-muted-foreground">{tagScanStatus.scanned} {t("tagScan.of")} {tagScanStatus.total} {t("tagScan.images")}</div>
                  <div className="flex gap-2">
                    {tagState === "paused" ? (
                      <Button variant="outline" size="sm" onClick={handleResumeTagScan} disabled={isTagScanPausing || !tagScanStatus.running}><Play className="mr-1.5 h-3.5 w-3.5" />{isTagScanPausing ? t("common.saving") : t("tagScan.resume")}</Button>
                    ) : (
                      // Pause stays visible in every non-paused state and only
                      // becomes actionable while the job is actually scanning.
                      <Button variant="outline" size="sm" onClick={handlePauseTagScan} disabled={isTagScanPausing || tagState !== "running"}><Square className="mr-1.5 h-3.5 w-3.5" />{isTagScanPausing ? t("common.saving") : t("tagScan.pause")}</Button>
                    )}
                  </div>
                </div>
                {tagScanStatus.total > 0 && <TagScanProgress status={tagScanStatus} />}
                {tagScanStatus.currentImage && <p className="text-xs text-muted-foreground">{t("tagScan.currentImage")}: {tagScanStatus.currentImage}</p>}
                {tagScanStatus.lastError && <p className="text-xs text-destructive">{t("tagScan.lastError")}: {tagScanStatus.lastError}</p>}
              </div>
            )}
          </>
        )}
      </CardContent>
    </Card>
  )
}