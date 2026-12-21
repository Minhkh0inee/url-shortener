import { useState } from "react"
import { Button } from "@/components/ui/button"
import { ShortenForm } from "@/components/shorten-form"
import { ShortLinkCard } from "@/components/short-link-card"
import type { ShortenResult } from "@/lib/api"

export function ShortenView({ onStats }: { onStats: (code: string) => void }) {
  const [result, setResult] = useState<ShortenResult | null>(null)

  return (
    <>
      <ShortenForm onCreated={setResult} />

      {result ? (
        // key remounts the card for each new link, which resets its "Copied!" state
        <ShortLinkCard key={result.short_code} result={result} onStats={onStats} />
      ) : (
        <div className="text-center">
          <Button variant="link" size="sm" onClick={() => onStats("")}>
            Look up stats for an existing link
          </Button>
        </div>
      )}
    </>
  )
}
