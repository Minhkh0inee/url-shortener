import { useState } from "react"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { ShortenView } from "@/components/shorten-view"
import { StatsView } from "@/components/stats-view"

type View = { name: "shorten" } | { name: "stats"; code: string }

function App() {
  const [view, setView] = useState<View>({ name: "shorten" })

  return (
    <main className="flex min-h-screen items-center justify-center bg-background p-4 text-foreground">
      <Card className="w-full max-w-md">
        <CardHeader>
          <CardTitle className="text-xl font-bold tracking-tight">URL Shortener</CardTitle>
        </CardHeader>
        <CardContent className="space-y-4">
          {view.name === "shorten" ? (
            <ShortenView onStats={(code) => setView({ name: "stats", code })} />
          ) : (
            <StatsView initialCode={view.code} onBack={() => setView({ name: "shorten" })} />
          )}
        </CardContent>
      </Card>
    </main>
  )
}

export default App
