import type { Stats } from "@/lib/api"

export function StatsCard({ stats }: { stats: Stats }) {
  return (
    <div className="mt-4 space-y-2 rounded-lg border p-3">
      <p className="font-medium">{stats.short_code}</p>
      <p className="truncate text-sm text-muted-foreground" title={stats.long_url}>
        {stats.long_url}
      </p>
      <p className="text-sm">
        <span className="font-semibold">{stats.clicks}</span> clicks
      </p>
    </div>
  )
}
