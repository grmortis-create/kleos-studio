// Score your own design: drag & drop, file picker or paste. The image is stored
// as a YouTube-ready 1280x720 JPEG so it can be published or marked as chosen.
import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'
import { ImageUp, Loader2 } from 'lucide-react'
import { api } from '@/lib/api'
import { cn } from '@/lib/format'
import { Card, CardBody, CardHeader, Kbd } from '@/components/ui'
import { Delta, ScorePill } from '@/components/score'
import { fileToDataUrl, type Candidate } from './shared'

const MAX_BYTES = 15 * 1024 * 1024
const ACCEPT = ['image/png', 'image/jpeg', 'image/webp', 'image/gif', 'image/bmp']

export function UploadCandidateCard({ onAdd, baseline, recent }: { onAdd: (c: Candidate) => void; baseline: number; recent: Candidate[] }) {
  const [over, setOver] = useState(false)
  const [pending, setPending] = useState<string[]>([])
  const input = useRef<HTMLInputElement>(null)

  const handle = async (files: File[]) => {
    const imgs = files.filter((f) => ACCEPT.includes(f.type) || f.type.startsWith('image/'))
    if (!imgs.length) {
      toast.error('That is not an image', { description: 'Use PNG, JPG or WebP.' })
      return
    }
    for (const f of imgs) {
      if (f.size > MAX_BYTES) {
        toast.error(`${f.name} is too large`, { description: 'Keep it under 15 MB (YouTube itself accepts 2 MB).' })
        continue
      }
      const name = f.name || 'Pasted image'
      setPending((p) => [...p, name])
      try {
        const dataUrl = await fileToDataUrl(f)
        const up = await api.uploadImage(dataUrl)
        // The upload normally returns the analysis; score separately if it did not.
        let metrics = up.metrics
        let score = up.score
        if (!metrics || !score) {
          const r = await api.scoreImage(dataUrl).catch(() => null)
          metrics = metrics ?? r?.metrics
          score = score ?? r?.score
        }
        const base = name.replace(/\.[a-z0-9]+$/i, '')
        onAdd({
          key: `upload:${up.file || Date.now()}`,
          kind: 'upload',
          url: up.url || (up.file ? `/media/${up.file}` : dataUrl),
          file: up.file,
          label: name,
          score: score?.score ?? 0,
          metrics,
          checks: score?.checks ?? [],
          fileName: `${base || 'thumbnail'}-1280x720.jpg`,
        })
        toast.success(`${name} scored ${(score?.score ?? 0).toFixed(1)}`, { description: 'Saved as a 1280×720 JPEG - ready to publish or test.' })
      } catch (e) {
        toast.error(`Could not score ${name}`, { description: e instanceof Error ? e.message : String(e) })
      } finally {
        setPending((p) => {
          const i = p.indexOf(name)
          return i < 0 ? p : [...p.slice(0, i), ...p.slice(i + 1)]
        })
      }
    }
  }

  // Paste an image anywhere on the page (outside text fields).
  const handleRef = useRef(handle)
  handleRef.current = handle
  useEffect(() => {
    const on = (e: ClipboardEvent) => {
      const t = e.target as HTMLElement | null
      if (t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.isContentEditable)) return
      const files = Array.from(e.clipboardData?.files ?? []).filter((f) => f.type.startsWith('image/'))
      if (files.length) {
        e.preventDefault()
        handleRef.current(files)
      }
    }
    window.addEventListener('paste', on)
    return () => window.removeEventListener('paste', on)
  }, [])

  return (
    <Card>
      <CardHeader title="Score your own design" subtitle="Drop a thumbnail from your editor to rate it against the current one" icon={<ImageUp className="size-4" />} />
      <CardBody className="space-y-3">
        <button
          type="button"
          onClick={() => input.current?.click()}
          onDragOver={(e) => {
            e.preventDefault()
            setOver(true)
          }}
          onDragLeave={() => setOver(false)}
          onDrop={(e) => {
            e.preventDefault()
            setOver(false)
            handle(Array.from(e.dataTransfer.files))
          }}
          className={cn(
            'flex w-full flex-col items-center justify-center gap-2 rounded-xl border-2 border-dashed px-4 py-7 text-center transition-colors outline-none focus-visible:ring-2 focus-visible:ring-accent/40',
            over ? 'border-accent bg-accent-soft' : 'border-line-strong bg-surface-2 hover:border-accent/60',
          )}
        >
          {pending.length ? <Loader2 className="size-6 animate-spin text-accent" /> : <ImageUp className={cn('size-6', over ? 'text-accent' : 'text-fg-3')} />}
          <span className="text-[13.5px] font-medium text-fg">{pending.length ? `Scoring ${pending[0]}…` : over ? 'Drop to score' : 'Drop an image or click to browse'}</span>
          <span className="text-[12px] text-fg-3">
            PNG, JPG or WebP · or paste with <Kbd>Ctrl</Kbd> <Kbd>V</Kbd>
          </span>
        </button>
        <input
          ref={input}
          type="file"
          accept="image/*"
          multiple
          className="hidden"
          onChange={(e) => {
            handle(Array.from(e.target.files ?? []))
            e.target.value = ''
          }}
        />
        {recent.length > 0 && (
          <ul className="space-y-1.5">
            {recent.slice(0, 3).map((c) => (
              <li key={c.key} className="flex items-center gap-2.5 rounded-lg border border-line bg-surface-2 p-1.5 pr-2.5">
                <img src={c.url} alt="" className="aspect-video w-16 rounded object-cover" />
                <span className="min-w-0 flex-1 truncate text-[12.5px] text-fg-2">{c.label}</span>
                <ScorePill value={c.score} size="sm" />
                {baseline > 0 && <Delta value={c.score - baseline} />}
              </li>
            ))}
          </ul>
        )}
        <p className="text-[11.5px] text-fg-3">
          Saved as a YouTube-ready 1280×720 JPEG and added to the results below, where you can compare, test, mark as chosen or publish it.
        </p>
      </CardBody>
    </Card>
  )
}
