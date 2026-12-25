import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { SearchableSelect } from "@/components/ui/searchable-select"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Loader2, RefreshCw, Wand2 } from "lucide-react"
import { useTranslation } from "@/i18n"
import { filterModelsForInstrument } from "@/lib/llm-model-filter"
import type { LlmInstrumentType } from "@/types"
import { formatModelLabel, INSTRUMENT_DESCRIPTIONS, INSTRUMENT_LABELS } from "./constants"
import type { UseLlmInstrumentsResult } from "./hooks/useLlmInstruments"

interface InstrumentCardProps {
  llm: UseLlmInstrumentsResult
  type: LlmInstrumentType
}

/** Provider/model picker card for a single LLM instrument. */
export function InstrumentCard({ llm, type }: InstrumentCardProps) {
  const { t } = useTranslation()
  const instrument = llm.llmSettings.instruments.find(i => i.type === type)
  const alias = instrument?.providerAlias ?? ""
  const model = instrument?.model ?? ""
  const models = llm.modelCache[alias] ?? []
  const compatibleModels = filterModelsForInstrument(models, type)
  const modelOptions = compatibleModels.map((m) => ({ value: m.id, label: formatModelLabel(m) }))
  const isManual = llm.manualModelInputs.has(type)
  const isLoadingModelsVal = llm.loadingModelsAlias === alias

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <Wand2 className="h-5 w-5" />
          {t(INSTRUMENT_LABELS[type] as never)}
        </CardTitle>
        <CardDescription>{t(INSTRUMENT_DESCRIPTIONS[type] as never)}</CardDescription>
      </CardHeader>
      <CardContent>
        {llm.isLlmLoading ? (
          <div className="flex items-center justify-center py-8">
            <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
          </div>
        ) : (
          <div className="space-y-4">
            {/* Provider Selection */}
            <div className="space-y-2">
              <Label>{t("llm_ocr.provider")}</Label>
              <Select
                value={alias}
                onValueChange={(v) => {
                  const provider = llm.llmSettings.providers.find(p => p.alias === v)
                  if (provider) { llm.saveInstrument(type, "providerId", provider.id); void llm.loadModels(v, false) }
                }}
              >
                <SelectTrigger>
                  <SelectValue placeholder={t("llm_providers.selectProvider")} />
                </SelectTrigger>
                <SelectContent>
                  {llm.llmSettings.providers.map(p => (
                    <SelectItem key={p.alias} value={p.alias}>{p.alias} ({llm.getProviderLabel(p.name)})</SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>

            {/* Model Selection */}
            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <Label>{t("llm_ocr.model")}</Label>
                <Button variant="ghost" size="sm" onClick={() => llm.loadModels(alias, true)} disabled={isLoadingModelsVal} className="h-6 px-2 text-xs">
                  {isLoadingModelsVal ? <Loader2 className="mr-1 h-3 w-3 animate-spin" /> : <RefreshCw className="mr-1 h-3 w-3" />}
                  {t("llm_providers.loadModels")}
                </Button>
              </div>
              {compatibleModels.length > 0 && !isManual ? (
                <div className="space-y-2">
                  <SearchableSelect
                    value={model}
                    onValueChange={(v) => llm.saveInstrument(type, "model", v)}
                    options={modelOptions}
                    placeholder={t("llm_providers.selectModel")}
                    searchPlaceholder={t("llm_providers.searchModels")}
                    noResultsText={t("llm_providers.noMatchingModels")}
                  />
                  <Button variant="link" size="sm" className="px-0 h-auto text-xs" onClick={() => llm.setManualModelInputs(s => new Set(s).add(type))}>
                    {t("llm_providers.enterModelManually")}
                  </Button>
                </div>
              ) : (
                <div className="space-y-2">
                  <Input value={model} onChange={(e) => llm.saveInstrument(type, "model", e.target.value)} placeholder="minicpm-v" />
                  {models.length > 0 && compatibleModels.length === 0 && (
                    <p className="text-xs text-muted-foreground">{t("llm_providers.noCompatibleModels")}</p>
                  )}
                  {models.length > 0 && isManual && (
                    <Button variant="link" size="sm" className="px-0 h-auto text-xs" onClick={() => { const s = new Set(llm.manualModelInputs); s.delete(type); llm.setManualModelInputs(s) }}>
                      {t("llm_providers.selectFromModels")}
                    </Button>
                  )}
                </div>
              )}
            </div>

            {llm.staleCatalogAliases.has(alias) && (
              <p role="status" className="text-xs text-amber-600 dark:text-amber-400">
                {t("llm_ocr.catalogStale")}
              </p>
            )}

            {!instrument && (
              <p className="text-sm text-muted-foreground text-center py-2">
                {t("llm_providers.noModelsLoaded")}
              </p>
            )}

            {llm.llmSettings.providers.length === 0 && (
              <p className="text-sm text-muted-foreground text-center py-4">
                {t("llm_providers.noProviders")}
              </p>
            )}
          </div>
        )}
      </CardContent>
    </Card>
  )
}