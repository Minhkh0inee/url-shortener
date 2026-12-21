import { useState, type FormEvent } from "react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { FormError } from "@/components/form-error"
import { StatsCard } from "@/components/stats-card"
import { ApiError, getStats, type Stats } from "@/lib/api"

export function StatsView({ initialCode, onBack }: { initialCode: string; onBack: () => void }) {
  const [code, setCode] = useState(initialCode)
  const [loading, setLoading] = useState(false)
  const [stats, setStats] = useState<Stats | null>(null)
  const [errorMsg, setErrorMsg] = useState<string | null>(null)

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    const value = code.trim()
    if (!value) return setErrorMsg("Enter a short code.")

    setLoading(true)
    setErrorMsg(null)
    try {
      setStats(await getStats(value))
    } catch (err) {
      setStats(null)
      setErrorMsg(
        err instanceof ApiError && err.status === 404
          ? "No link found for that code."
          : "Something went wrong. Please try again.",
      )
    } finally {
      setLoading(false)
    }
  }

  return (
    <>
      <form onSubmit={onSubmit} className="space-y-3">
        <div className="space-y-1.5">
          <Label htmlFor="short-code">Short code</Label>
          <Input
            id="short-code"
            placeholder="abc1234"
            value={code}
            onChange={(e) => setCode(e.target.value)}
            aria-invalid={!!errorMsg}
          />
        </div>
        <Button type="submit" className="w-full" disabled={loading}>
          {loading ? "Looking up…" : "Look up"}
        </Button>
        {errorMsg && <FormError>{errorMsg}</FormError>}
      </form>

      {stats && <StatsCard stats={stats} />}

      <div className="text-center">
        <Button variant="ghost" size="sm" onClick={onBack}>
          ← Back to shorten
        </Button>
      </div>
    </>
  )
}
