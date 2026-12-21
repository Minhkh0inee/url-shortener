// Mirrors the backend's http/https check so obvious bad input never reaches the rate limiter.
export function validateUrl(raw: string): string | null {
  const value = raw.trim()
  if (!value) return "Enter a URL to shorten."
  try {
    const { protocol } = new URL(value)
    if (protocol !== "http:" && protocol !== "https:") return "URL must start with http:// or https://."
  } catch {
    return "That doesn't look like a valid URL."
  }
  return null
}
