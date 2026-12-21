import { useEffect, useState } from "react"

// Counts whole seconds down to 0. `start(n)` begins a countdown from n.
export function useCountdown() {
  const [seconds, start] = useState(0)

  useEffect(() => {
    if (seconds <= 0) return
    const t = setTimeout(() => start(seconds - 1), 1000)
    return () => clearTimeout(t)
  }, [seconds])

  return { seconds, start }
}
