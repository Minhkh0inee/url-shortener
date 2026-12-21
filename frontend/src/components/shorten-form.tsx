import { useState, type FormEvent } from "react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { FormError } from "@/components/form-error"
import { useCountdown } from "@/hooks/use-countdown"
import { ApiError, shorten, type ShortenResult } from "@/lib/api"
import { validateUrl } from "@/lib/validation"

export function ShortenForm({ onCreated }: { onCreated: (result: ShortenResult) => void }) {
  const [longUrl, setLongUrl] = useState("")
  const [loading, setLoading] = useState(false)
  const [errorMsg, setErrorMsg] = useState<string | null>(null)
  const retry = useCountdown()

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    const invalid = validateUrl(longUrl)
    if (invalid) return setErrorMsg(invalid)

    setLoading(true)
    setErrorMsg(null)
    try {
      onCreated(await shorten(longUrl.trim()))
    } catch (err) {
      if (err instanceof ApiError && err.status === 429) {
        retry.start(err.retryAfter ?? 60)
        setErrorMsg("Too many requests. Try again in")
      } else if (err instanceof ApiError && err.code === "INVALID_URL") {
        setErrorMsg("That URL looks invalid or unreachable.")
      } else {
        setErrorMsg("Something went wrong. Please try again.")
      }
    } finally {
      setLoading(false)
    }
  }

  return (
    <form onSubmit={onSubmit} className="space-y-3">
      <div className="space-y-1.5">
        <Label htmlFor="long-url">Long URL</Label>
        <Input
          id="long-url"
          placeholder="https://example.com/a/very/long/path"
          value={longUrl}
          onChange={(e) => setLongUrl(e.target.value)}
          aria-invalid={!!errorMsg}
        />
      </div>
      <Button type="submit" className="w-full" disabled={loading || retry.seconds > 0}>
        {loading ? "Shortening…" : "Shorten"}
      </Button>
      {errorMsg && (
        <FormError>
          {errorMsg}
          {retry.seconds > 0 && ` ${retry.seconds}s`}
        </FormError>
      )}
    </form>
  )
}
