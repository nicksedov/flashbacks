import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Checkbox } from "@/components/ui/checkbox"
import { Label } from "@/components/ui/label"
import { ScheduleEditor } from "@/components/ui/schedule-editor"
import { Loader2, Play, Square, Users } from "lucide-react"
import { useTranslation } from "@/i18n"
import { derivePeriodicJobState } from "@/lib/periodic-job-status"
import { PeriodicJobProgress } from "./PeriodicJobProgress"
import { PeriodicJobStatusSection } from "./PeriodicJobStatusSection"
import type { UseFaceRecognitionResult } from "./hooks/useFaceRecognition"

interface FaceRecognitionCardProps {
  faces: UseFaceRecognitionResult
}

/** Face recognition card: schedule form plus live job status controls. */
export function FaceRecognitionCard({ faces }: FaceRecognitionCardProps) {
  const { t } = useTranslation()
  const {
    faceEnabled,
    faceDays,
    faceStartHour,
    faceStartMinute,
    faceEndHour,
    faceEndMinute,
    faceStatus,
    isFaceSaving,
    isFaceStarting,
    faceFormDirty,
    handleSaveFaceSchedule,
    toggleFaceDay,
    handleFaceFieldChange,
    handleStartFaces,
    handleStopFaces,
  } = faces

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2"><Users className="h-5 w-5" />{t("faces.title")}</CardTitle>
        <CardDescription>{t("faces.description")}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="flex items-center space-x-2 rounded-lg bg-muted p-3">
          <Checkbox id="faces-enabled" checked={faceEnabled} onCheckedChange={checked => handleFaceFieldChange("faceEnabled", checked === true)} />
          <div className="space-y-0.5"><Label htmlFor="faces-enabled">{t("faces.enabled")}</Label><p className="text-xs text-muted-foreground">{t("faces.description")}</p></div>
        </div>
        {faceEnabled && (
          <>
            <ScheduleEditor
              mode="window"
              idPrefix="faces"
              days={faceDays}
              onToggleDay={toggleFaceDay}
              startHour={faceStartHour}
              startMinute={faceStartMinute}
              endHour={faceEndHour}
              endMinute={faceEndMinute}
              onStartHourChange={v => handleFaceFieldChange("faceStartHour", v)}
              onStartMinuteChange={v => handleFaceFieldChange("faceStartMinute", v)}
              onEndHourChange={v => handleFaceFieldChange("faceEndHour", v)}
              onEndMinuteChange={v => handleFaceFieldChange("faceEndMinute", v)}
              action={
                <Button onClick={handleSaveFaceSchedule} disabled={isFaceSaving || !faceFormDirty}>
                  {isFaceSaving ? <><Loader2 className="mr-2 h-4 w-4 animate-spin" />{t("common.saving")}</> : t("common.save")}
                </Button>
              }
            />
            {faceStatus && (
              <div className="space-y-2">
                <Label>{t("faces.status")}</Label>
                <PeriodicJobStatusSection
                  state={derivePeriodicJobState({
                    running: faceStatus.running,
                    windowOpen: faceStatus.windowOpen,
                  })}
                  counters={t("faces.progress", { processed: faceStatus.processed, total: faceStatus.total })}
                  actions={
                    faceStatus.running ? (
                      <Button variant="outline" size="sm" onClick={handleStopFaces} disabled={isFaceStarting}><Square className="mr-1.5 h-3.5 w-3.5" />{t("faces.stop")}</Button>
                    ) : (
                      <Button variant="outline" size="sm" onClick={handleStartFaces} disabled={isFaceStarting}><Play className="mr-1.5 h-3.5 w-3.5" />{t("faces.start")}</Button>
                    )
                  }
                  progress={faceStatus.total > 0 ? (
                    <PeriodicJobProgress
                      processed={faceStatus.processed}
                      total={faceStatus.total}
                      statsText={t("faces.progress", { processed: faceStatus.processed, total: faceStatus.total })}
                    />
                  ) : undefined}
                  nextRunAt={faceStatus.nextRunAt}
                  lastError={faceStatus.lastError}
                />
              </div>
            )}
          </>
        )}
      </CardContent>
    </Card>
  )
}