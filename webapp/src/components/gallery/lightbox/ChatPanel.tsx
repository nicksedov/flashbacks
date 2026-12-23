import { useState, useRef, useEffect, useCallback } from "react"
import { useTranslation } from "@/i18n"
import { Button } from "@/components/ui/button"
import { LightboxInfoReadout } from "./lightboxChrome"
import { SuggestionChip } from "@/components/ui/suggestion-chip"
import {
  Send,
  Square,
  Sparkles,
  ChevronDown,
  ChevronRight,
  ChevronUp,
  Loader2,
  AlertCircle,
  Plus,
  Trash2,
  Image,
  Search,
  FileText,
  ScanText,
  Calendar,
  History,
  Wand2,
} from "lucide-react"
import type { ChatMessage, ChatToolCallInfo, Conversation } from "@/types"
import type { TranslationKey } from "@/i18n"
import { OcrMarkdownRenderer } from "./OcrMarkdownRenderer"
import { LazyThumbnail } from "../LazyThumbnail"
import { formatRelativeTime } from "@/lib/format"

interface ChatPanelProps {
  messages: ChatMessage[]
  isStreaming: boolean
  error: string | null
  hasConversation: boolean
  imagePath: string | null
  tokenCount: number
  maxTokens: number
  isTokenLimitReached: boolean
  conversations: Conversation[]
  activeConversationId?: number
  onSendMessage: (content: string) => void
  onAbortStream: () => void
  onNewConversation: () => void
  onDeleteConversation: () => void
  onLoadConversation: (id: number) => void
  className?: string
  // DeepSeek-specific extended usage info
  promptTokens?: number
  completionTokens?: number
  promptCacheHitTokens?: number
  promptCacheMissTokens?: number
  reasoningTokens?: number
  /** A chat search-result image is displayed in the lightbox stage. */
  isPreviewing?: boolean
  /** Open a search-result image in the lightbox stage. */
  onPreviewImage?: (path: string) => void
  /** Restore the conversation's original image. The return control lives on
   *  the image stage; this prop is unused while the control is rendered there. */
  onReturnToOriginal?: () => void
}

interface Suggestion {
  icon: React.ReactNode
  labelKey: TranslationKey
  messageKey: TranslationKey
}

// Display names for every tool the agent can invoke. Names must mirror the
// registrations in backend/core/internal/infrastructure/mcpserver (tools_*.go)
// and the EXIF agent tool list; a missing entry falls back to the raw name.
const TOOL_NAME_KEYS: Record<string, TranslationKey> = {
  describe_image: "chat.tool_describe_image",
  recognize_text: "chat.tool_recognize_text",
  generate_tags: "chat.tool_generate_tags",
  ask_about_image: "chat.tool_ask_about_image",
  enhance_image_quality: "chat.tool_enhance_image_quality",
  resize_image: "chat.tool_resize_image",
  semantic_search: "chat.tool_semantic_search",
  search_by_date: "chat.tool_search_by_date",
  search_by_location: "chat.tool_search_by_location",
  search_by_path: "chat.tool_search_by_path",
  get_cached_metadata: "chat.tool_get_cached_metadata",
  read_exif: "chat.tool_read_exif",
  read_gps: "chat.tool_read_gps",
  read_all_metadata: "chat.tool_read_all_metadata",
  write_gps: "chat.tool_write_gps",
  write_exif_field: "chat.tool_write_exif_field",
  strip_exif: "chat.tool_strip_exif",
  copy_exif: "chat.tool_copy_exif",
  compare_exif: "chat.tool_compare_exif",
  validate_exif: "chat.tool_validate_exif",
}

function ToolCallItem({ toolCall, isStreaming }: { toolCall: ChatToolCallInfo; isStreaming: boolean }) {
  const { t } = useTranslation()
  const [expanded, setExpanded] = useState(false)
  const isRunning = isStreaming && !toolCall.result

  const translationKey = TOOL_NAME_KEYS[toolCall.name]
  const toolDisplayName = translationKey
    ? t(translationKey)
    : toolCall.name.replace(/_/g, " ").replace(/\b\w/g, (c) => c.toUpperCase())

  return (
    <div className="w-full border border-border/50 rounded-md text-xs overflow-hidden">
      <button
        type="button"
        className="flex items-center gap-1.5 w-full px-2 py-1.5 hover:bg-muted/50 transition-colors text-left"
        onClick={() => setExpanded(!expanded)}
      >
        {isRunning ? (
          <Loader2 className="h-3 w-3 animate-spin text-muted-foreground shrink-0" />
        ) : (
          <Sparkles className="h-3 w-3 text-primary shrink-0" />
        )}
        <span className="font-medium truncate">{toolDisplayName}</span>
        <span className="ml-auto shrink-0">
          {expanded ? (
            <ChevronDown className="h-3 w-3" />
          ) : (
            <ChevronRight className="h-3 w-3" />
          )}
        </span>
      </button>
      {expanded && toolCall.result && (
        <div className="border-t border-border/50 px-2 py-1.5 max-h-40 overflow-y-auto bg-muted/30">
          <pre className="whitespace-pre-wrap text-xs font-mono text-muted-foreground">
            {toolCall.result.length > 4000
              ? toolCall.result.slice(0, 4000) + "..."
              : toolCall.result}
          </pre>
        </div>
      )}
    </div>
  )
}

function MessageBubble({
  message,
  isStreaming,
  imagePaths,
  onPreviewImage,
}: {
  message: ChatMessage
  isStreaming: boolean
  imagePaths: string[]
  onPreviewImage?: (path: string) => void
}) {
  const { t } = useTranslation()
  const isUser = message.role === "user"
  const isAssistant = message.role === "assistant"

  if (!isUser && !isAssistant) return null

  // A tool call row is renderable once its result has arrived; entries
  // without one carry nothing the user can see or act on.
  const visibleToolCalls = (message.toolCalls ?? []).filter((tc) => tc.result)
  const hasContent = !!message.content
  // The live streaming placeholder keeps its bubble (and thinking
  // indicator) while empty; a reloaded empty assistant message renders
  // nothing instead of an empty bubble.
  const isStreamingPlaceholder = isAssistant && isStreaming

  if (!isUser && !hasContent && visibleToolCalls.length === 0 && !isStreamingPlaceholder) {
    return null
  }

  return (
    <div className={`flex ${isUser ? "justify-end" : "justify-start"} mb-3`}>
      <div
        className={`max-w-[85%] rounded-lg px-3 py-2 ${
          isUser
            ? "bg-primary text-primary-foreground"
            : "bg-muted text-foreground"
        }`}
      >
        {/* Tool calls */}
        {visibleToolCalls.length > 0 && (
          <div className="space-y-1 mb-2">
            {visibleToolCalls.map((tc, i) => (
              <ToolCallItem key={i} toolCall={tc} isStreaming={isStreaming} />
            ))}
          </div>
        )}

        {/* Message content */}
        {message.content && (
          <div className="text-sm">
            {isAssistant ? (
              <OcrMarkdownRenderer content={message.content} />
            ) : (
              <p className="whitespace-pre-wrap">{message.content}</p>
            )}
          </div>
        )}

        {/* Image thumbnails inline with the response */}
        {imagePaths.length > 0 && <ImageThumbnails paths={imagePaths} onPreviewImage={onPreviewImage} />}

        {/* Streaming indicator for empty assistant message */}
        {isAssistant && !message.content && isStreaming && (
          <div className="flex items-center gap-1.5 text-muted-foreground text-sm">
            <Loader2 className="h-3.5 w-3.5 animate-spin" />
            <span className="italic text-xs">{t("chat.thinking")}</span>
          </div>
        )}
      </div>
    </div>
  )
}

// Extract image paths from tool call results (search tools return paths)
function extractImagePaths(message: ChatMessage): string[] {
  if (!message.toolCalls) return []
  const paths: string[] = []
  for (const tc of message.toolCalls) {
    if ((tc.name.startsWith("search_") || tc.name === "semantic_search") && tc.result) {
      try {
        const parsed = JSON.parse(tc.result)
        if (Array.isArray(parsed)) {
          for (const item of parsed) {
            if (item.path) paths.push(item.path)
          }
        } else if (parsed.images && Array.isArray(parsed.images)) {
          for (const item of parsed.images) {
            if (item.path) paths.push(item.path)
          }
        }
      } catch {
        // Not JSON, skip
      }
    }
  }
  return paths
}

function ThumbnailItem({ path, onResolution }: { path: string; onResolution?: (path: string, ok: boolean) => void }) {
  return (
    <LazyThumbnail
      path={path}
      fileName={path.split("/").pop() || path}
      loadingIcon="spinner"
      onResolution={onResolution}
    />
  )
}

function ImageThumbnails({ paths, onPreviewImage }: { paths: string[]; onPreviewImage?: (path: string) => void }) {
  const { t } = useTranslation()
  const [expanded, setExpanded] = useState(false)
  // Result files whose thumbnail cannot be resolved at all (deleted file
  // without a cached thumbnail) are dropped instead of rendered as empty
  // tiles. Unresolved-until-loaded files stay visible.
  const [failedPaths, setFailedPaths] = useState<ReadonlySet<string>>(new Set())
  const handleResolution = useCallback((path: string, ok: boolean) => {
    if (ok) return
    setFailedPaths((prev) => {
      if (prev.has(path)) return prev
      const next = new Set(prev)
      next.add(path)
      return next
    })
  }, [])

  const resolvablePaths = paths.filter((path) => !failedPaths.has(path))
  if (resolvablePaths.length === 0) return null
  const display = expanded ? resolvablePaths : resolvablePaths.slice(0, 8)

  return (
    <div className="flex flex-wrap gap-1.5 mt-2">
      {display.map((path, i) => {
        const fileName = path.split("/").pop() || path
        if (!onPreviewImage) {
          return (
            <div
              key={i}
              className="w-14 h-14 rounded overflow-hidden border border-border/50 bg-muted/30 shrink-0"
            >
              <ThumbnailItem path={path} onResolution={handleResolution} />
            </div>
          )
        }
        return (
          <Button
            key={i}
            type="button"
            variant="ghost"
            size="icon"
            data-slot="chat-result-thumbnail"
            title={fileName}
            aria-label={fileName}
            className="p-0 w-14 h-14 rounded overflow-hidden border border-border/50 bg-muted/30 shrink-0"
            onClick={() => onPreviewImage(path)}
          >
            <ThumbnailItem path={path} onResolution={handleResolution} />
          </Button>
        )
      })}
      {resolvablePaths.length > 8 && (
        <Button
          type="button"
          variant="ghost"
          size="icon"
          data-slot="chat-result-more"
          aria-label={t(
            expanded
              ? "chat.show_less_results"
              : "chat.show_more_results",
            { count: resolvablePaths.length - 8 },
          )}
          className={`w-14 h-14 rounded border border-border/50 bg-muted/30 text-muted-foreground shrink-0 flex-col gap-0.5 ${
            expanded ? "" : "text-xs"
          }`}
          onClick={() => setExpanded((prev) => !prev)}
        >
          {expanded ? (
            <ChevronUp className="h-4 w-4" />
          ) : (
            <span>+{resolvablePaths.length - 8}</span>
          )}
        </Button>
      )}
    </div>
  )
}

function formatNumber(n: number): string {
  return n.toLocaleString()
}

// Doughnut chart for token usage
function TokenDoughnut({ percent, size = 22 }: { percent: number; size?: number }) {
  const stroke = 3
  const radius = (size - stroke) / 2
  const circumference = 2 * Math.PI * radius
  const clamped = Math.min(Math.max(percent, 0), 100)
  const offset = circumference - (clamped / 100) * circumference
  const color = percent > 90 ? "#ef4444" : percent > 70 ? "#eab308" : "#22c55e"

  return (
    <svg
      width={size}
      height={size}
      viewBox={`0 0 ${size} ${size}`}
      className="shrink-0 -rotate-90"
    >
      <circle
        cx={size / 2}
        cy={size / 2}
        r={radius}
        fill="none"
        stroke="currentColor"
        className="text-muted"
        strokeWidth={stroke}
      />
      <circle
        cx={size / 2}
        cy={size / 2}
        r={radius}
        fill="none"
        stroke={color}
        strokeWidth={stroke}
        strokeDasharray={circumference}
        strokeDashoffset={offset}
        strokeLinecap="round"
        className="transition-all duration-300"
      />
    </svg>
  )
}

export function ChatPanel({
  messages,
  isStreaming,
  error,
  hasConversation,
  imagePath,
  tokenCount,
  maxTokens,
  isTokenLimitReached,
  conversations,
  activeConversationId,
  onSendMessage,
  onAbortStream,
  onNewConversation,
  onDeleteConversation,
  onLoadConversation,
  className,
  promptCacheHitTokens,
  promptCacheMissTokens,
  reasoningTokens,
  isPreviewing = false,
  onPreviewImage,
}: ChatPanelProps) {
  const { t } = useTranslation()
  const [input, setInput] = useState("")
  const [showHistory, setShowHistory] = useState(false)
  const messagesEndRef = useRef<HTMLDivElement>(null)
  const messagesContainerRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLTextAreaElement>(null)
  const historyRef = useRef<HTMLDivElement>(null)

  const suggestions: Suggestion[] = [
    {
      icon: <FileText className="h-3.5 w-3.5" />,
      labelKey: "chat.suggest_describe",
      messageKey: "chat.suggest_describe_msg",
    },
    {
      icon: <ScanText className="h-3.5 w-3.5" />,
      labelKey: "chat.suggest_text",
      messageKey: "chat.suggest_text_msg",
    },
    {
      icon: <Search className="h-3.5 w-3.5" />,
      labelKey: "chat.suggest_similar",
      messageKey: "chat.suggest_similar_msg",
    },
    {
      icon: <Calendar className="h-3.5 w-3.5" />,
      labelKey: "chat.suggest_date",
      messageKey: "chat.suggest_date_msg",
    },
    {
      icon: <Wand2 className="h-3.5 w-3.5" />,
      labelKey: "chat.suggest_enhance",
      messageKey: "chat.suggest_enhance_msg",
    },
  ]

  // Close history dropdown on outside click
  useEffect(() => {
    if (!showHistory) return
    const handler = (e: MouseEvent) => {
      if (historyRef.current && !historyRef.current.contains(e.target as Node)) {
        setShowHistory(false)
      }
    }
    document.addEventListener("mousedown", handler)
    return () => document.removeEventListener("mousedown", handler)
  }, [showHistory])

  // Auto-scroll to bottom when new messages arrive
  useEffect(() => {
    if (messagesEndRef.current) {
      messagesEndRef.current.scrollIntoView({ behavior: "smooth" })
    }
  }, [messages, isStreaming])

  // Focus input when conversation starts
  useEffect(() => {
    if (hasConversation && inputRef.current) {
      inputRef.current.focus()
    }
  }, [hasConversation])

  const handleSend = useCallback(() => {
    const trimmed = input.trim()
    if (!trimmed || isStreaming || isTokenLimitReached || isPreviewing) return
    onSendMessage(trimmed)
    setInput("")
  }, [input, isStreaming, isTokenLimitReached, isPreviewing, onSendMessage])

  const handleKeyDown = useCallback(
    (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
      if (e.key === "Enter" && !e.shiftKey) {
        e.preventDefault()
        handleSend()
      }
    },
    [handleSend],
  )

  const handleSuggestionClick = useCallback(
    (suggestion: Suggestion) => {
      if (isStreaming || isTokenLimitReached || isPreviewing) return
      onSendMessage(t(suggestion.messageKey))
    },
    [isStreaming, isTokenLimitReached, isPreviewing, onSendMessage, t],
  )

  // The return control is a floating button over the image stage, rendered by
  // the lightbox. When it is activated the chat panel regains focus in the
  // message list so focus is not dropped to <body> when the control unmounts.
  const wasPreviewingRef = useRef(false)
  useEffect(() => {
    if (wasPreviewingRef.current && !isPreviewing) {
      messagesContainerRef.current?.focus()
    }
    wasPreviewingRef.current = isPreviewing
  }, [isPreviewing])

  // Auto-resize textarea
  const handleInputChange = useCallback((e: React.ChangeEvent<HTMLTextAreaElement>) => {
    setInput(e.target.value)
    const el = e.target
    el.style.height = "auto"
    el.style.height = Math.min(el.scrollHeight, 120) + "px"
  }, [])

  const tokenPercent = maxTokens > 0 ? (tokenCount / maxTokens) * 100 : 0

  const handleHistorySelect = useCallback((id: number) => {
    setShowHistory(false)
    onLoadConversation(id)
  }, [onLoadConversation])

  return (
    <div className={className ?? "w-full md:w-[400px] lg:w-[450px] md:min-w-[350px] border-l bg-card h-full shrink-0 flex flex-col"}>
      {/* Header */}
      <div className="px-4 py-3 shrink-0">
        <div className="flex items-center gap-2">
          {hasConversation && maxTokens > 0 ? (
            <div className="flex items-center gap-1.5 flex-1 min-w-0">
              <TokenDoughnut percent={tokenPercent} />
              <LightboxInfoReadout
                text={`${formatNumber(tokenCount)} / ${formatNumber(maxTokens)}`}
                className="text-xs text-muted-foreground tabular-nums whitespace-nowrap"
              />
              {/* DeepSeek cache hit indicator */}
              {(promptCacheHitTokens ?? 0) > 0 && (
                <span
                  className="text-[10px] text-green-600 dark:text-green-400 tabular-nums shrink-0"
                  title={`Cache hit: ${formatNumber(promptCacheHitTokens ?? 0)}\nCache miss: ${formatNumber(promptCacheMissTokens ?? 0)}`}
                >
                  ⚡{((promptCacheHitTokens ?? 0) / ((promptCacheHitTokens ?? 0) + (promptCacheMissTokens ?? 1)) * 100).toFixed(0)}%
                </span>
              )}
              {/* DeepSeek reasoning tokens indicator */}
              {(reasoningTokens ?? 0) > 0 && (
                <span
                  className="text-[10px] text-violet-600 dark:text-violet-400 tabular-nums shrink-0"
                  title={`Reasoning tokens: ${formatNumber(reasoningTokens ?? 0)}`}
                >
                  🧠{formatNumber(reasoningTokens ?? 0)}
                </span>
              )}
            </div>
          ) : (
            <span className="text-sm font-semibold flex-1 min-w-0">{t("chat.title")}</span>
          )}
          {hasConversation && (
            <div className="flex gap-1 shrink-0">
              <div className="relative" ref={historyRef}>
                <Button
                  variant="ghost"
                  size="sm"
                  className="h-7 w-7 p-0"
                  onClick={() => setShowHistory(!showHistory)}
                  title={t("chat.history")}
                >
                  <History className="h-3.5 w-3.5" />
                </Button>
                {showHistory && (
                  <div className="absolute right-0 top-full mt-1 z-50 w-64 max-h-60 overflow-y-auto rounded-md border bg-popover text-popover-foreground shadow-lg" style={{ backgroundColor: 'var(--color-popover)', color: 'var(--color-popover-foreground)' }}>
                    {conversations.length === 0 ? (
                      <div className="px-3 py-4 text-xs text-muted-foreground text-center">
                        {t("chat.history_empty")}
                      </div>
                    ) : (
                      conversations.map(c => (
                        <button
                          key={c.id}
                          type="button"
                          className={`w-full text-left px-3 py-2 text-xs hover:bg-muted/50 transition-colors border-b border-border/30 last:border-0 ${
                            c.id === activeConversationId ? "bg-primary/10" : ""
                          }`}
                          onClick={() => handleHistorySelect(c.id)}
                        >
                          <div className="font-medium truncate">
                            {c.summary || c.title}
                          </div>
                          <div className="text-muted-foreground mt-0.5">
                            {formatRelativeTime(c.updatedAt)}
                          </div>
                        </button>
                      ))
                    )}
                  </div>
                )}
              </div>
              <Button
                variant="ghost"
                size="sm"
                className="h-7 w-7 p-0"
                onClick={onNewConversation}
                title={t("chat.new_conversation")}
              >
                <Plus className="h-3.5 w-3.5" />
              </Button>
              <Button
                variant="ghost"
                size="sm"
                className="h-7 w-7 p-0 text-destructive hover:text-destructive"
                onClick={onDeleteConversation}
                title={t("common.delete")}
              >
                <Trash2 className="h-3.5 w-3.5" />
              </Button>
            </div>
          )}
        </div>
      </div>

      {/* Token exhaustion banner */}
      {hasConversation && isTokenLimitReached && (
        <div className="flex items-start gap-2 px-4 py-2 bg-destructive/10 text-destructive text-xs shrink-0">
          <AlertCircle className="h-3.5 w-3.5 shrink-0 mt-0.5" />
          <span className="flex-1">{t("chat.tokens_exhausted")}</span>
        </div>
      )}

      {/* The preview hint and the return control are rendered together as a
          single floating panel over the image stage (see UnifiedLightbox). */}

      {/* Messages area */}
      <div
        ref={messagesContainerRef}
        tabIndex={-1}
        className="flex-1 min-h-0 overflow-y-auto px-4 py-3"
      >
        {!hasConversation && (
          <div className="flex flex-col items-center justify-center h-full text-center text-muted-foreground">
            <Image className="h-10 w-10 mb-3 opacity-50" />
            <p className="text-sm font-medium mb-1">{t("chat.welcome_title")}</p>
            <p className="text-xs">{t("chat.welcome_description")}</p>
          </div>
        )}

        {hasConversation && messages.length === 0 && !isStreaming && (
          <div className="flex flex-col items-center justify-center h-full text-center text-muted-foreground">
            <Sparkles className="h-8 w-8 mb-3 opacity-50" />
            <p className="text-sm">{t("chat.start_hint")}</p>
          </div>
        )}

        {messages.map((msg, idx) => {
          const imagePaths = extractImagePaths(msg)
          return (
            <MessageBubble
              key={msg.id || idx}
              message={msg}
              isStreaming={isStreaming && idx === messages.length - 1}
              imagePaths={imagePaths}
              onPreviewImage={onPreviewImage}
            />
          )
        })}

        {/* Typing indicator */}
        {isStreaming && messages.length > 0 && (
          <div className="flex items-center gap-1 text-muted-foreground text-xs ml-1">
            <span className="animate-pulse">●</span>
            <span className="animate-pulse" style={{ animationDelay: "0.2s" }}>●</span>
            <span className="animate-pulse" style={{ animationDelay: "0.4s" }}>●</span>
          </div>
        )}

        <div ref={messagesEndRef} />
      </div>

      {/* Suggestions — shown whenever user input is expected */}
      {hasConversation && !isStreaming && imagePath && (
        <div className="px-4 pb-2 flex flex-wrap gap-1.5 shrink-0">
          {suggestions.map((s, i) => (
            <SuggestionChip
              key={i}
              icon={s.icon}
              label={t(s.labelKey)}
              onClick={() => handleSuggestionClick(s)}
            />
          ))}
        </div>
      )}

      {/* Error */}
      {error && (
        <div className="flex items-start gap-2 px-4 py-2 bg-destructive/10 text-destructive text-xs shrink-0">
          <AlertCircle className="h-3.5 w-3.5 shrink-0 mt-0.5" />
          <span className="flex-1">{error}</span>
        </div>
      )}

      {/* Input area */}
      <div className="border-t px-4 py-3 shrink-0">
        {!hasConversation ? (
          <Button
            className="w-full"
            onClick={onNewConversation}
            disabled={!imagePath}
          >
            <Sparkles className="h-4 w-4 mr-2" />
            {t("chat.start_button")}
          </Button>
        ) : (
          <div className="flex items-end gap-2">
            <textarea
              ref={inputRef}
              value={input}
              onChange={handleInputChange}
              onKeyDown={handleKeyDown}
              placeholder={t("chat.placeholder")}
              rows={1}
              className="flex-1 resize-none rounded-md border border-input bg-background px-3 py-2 text-sm ring-offset-background placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-50"
              disabled={isStreaming || isTokenLimitReached || isPreviewing}
              style={{ maxHeight: 120 }}
            />
            {isStreaming ? (
              <Button
                size="sm"
                variant="destructive"
                className="shrink-0 h-9 w-9 p-0"
                onClick={onAbortStream}
                disabled={isPreviewing}
              >
                <Square className="h-3.5 w-3.5" />
              </Button>
            ) : (
              <Button
                size="sm"
                className="shrink-0 h-9 w-9 p-0"
                onClick={handleSend}
                disabled={!input.trim() || isTokenLimitReached || isPreviewing}
              >
                <Send className="h-3.5 w-3.5" />
              </Button>
            )}
          </div>
        )}
      </div>
    </div>
  )
}
