import { useState } from 'react'
import { Link } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { Sparkles, X } from 'lucide-react'
import { api } from '@/lib/api'

/** Thin banner when a new release is available (from the 6-hourly check). */
export function UpdateBanner() {
  const [hidden, setHidden] = useState<string | null>(null)
  const q = useQuery({ queryKey: ['update'], queryFn: () => api.checkUpdate(true), staleTime: 30 * 60_000, refetchInterval: 30 * 60_000, retry: false })
  const u = q.data
  if (!u?.available || u.devBuild || hidden === u.latest) return null
  return (
    <div className="flex items-center gap-3 border-b border-line bg-accent-soft px-5 py-2 text-[13px] text-fg">
      <Sparkles className="size-4 text-accent" />
      <span>
        Kleos Studio <b>{u.latest}</b> is available (you run {u.current}).
      </span>
      <Link to="/settings?tab=system" className="font-semibold text-accent hover:underline">
        What's new & install
      </Link>
      <div className="flex-1" />
      <button className="rounded p-1 text-fg-3 hover:text-fg" aria-label="Hide" onClick={() => setHidden(u.latest)}>
        <X className="size-3.5" />
      </button>
    </div>
  )
}
