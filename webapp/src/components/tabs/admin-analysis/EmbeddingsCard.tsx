import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { SearchableSelect } from "@/components/ui/searchable-select"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Loader2, RefreshCw, Wand2 } from "lucide-react"
import { useTranslation } from "@/i18n"
import { filterModelsForInstrument } from "@/lib/llm-model-filter"
import { formatModelLabel } from "./constants"
import type { UseLlmInstrumentsResult } from "./hooks/useLlmInstruments"

interface EmbeddingsCardProps {
  llm: UseLlmInstrumentsResult
}

/** Embeddings LLM card: provider/model picker plus dimension probe and batch size. */
export function EmbeddingsCard({ llm }: EmbeddingsCardProps) {
  const { t } = useTranslation()
  const embeddingInstrument = llm.llmSettings.instruments.find(i => i.type === "embedding")
  const alias = embeddingInstrument?.providerAlias ?? ""
  const model = embeddingInstrument?.model ?? ""
  const models = llm.modelCache[alias] ?? []
  const compatibleModels = filterModelsForInstrument(models, "embedding")
  const modelOptions = compatibleModels.map((m) => ({ value: m.id, label: formatModelLabel(m) }))
  const isManual = llm.manualModelInputs.has("embedding")
  const isLoadingModelsVal = llm.loadingModelsAlias === alias

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2"><Wand2 className="h-5 w-5" />{t("llm_ocr.embeddingSettings")}</CardTitle>
        <CardDescription>{t("llm_ocr.embeddingSettingsDescription")}</CardDescription>
      </CardHeader>
      <CardContent>
        {llm.isLlmLoading ? (
          <div className="flex items-center justify-center py-8"><Loader2 className="h-6 w-6 animate-spin text-muted-foreground" /></div>
        ) : (
          <div className="space-y-4">
            {/* Embedding provider + model (inline, not a nested card) */}
            <div className="space-y-3 rounded-lg bg-muted p-4">
              <div className="space-y-2">
                <Label>{t("llm_ocr.provider")}</Label>
                <Select value={alias} onValueChange={v => { const p = llm.llmSettings.providers.find(pp => pp.alias === v); if (p) { llm.saveInstrument("embedding", "providerId", p.id); void llm.loadModels(v, false) } }}>
                  <SelectTrigger><SelectValue placeholder={t("llm_providers.selectProvider")} /></SelectTrigger>
                  <SelectContent>{llm.llmSettings.providers.map(p => <SelectItem key={p.alias} value={p.alias}>{p.alias} ({llm.getProviderLabel(p.name)})</SelectItem>)}</SelectContent>
                </Select>
              </div>
              <div className="space-y-2">
                <div className="flex items-center justify-between">
                  <Label>{t("llm_ocr.model")}</Label>
                  <Button variant="ghost" size="sm" onClick={() => llm.loadModels(alias, true)} disabled={isLoadingModelsVal} className="h-6 px-2 text-xs">
                    {isLoadingModelsVal ? <Loader2 className="mr-1 h-3 w-3 animate-spin" /> : <RefreshCw className="mr-1 h-3 w-3" />}{t("llm_providers.loadModels")}
                  </Button>
                </div>
                {compatibleModels.length > 0 && !isManual ? (
                  <div className="space-y-2">
                    <SearchableSelect
                      value={model}
                      onValueChange={v => llm.saveInstrument("embedding", "model", v)}
                      options={modelOptions}
                      placeholder={t("llm_providers.selectModel")}
                      searchPlaceholder={t("llm_providers.searchModels")}
                      noResultsText={t("llm_providers.noMatchingModels")}
                    />
                    <Button variant="link" size="sm" className="px-0 h-auto text-xs" onClick={() => llm.setManualModelInputs(s => new Set(s).add("embedding"))}>{t("llm_providers.enterModelManually")}</Button>
                  </div>
                ) : (
                  <div className="space-y-2">
                    <Input value={model} onChange={e => llm.saveInstrument("embedding", "model", e.target.value)} placeholder="qwen3-embedding:4b" />
                    {models.length > 0 && compatibleModels.length === 0 && (
                      <p className="text-xs text-muted-foreground">{t("llm_providers.noCompatibleModels")}</p>
                    )}
                    {models.length > 0 && isManual && <Button variant="link" size="sm" className="px-0 h-auto text-xs" onClick={() => { const s = new Set(llm.manualModelInputs); s.delete("embedding"); llm.setManualModelInputs(s) }}>{t("llm_providers.selectFromModels")}</Button>}
                  </div>
                )}
              </div>
              {llm.staleCatalogAliases.has(alias) && (
                <p role="status" className="text-xs text-amber-600 dark:text-amber-400">{t("llm_ocr.catalogStale")}</p>
              )}
            </div>
            {/* Embedding Dimension */}
            <div className="space-y-2">
              <Label>{t("llm_ocr.embeddingDimension")}</Label>
              <div className="flex items-center gap-2">
                {llm.isEmbeddingProbing ? <><Loader2 className="h-4 w-4 animate-spin text-muted-foreground" /><span className="text-sm text-muted-foreground">{t("llm_ocr.embeddingDimensionProbing")}</span></> :
                 llm.embeddingProbeError ? <span className="text-sm text-destructive">{llm.embeddingProbeError}</span> :
                 llm.embeddingDimension ? <span className="text-sm font-medium">{t("llm_ocr.embeddingDimensionDetected", { dimension: llm.embeddingDimension })}</span> :
                 <span className="text-sm text-muted-foreground">{t("llm_ocr.embeddingDimensionUnknown")}</span>}
              </div>
              <p className="text-xs text-muted-foreground">{t("llm_ocr.embeddingDimensionDescription")}</p>
            </div>
            {/* Embedding Batch Size */}
            <div className="space-y-2">
              <Label htmlFor="embedding-batch-size">{t("llm_ocr.embeddingBatchSize")}</Label>
              <Input id="embedding-batch-size" type="number" min={1} max={500} value={llm.embeddingBatchSize}
                onChange={e => { const n = parseInt(e.target.value, 10); if (!isNaN(n) && n >= 1) llm.setEmbeddingBatchSize(n); else if (e.target.value === "") llm.setEmbeddingBatchSize(0) }}
                className="w-32" />
              <p className="text-xs text-muted-foreground">{t("llm_ocr.embeddingBatchSizeDescription")}</p>
            </div>
            {llm.llmSettings.providers.length === 0 && <p className="text-sm text-muted-foreground text-center py-4">{t("llm_providers.noProviders")}</p>}
          </div>
        )}
      </CardContent>
    </Card>
  )
}