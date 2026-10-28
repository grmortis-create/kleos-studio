// "What's new": opens one time after the studio was updated, and from the
// version label in the sidebar.
import { useEffect, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Sparkles } from 'lucide-react'
import { api } from '@/lib/api'
import { cn } from '@/lib/format'
import { RELEASES, baseVersion, newerThan, releasesSince, type Release } from '@/lib/changelog'
import { Badge, Button, Dialog } from '@/components/ui'
import { Markdown } from '@/components/domain'

const SEEN_KEY = 'kleos:seen-version'

export function useServerVersion(): { version: string; previous: string } {
  const q = useQuery({ queryKey: ['health'], queryFn: api.health, staleTime: 5 * 60_000 })
  return { version: q.data?.version ?? '', previous: q.data?.previous ?? '' }
}

function readSeen(): string | null {
  try {
    return localStorage.getItem(SEEN_KEY)
  } catch {
    return null
  }
}

function writeSeen(v: string) {
  try {
    localStorage.setItem(SEEN_KEY, baseVersion(v))
  } catch {
    /* private mode */
  }
}

function WhatsNewDialog({
  open,
  onOpenChange,
  version,
  releases,
  updated,
  from,
}: {
  open: boolean
  onOpenChange: (v: boolean) => void
  version: string
  releases: Release[]
  updated: boolean
  from?: string
}) {
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={
        <span className="inline-flex items-center gap-2">
          <Sparkles className="size-[18px] text-accent" />
          {updated
            ? `Kleos Studio was updated${from ? ` from ${baseVersion(from)}` : ''} to ${baseVersion(version)}`
            : `What's new in Kleos Studio ${baseVersion(version)}`}
        </span>
      }
      description={updated ? 'Your data stayed as it was. The studio made a backup of the database before the update.' : `You run version ${version}.`}
      footer={
        <Button variant="brand" onClick={() => onOpenChange(false)}>
          Got it
        </Button>
      }
    >
      <div className="max-h-[60vh] space-y-5 overflow-y-auto pr-1">
        {releases.map((r, i) => (
          <section key={r.version} className={cn(i > 0 && 'border-t border-line pt-4')}>
            <div className="mb-2 flex items-center gap-2">
              <span className="text-[15px] font-semibold text-fg">v{r.version}</span>
              {r.version === baseVersion(version) && <Badge tone="accent">Installed</Badge>}
              {r.date && <span className="text-[12px] text-fg-3">{r.date}</span>}
            </div>
            <Markdown text={r.notes} className="text-[13px]" />
          </section>
        ))}
        {releases.length === 0 && <p className="text-[13px] text-fg-3">No release notes for this version.</p>}
      </div>
    </Dialog>
  )
}

/** Mount once in the shell: opens after an update and renders the sidebar label. */
export function WhatsNew({ collapsed }: { collapsed: boolean }) {
  const { version, previous } = useServerVersion()
  const [open, setOpen] = useState(false)
  const [list, setList] = useState<Release[]>([])
  const [updated, setUpdated] = useState(false)
  const [from, setFrom] = useState('')

  useEffect(() => {
    if (!version) return
    const seen = readSeen()
    if (seen === baseVersion(version)) return
    // A new install (no earlier version anywhere) has nothing "new" to show.
    if (!seen && !previous) {
      writeSeen(version)
      return
    }
    // The server knows the version of its previous run; the browser knows the
    // last version it showed. Either one tells us what is new.
    const base = seen ?? (previous || null)
    const since = releasesSince(base, version)
    if (since.length > 0) {
      setList(since)
      setUpdated(Boolean(seen || previous))
      setFrom(previous || seen || '')
      setOpen(true)
    } else {
      writeSeen(version)
    }
  }, [version, previous])

  const close = (v: boolean) => {
    setOpen(v)
    if (!v && version) writeSeen(version)
  }

  if (!version) return null
  return (
    <>
      <button
        onClick={() => {
          setList(RELEASES.filter((r) => !newerThan(r.version, version)).slice(0, 4))
          setUpdated(false)
          setFrom('')
          setOpen(true)
        }}
        title="What's new"
        className={cn(
          'flex items-center gap-1.5 rounded-md px-2 py-1 text-[11px] font-medium text-fg-3 transition-colors hover:bg-surface-2 hover:text-fg-2',
          collapsed ? 'justify-center' : 'mx-3 mb-1',
        )}
      >
        <Sparkles className="size-3" />
        {collapsed ? null : <span className="tabular">v{baseVersion(version)} · What's new</span>}
      </button>
      <WhatsNewDialog open={open} onOpenChange={close} version={version} releases={list} updated={updated} from={from} />
    </>
  )
}
