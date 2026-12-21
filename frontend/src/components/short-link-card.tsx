import { useState } from "react"
import { Button } from "@/components/ui/button"
import type { ShortenResult } from "@/lib/api"

export function ShortLinkCard({
  result,
  onStats,
}: {
  result: ShortenResult
  onStats: (code: string) => void
}) {
  const [copied, setCopied] = useState(false)

  async function copy() {
    await navigator.clipboard.writeText(result.short_url)
    setCopied(true)
    setTimeout(() => setCopied(false), 1500)
  }

  return (
    <div className="mt-4 space-y-2 rounded-lg border p-3">
      <p className="break-all font-medium">{result.short_url}</p>
      <div className="flex gap-2">
        <Button variant="outline" size="sm" onClick={copy}>
          {copied ? "Copied!" : "Copy"}
        </Button>
        <Button variant="ghost" size="sm" onClick={() => onStats(result.short_code)}>
          Check stats
        </Button>
      </div>
    </div>
  )
}
