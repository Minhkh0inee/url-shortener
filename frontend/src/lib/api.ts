const API_BASE = import.meta.env.VITE_API_BASE_URL ?? ""

export type ShortenResult = { short_code: string; short_url: string }
export type Stats = { short_code: string; long_url: string; clicks: number }

export class ApiError extends Error {
  status: number
  code?: string
  retryAfter?: number

  constructor(status: number, code?: string, retryAfter?: number) {
    super(code ?? `HTTP ${status}`)
    this.status = status
    this.code = code
    this.retryAfter = retryAfter
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(API_BASE + path, init)
  if (!res.ok) {
    // 429 body is nested ({error:{code}}), so only a flat `code` is read; status drives the rest.
    const body = await res.json().catch(() => ({}))
    const retryAfter = Number(res.headers.get("Retry-After")) || undefined
    throw new ApiError(res.status, typeof body.code === "string" ? body.code : undefined, retryAfter)
  }
  return res.json()
}

export const shorten = (longUrl: string) =>
  request<ShortenResult>("/url", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ long_url: longUrl }),
  })

export const getStats = (code: string) =>
  request<Stats>(`/url/${encodeURIComponent(code)}/stats`)
