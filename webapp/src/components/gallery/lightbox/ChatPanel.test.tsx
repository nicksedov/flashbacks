import { describe, it, expect, vi, beforeEach, afterEach } from "vitest"
import { render, screen, fireEvent, waitFor } from "@testing-library/react"
import { ChatPanel } from "./ChatPanel"
import { fetchThumbnail } from "@/api/endpoints"
import type { ChatMessage } from "@/types"

vi.mock("@/i18n", () => ({
  useTranslation: () => ({ t: (key: string) => key, language: "en" }),
}))

vi.mock("@/api/endpoints", () => ({
  fetchThumbnail: vi.fn(),
}))

const mockedFetchThumbnail = vi.mocked(fetchThumbnail)

const searchMessage: ChatMessage = {
  id: 1,
  role: "assistant",
  content: "Found some similar images",
  toolCalls: [
    {
      name: "semantic_search",
      arguments: "{}",
      result: JSON.stringify([
        { path: "result1.jpg", score: 0.9 },
        { path: "result2.jpg", score: 0.8 },
      ]),
      imagePaths: ["result1.jpg", "result2.jpg"],
    },
  ],
  createdAt: "2024-01-01T00:00:00Z",
}

const manyResults: ChatMessage = {
  id: 2,
  role: "assistant",
  content: "Found a lot of similar images",
  toolCalls: [
    {
      name: "semantic_search",
      arguments: "{}",
      result: JSON.stringify(
        Array.from({ length: 11 }, (_, i) => ({ path: `result${i + 1}.jpg`, score: 0.9 - i / 100 })),
      ),
      imagePaths: Array.from({ length: 11 }, (_, i) => `result${i + 1}.jpg`),
    },
  ],
  createdAt: "2024-01-01T00:00:00Z",
}

const renderChatPanel = (props: Partial<React.ComponentProps<typeof ChatPanel>> = {}) =>
  render(
    <ChatPanel
      messages={[manyResults]}
      isStreaming={false}
      error={null}
      hasConversation={true}
      imagePath="original.jpg"
      tokenCount={0}
      maxTokens={100}
      isTokenLimitReached={false}
      conversations={[]}
      onSendMessage={vi.fn()}
      onAbortStream={vi.fn()}
      onNewConversation={vi.fn()}
      onDeleteConversation={vi.fn()}
      onLoadConversation={vi.fn()}
      {...props}
    />,
  )

describe("ChatPanel", () => {
  beforeEach(() => {
    // jsdom does not implement scrollIntoView, which ChatPanel calls on mount.
    Element.prototype.scrollIntoView = vi.fn()
    mockedFetchThumbnail.mockReset()
    mockedFetchThumbnail.mockResolvedValue({ thumbnail: "data:image/jpeg;base64,abc" })
  })

  afterEach(() => {
    vi.clearAllMocks()
  })

  it("activating a result thumbnail calls onPreviewImage with its path", () => {
    const onPreviewImage = vi.fn()
    const { container } = render(
      <ChatPanel
        messages={[searchMessage]}
        isStreaming={false}
        error={null}
        hasConversation={true}
        imagePath="original.jpg"
        tokenCount={0}
        maxTokens={100}
        isTokenLimitReached={false}
        conversations={[]}
        onSendMessage={vi.fn()}
        onAbortStream={vi.fn()}
        onNewConversation={vi.fn()}
        onDeleteConversation={vi.fn()}
        onLoadConversation={vi.fn()}
        onPreviewImage={onPreviewImage}
      />
    )

    const thumbnails = container.querySelectorAll('[data-slot="chat-result-thumbnail"]')
    expect(thumbnails).toHaveLength(2)

    fireEvent.click(thumbnails[0])
    expect(onPreviewImage).toHaveBeenCalledWith("result1.jpg")

    fireEvent.click(thumbnails[1])
    expect(onPreviewImage).toHaveBeenCalledWith("result2.jpg")
  })
})

describe("ChatPanel reloaded history rendering", () => {
  beforeEach(() => {
    Element.prototype.scrollIntoView = vi.fn()
    mockedFetchThumbnail.mockReset()
    mockedFetchThumbnail.mockResolvedValue({ thumbnail: "data:image/jpeg;base64,abc" })
  })

  afterEach(() => {
    vi.clearAllMocks()
  })

  const renderPanel = (messages: ChatMessage[]) =>
    render(
      <ChatPanel
        messages={messages}
        isStreaming={false}
        error={null}
        hasConversation={true}
        imagePath="original.jpg"
        tokenCount={0}
        maxTokens={100}
        isTokenLimitReached={false}
        conversations={[]}
        onSendMessage={vi.fn()}
        onAbortStream={vi.fn()}
        onNewConversation={vi.fn()}
        onDeleteConversation={vi.fn()}
        onLoadConversation={vi.fn()}
        onPreviewImage={vi.fn()}
      />,
    )

  it("renders tool summaries and thumbnails for a merged history message", async () => {
    const { container } = renderPanel([searchMessage])

    // The tool summary is rendered (has a result), and both result
    // thumbnails are present with their preview controls.
    expect(container.textContent).toContain("chat.tool_semantic_search")
    await waitFor(() => {
      expect(container.querySelectorAll('[data-slot="chat-result-thumbnail"]')).toHaveLength(2)
    })
  })

  it("does not render a bubble for an empty assistant message without tool results", () => {
    const emptyAssistant: ChatMessage = {
      id: 10,
      role: "assistant",
      content: "",
      toolCalls: [{ name: "semantic_search", arguments: "{}", result: "" }],
      createdAt: "2024-01-01T00:00:00Z",
    }
    const { container } = renderPanel([
      { id: 11, role: "user", content: "hello", createdAt: "2024-01-01T00:00:00Z" },
      emptyAssistant,
    ])

    // Only the user bubble is rendered; the empty assistant message is skipped.
    const bubbles = container.querySelectorAll(".rounded-lg.px-3.py-2")
    expect(bubbles).toHaveLength(1)
    expect(container.textContent).toContain("hello")
    expect(container.textContent).not.toContain("chat.tool_semantic_search")
  })

  it("drops thumbnails whose file no longer resolves to a thumbnail", async () => {
    const message: ChatMessage = {
      id: 12,
      role: "assistant",
      content: "Results",
      toolCalls: [
        {
          name: "semantic_search",
          arguments: "{}",
          result: JSON.stringify([
            { path: "exists.jpg", score: 0.9 },
            { path: "deleted.jpg", score: 0.8 },
          ]),
          imagePaths: ["exists.jpg", "deleted.jpg"],
        },
      ],
      createdAt: "2024-01-01T00:00:00Z",
    }
    mockedFetchThumbnail.mockImplementation((path: string) =>
      path === "deleted.jpg"
        ? Promise.reject(new Error("not found"))
        : Promise.resolve({ thumbnail: "data:image/jpeg;base64,abc" }),
    )

    const { container } = renderPanel([message])

    await waitFor(() => {
      const thumbnails = container.querySelectorAll('[data-slot="chat-result-thumbnail"]')
      expect(thumbnails).toHaveLength(1)
    })
    expect(container.querySelector('[data-slot="chat-result-thumbnail"]')?.getAttribute("title")).toBe("exists.jpg")
  })

  it("renders no thumbnail row for a tool result without structured imagePaths", async () => {
    const noPaths: ChatMessage = {
      id: 14,
      role: "assistant",
      content: "Results",
      toolCalls: [
        {
          name: "semantic_search",
          arguments: "{}",
          result: JSON.stringify([{ path: "orphan.jpg", score: 0.9 }]),
        },
      ],
      createdAt: "2024-01-01T00:00:00Z",
    }
    const { container } = renderPanel([noPaths])
    await new Promise((resolve) => setTimeout(resolve, 50))
    expect(container.querySelectorAll('[data-slot="chat-result-thumbnail"]')).toHaveLength(0)
  })

  it("renders a localized name for every registered tool call", () => {
    // Mirrors the tool names registered by the backend agent (core MCP
    // tools_image/tools_search + EXIF agent). Every entry must resolve to a
    // translation key, never the raw snake_case name.
    const toolNames = [
      "describe_image",
      "recognize_text",
      "generate_tags",
      "ask_about_image",
      "enhance_image_quality",
      "resize_image",
      "semantic_search",
      "search_by_date",
      "search_by_location",
      "search_by_path",
      "get_cached_metadata",
      "read_exif",
      "read_gps",
      "read_all_metadata",
      "write_gps",
      "write_exif_field",
      "strip_exif",
      "copy_exif",
      "compare_exif",
      "validate_exif",
    ]
    const { container } = renderPanel([
      {
        id: 13,
        role: "assistant",
        content: "Done",
        toolCalls: toolNames.map((name) => ({ name, arguments: "{}", result: "ok" })),
        createdAt: "2024-01-01T00:00:00Z",
      },
    ])

    for (const name of toolNames) {
      expect(container.textContent).toContain(`chat.tool_${name}`)
    }
  })
})

describe("ChatPanel preview return control", () => {
  const baseProps = {
    messages: [searchMessage],
    isStreaming: false,
    error: null,
    hasConversation: true,
    imagePath: "original.jpg",
    tokenCount: 0,
    maxTokens: 100,
    isTokenLimitReached: false,
    conversations: [],
    onSendMessage: vi.fn(),
    onAbortStream: vi.fn(),
    onNewConversation: vi.fn(),
    onDeleteConversation: vi.fn(),
    onLoadConversation: vi.fn(),
  }

  beforeEach(() => {
    Element.prototype.scrollIntoView = vi.fn()
  })

  it("shows no return control in the panel while the original image is displayed", () => {
    render(
      <ChatPanel
        {...baseProps}
        isPreviewing={false}
        onPreviewImage={vi.fn()}
        onReturnToOriginal={vi.fn()}
      />
    )

    // The return control is a floating button over the image stage, not part
    // of the chat panel.
    expect(document.querySelector('[data-slot="chat-return-original"]')).toBeNull()
  })

  it("moves focus into the message list when the preview ends", () => {
    const { rerender } = render(
      <ChatPanel
        {...baseProps}
        isPreviewing={true}
        onPreviewImage={vi.fn()}
        onReturnToOriginal={vi.fn()}
      />
    )

    // While previewing the message list is not focused.
    // Once the preview ends (the floating return control was activated), the
    // panel regains focus in the message list so focus is not dropped to body.
    rerender(
      <ChatPanel
        {...baseProps}
        isPreviewing={false}
        onPreviewImage={vi.fn()}
        onReturnToOriginal={vi.fn()}
      />
    )

    const focused = document.activeElement
    expect(focused).not.toBeNull()
    expect((focused as HTMLElement).getAttribute("tabindex")).toBe("-1")
  })

  it("disables the composer and suggestion chips while a result is previewed", () => {
    const onSendMessage = vi.fn()
    render(
      <ChatPanel
        {...baseProps}
        onSendMessage={onSendMessage}
        isPreviewing={true}
        onPreviewImage={vi.fn()}
        onReturnToOriginal={vi.fn()}
      />
    )

    const textarea = screen.getByPlaceholderText("chat.placeholder") as HTMLTextAreaElement
    expect(textarea.disabled).toBe(true)

    // The send button is disabled while previewing.
    const send = screen
      .getAllByRole("button")
      .find((b) => b.querySelector("svg.lucide-send")) as HTMLButtonElement
    expect(send).not.toBeUndefined()
    expect(send.disabled).toBe(true)

    // Clicking a suggestion chip must not send a message while previewing.
    const chips = document.querySelectorAll('[data-slot="suggestion-chip"]')
    expect(chips.length).toBeGreaterThan(0)
    fireEvent.click(chips[0])
    expect(onSendMessage).not.toHaveBeenCalled()
  })

  it("renders no preview hint inside the panel while a result is previewed", () => {
    // The hint and the return button are rendered together as a single
    // floating panel over the image stage (see UnifiedLightbox), not inside
    // the chat panel.
    render(
      <ChatPanel
        {...baseProps}
        isPreviewing={true}
        onPreviewImage={vi.fn()}
        onReturnToOriginal={vi.fn()}
      />
    )

    expect(screen.queryByText("chat.previewing_hint")).toBeNull()
  })
})

describe("ChatPanel result overflow expansion", () => {
  beforeEach(() => {
    Element.prototype.scrollIntoView = vi.fn()
  })

  it("caps visible result thumbnails at eight and shows a +N overflow control", () => {
    const { container } = renderChatPanel({ onPreviewImage: vi.fn() })

    expect(container.querySelectorAll('[data-slot="chat-result-thumbnail"]')).toHaveLength(8)
    const more = container.querySelector('[data-slot="chat-result-more"]')
    expect(more).not.toBeNull()
    expect(more!.textContent).toBe("+3")
  })

  it("reveals the remaining result thumbnails when the +N control is activated", () => {
    const { container } = renderChatPanel({ onPreviewImage: vi.fn() })

    const more = container.querySelector('[data-slot="chat-result-more"]')
    expect(more).not.toBeNull()
    fireEvent.click(more!)

    expect(container.querySelectorAll('[data-slot="chat-result-thumbnail"]')).toHaveLength(11)
    // The overflow control stays rendered as a collapse (chevron) control.
    expect(container.querySelector('[data-slot="chat-result-more"]')).not.toBeNull()
  })

  it("collapses back to the first eight thumbnails when the expanded control is activated", () => {
    const onPreviewImage = vi.fn()
    const { container } = renderChatPanel({ onPreviewImage })

    const more = container.querySelector('[data-slot="chat-result-more"]')
    fireEvent.click(more!)

    // Expanded: every result tile is an interactive preview control.
    const thumbnails = container.querySelectorAll('[data-slot="chat-result-thumbnail"]')
    expect(thumbnails).toHaveLength(11)

    // Activating an expanded thumbnail previews its image.
    fireEvent.click(thumbnails[10])
    expect(onPreviewImage).toHaveBeenCalledWith("result11.jpg")

    // The expanded control (a collapse chevron) collapses the list again.
    const collapse = container.querySelector('[data-slot="chat-result-more"]')
    expect(collapse).not.toBeNull()
    fireEvent.click(collapse!)
    expect(container.querySelectorAll('[data-slot="chat-result-thumbnail"]')).toHaveLength(8)
  })
})