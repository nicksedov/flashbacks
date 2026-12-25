import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Checkbox } from "@/components/ui/checkbox"
import { Label } from "@/components/ui/label"
import { ScheduleEditor } from "@/components/ui/schedule-editor"
import { Loader2, Play, Square, Users } from "lucide-react"
import { useTranslation } from "@/i18n"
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
                <div className="flex items-center gap-4 rounded-lg bg-muted p-3">
                  <span className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium ${faceStatus.running ? "bg-green-100 text-green-800 dark:bg-green-900 dark:text-green-200" : "bg-gray-100 text-gray-800 dark:bg-gray-900 dark:text-gray-200"}`}>
                    {faceStatus.running ? t("tagScan.running") : t("tagScan.stopped")}
                  </span>
                  <div className="flex-1 text-sm text-muted-foreground">{t("faces.progress", { processed: faceStatus.processed, total: faceStatus.total })}</div>
                  <div className="flex gap-2">
                    {faceStatus.running ? (
                      <Button variant="outline" size="sm" onClick={handleStopFaces} disabled={isFaceStarting}><Square className="mr-1.5 h-3.5 w-3.5" />{t("faces.stop")}</Button>
                    ) : (
                      <Button variant="outline" size="sm" onClick={handleStartFaces} disabled={isFaceStarting}><Play className="mr-1.5 h-3.5 w-3.5" />{t("faces.start")}</Button>
                    )}
                  </div>
                </div>
              </div>
            )}
          </>
        )}
      </CardContent>
    </Card>
  )
}