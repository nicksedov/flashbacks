import { describe, it, expect, vi, beforeEach } from "vitest"
import { apiGet, apiPost, apiUpload, translateNetworkError } from "./client"

describe("api/client", () => {
  beforeEach(() => {
    vi.restoreAllMocks()
  })

  function mockFetch(text: string, ok = true, status = 200) {
    const full = {
      ok,
      status,
      text: async () => text,
    } as unknown as Response
    const spy = vi.fn(async () => full)
    vi.stubGlobal("fetch", spy)
    return spy
  }

  function fetchCall(spy: ReturnType<typeof mockFetch>): [string, RequestInit] {
    return spy.mock.calls[0] as unknown as [string, RequestInit]
  }

  it("apiGet sends GET with credentials and query params", async () => {
    const spy = mockFetch(JSON.stringify({ ok: true }))

    const result = await apiGet<{ ok: boolean }>("/items", { q: "cat" })

    expect(result).toEqual({ ok: true })
    const [url, init] = fetchCall(spy)
    expect(init.method).toBe("GET")
    expect(init.credentials).toBe("include")
    expect(url).toContain("/items?q=cat")
  })

  it("apiPost sends JSON body with content type", async () => {
    const spy = mockFetch(JSON.stringify({ id: 1 }))

    await apiPost("/items", { name: "x" })

    const [, init] = fetchCall(spy)
    expect(init.method).toBe("POST")
    expect(init.body).toBe(JSON.stringify({ name: "x" }))
    expect((init.headers as Record<string, string>)["Content-Type"]).toBe("application/json")
  })

  it("retains status and parsed body on ApiError", async () => {
    mockFetch(
      JSON.stringify({ error: "conflict", detail: "name exists" }),
      false,
      409
    )

    await expect(apiPost("/items", {})).rejects.toMatchObject({
      name: "ApiError",
      status: 409,
      body: { error: "conflict", detail: "name exists" },
      message: "conflict",
    })
  })

  it("apiUpload posts FormData without JSON content type", async () => {
    const spy = mockFetch(JSON.stringify({ ok: true }))
    const formData = new FormData()
    formData.append("file", "content")

    await apiUpload("/upload", formData)

    const [, init] = fetchCall(spy)
    expect(init.method).toBe("POST")
    expect(init.body).toBe(formData)
    expect(init.headers).toBeUndefined()
  })

  it("translates fetch network failures into a friendly message", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        throw new TypeError("Failed to fetch")
      })
    )

    await expect(apiGet("/items")).rejects.toThrow(
      "Server is unreachable. Please check that the backend service is running and your network connection is stable."
    )
    expect(
      translateNetworkError(new TypeError("Network request failed"))
    ).toContain("Server is unreachable")
  })

  it("re-throws AbortError unchanged when the signal aborts", async () => {
    const controller = new AbortController()
    controller.abort()
    vi.stubGlobal(
      "fetch",
      vi.fn(async (_url: string, init: RequestInit) => {
        init.signal?.throwIfAborted()
        return { ok: true, status: 200, text: async () => "{}" } as unknown as Response
      })
    )

    const caught = await apiGet("/items", undefined, controller.signal).catch(
      (err: unknown) => err
    )
    expect(caught).toBeInstanceOf(Error)
    expect((caught as Error).message).toContain("aborted")
  })
})