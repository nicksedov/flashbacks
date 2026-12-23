import { describe, it, expect, vi, beforeEach } from "vitest"
import { render, screen, fireEvent } from "@testing-library/react"
import { ChatPanel } from "./ChatPanel"
import type { ChatMessage } from "@/types"

vi.mock("@/i18n", () => ({
  useTranslation: () => ({ t: (key: string) => key, language: "en" }),
}))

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