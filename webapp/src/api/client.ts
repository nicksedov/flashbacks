export const API_BASE_URL = import.meta.env.VITE_API_URL || ""

function handleUnauthorized(): never {
  window.dispatchEvent(new CustomEvent("navigate-to-login"))
  throw new Error("Authorization required")
}

/**
 * ApiError is a failed API call that keeps the HTTP status and the parsed body,
 * so a caller can tell a 409 name conflict from a generic failure. `message`
 * stays the translated, human-readable text, so existing `catch` blocks that
 * only read `err.message` keep working.
 */
export class ApiError extends Error {
  readonly status: number
  readonly body: unknown

  constructor(message: string, status: number, body: unknown) {
    super(message)
    this.name = "ApiError"
    this.status = status
    this.body = body
  }
}

// Function to handle API error messages
// Backend now sends human-readable messages resolved from i18n keys
export function translateApiMessage(message: string | undefined): string {
  if (!message) return "Unknown error"
  // Backend sends translated messages directly, so we just return them
  return message
}

/**
 * Translates raw fetch/network errors into user-friendly messages.
 * Browser fetch throws TypeError with messages like "Failed to fetch",
 * "NetworkError", "Network request failed" when the server is unreachable.
 * These raw messages are meaningless to end users.
 */
export function translateNetworkError(err: unknown): string {
  if (!(err instanceof TypeError)) {
    return err instanceof Error ? err.message : String(err)
  }
  const msg = err.message.toLowerCase()
  if (msg.includes("failed to fetch") || msg.includes("networkerror") || msg.includes("network request failed")) {
    return "Server is unreachable. Please check that the backend service is running and your network connection is stable."
  }
  if (msg.includes("timeout") || msg.includes("abort")) {
    return "Request timed out. The server may be overloaded or the operation is taking too long."
  }
  if (msg.includes("load failed")) {
    return "Connection failed. The server may be down or the address is incorrect."
  }
  return err.message
}

interface ParsedResponse {
  error?: string
  message?: string
  [key: string]: unknown
}

async function safeParseJson(response: Response): Promise<ParsedResponse> {
  const text = await response.text()
  try {
    return JSON.parse(text) as ParsedResponse
  } catch {
    throw new Error(text || `HTTP ${response.status}`)
  }
}

async function handleResponse<T>(response: Response): Promise<T> {
  const data = await safeParseJson(response)

  if (!response.ok) {
    if (response.status === 401) {
      handleUnauthorized()
    }
    const errorMessage = translateApiMessage(data.error || data.message)
    throw new ApiError(errorMessage, response.status, data)
  }

  return data as T
}

interface RequestOptions {
  method?: string
  body?: BodyInit
  json?: unknown
  params?: Record<string, string>
  signal?: AbortSignal
}

/**
 * Single internal HTTP helper used by all api* wrappers. Builds the URL
 * (with optional query params), performs the fetch with credentials, parses
 * the JSON body and converts failures into ApiError (status + body retained)
 * or a translated network Error. AbortErrors are re-thrown unchanged so
 * callers can detect them via DOMException checks.
 */
async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const url = new URL(`${API_BASE_URL}${path}`, window.location.origin)
  if (options.params) {
    Object.entries(options.params).forEach(([key, value]) => {
      url.searchParams.set(key, value)
    })
  }

  const headers: Record<string, string> = {}
  if (options.json !== undefined) {
    headers["Content-Type"] = "application/json"
  }

  try {
    const response = await fetch(url.toString(), {
      method: options.method ?? "GET",
      headers: Object.keys(headers).length > 0 ? headers : undefined,
      credentials: "include",
      body: options.json !== undefined ? JSON.stringify(options.json) : options.body,
      signal: options.signal,
    })

    return handleResponse<T>(response)
  } catch (err) {
    // Re-throw AbortError directly so callers can detect it via DOMException check
    if (err instanceof DOMException && err.name === "AbortError") {
      throw err
    }
    // An ApiError already carries the status and body the caller needs.
    if (err instanceof ApiError) {
      throw err
    }
    throw new Error(translateNetworkError(err))
  }
}

export function apiGet<T>(path: string, params?: Record<string, string>, signal?: AbortSignal): Promise<T> {
  return request<T>(path, { params, signal })
}

export function apiPost<T>(path: string, body?: unknown): Promise<T> {
  return request<T>(path, { method: "POST", json: body })
}

export function apiPut<T>(path: string, body?: unknown): Promise<T> {
  return request<T>(path, { method: "PUT", json: body })
}

export function apiPatch<T>(path: string, body?: unknown): Promise<T> {
  return request<T>(path, { method: "PATCH", json: body })
}

export function apiDelete<T>(path: string): Promise<T> {
  return request<T>(path, { method: "DELETE" })
}

export function apiUpload<T>(path: string, formData: FormData): Promise<T> {
  return request<T>(path, { method: "POST", body: formData })
}
