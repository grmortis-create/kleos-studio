// Links: what the draft description links to, compared with the creator's
// canonical socials (missing / wrong), plus the one-click socials block.
import { useMemo } from 'react'
import { Link } from 'react-router'
import { CheckCircle2, CircleSlash, ExternalLink, Mail, Settings2, XCircle } from 'lucide-react'
import { cn } from '@/lib/format'
import { PLATFORMS } from '@/lib/meta'
import { Badge, Button, EmptyState } from '@/components/ui'
import { truncateUrl } from '@/components/domain'
import { useOptimizer } from './context'
import { SocialsButton } from './DescriptionField'
import { compareSocials, extractLinks, platformLabel, type SocialState } from './utils'

const STATE: Record<SocialState, { label: string; tone: 'good' | 'warning' | 'critical'; icon: typeof CheckCircle2 }> = {
  ok: { label: 'In description', tone: 'good', icon: CheckCircle2 },
  wrong: { label: 'Wrong link', tone: 'warning', icon: XCircle },
  missing: { label: 'Missing', tone: 'critical', icon: CircleSlash },
}

function Dot({ platform }: { platform: string }) {
  return <span className="size-2 shrink-0 rounded-full" style={{ background: PLATFORMS[platform]?.color ?? 'var(--fg-3)' }} />
}

export function LinksField() {
  const { draft, creator, setField } = useOptimizer()
  const links = useMemo(() => extractLinks(draft.description), [draft.description])
  const { checks, extra } = useMemo(() => compareSocials(creator.socials, links), [creator.socials, links])
  const missing = checks.filter((c) => c.state === 'missing').length
  const wrong = checks.filter((c) => c.state === 'wrong').length

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-line bg-surface-2 px-3.5 py-2.5">
        <div className="text-[13px] text-fg-2">
          {checks.length === 0 ? (
            'No canonical socials for this creator yet.'
          ) : missing + wrong === 0 ? (
            <span className="text-good-text">Every canonical social is linked correctly.</span>
          ) : (
            <>
              <span className="font-semibold text-fg">{missing}</span> missing · <span className="font-semibold text-fg">{wrong}</span> wrong of {checks.length}{' '}
              canonical socials
            </>
          )}
        </div>
        <div className="flex items-center gap-1.5">
          <SocialsButton onInserted={(next) => setField('description', next)} />
          <Link to={`/creators/${creator.id}?tab=links`}>
            <Button size="xs" variant="ghost" icon={<Settings2 className="size-3.5" />}>
              Edit socials
            </Button>
          </Link>
        </div>
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        <section className="min-w-0 space-y-2">
          <h4 className="text-[12.5px] font-semibold text-fg-2">Canonical socials</h4>
          {checks.length === 0 ? (
            <EmptyState
              className="rounded-xl border border-dashed border-line py-7"
              title="No canonical socials"
              description="Set the official links once on the creator page; the studio checks every description against them."
              action={
                <Link to={`/creators/${creator.id}?tab=links`}>
                  <Button size="sm" variant="secondary">
                    Set socials
                  </Button>
                </Link>
              }
            />
          ) : (
            <ul className="divide-y divide-[var(--line)] rounded-xl border border-line">
              {checks.map((c) => {
                const s = STATE[c.state]
                const Icon = s.icon
                return (
                  <li key={c.platform} className="px-3 py-2.5">
                    <div className="flex items-center gap-2">
                      <Dot platform={c.platform} />
                      <span className="text-[13px] font-medium text-fg">{PLATFORMS[c.platform]?.label ?? platformLabel(c.platform)}</span>
                      <Badge tone={s.tone} icon={<Icon />} className="ml-auto">
                        {s.label}
                      </Badge>
                    </div>
                    <a href={c.platform === 'email' ? `mailto:${c.canonical}` : c.canonical} target="_blank" rel="noreferrer" className="mt-0.5 block truncate pl-4 text-[12px] text-fg-3 hover:text-fg">
                      {truncateUrl(c.canonical, 56)}
                    </a>
                    {c.found.map((f) => (
                      <div key={f} className="mt-0.5 truncate pl-4 text-[12px] text-critical-text line-through decoration-[var(--critical)]/50">
                        {truncateUrl(f, 56)}
                      </div>
                    ))}
                  </li>
                )
              })}
            </ul>
          )}
        </section>

        <section className="min-w-0 space-y-2">
          <h4 className="text-[12.5px] font-semibold text-fg-2">
            Links in the draft description <span className="font-normal text-fg-3">{links.length}</span>
          </h4>
          {links.length === 0 ? (
            <p className="rounded-xl border border-dashed border-line px-3 py-6 text-center text-[12.5px] text-fg-3">
              The description has no links. Insert the socials block to add them.
            </p>
          ) : (
            <ul className="divide-y divide-[var(--line)] rounded-xl border border-line">
              {links.map((l, i) => {
                const check = checks.find((c) => c.platform === l.platform)
                const isExtra = extra.includes(l)
                const status = !check ? (isExtra && l.platform !== 'website' && l.platform !== 'shop' && l.platform !== 'email' ? 'Not in profile' : null) : check.found.includes(l.url) ? 'Wrong' : 'Canonical'
                return (
                  <li key={`${l.url}-${i}`} className="flex items-center gap-2 px-3 py-2">
                    {l.isEmail ? <Mail className="size-3.5 shrink-0 text-fg-3" /> : <Dot platform={l.platform} />}
                    <span className="w-[74px] shrink-0 truncate text-[12px] text-fg-3">{PLATFORMS[l.platform]?.label ?? platformLabel(l.platform)}</span>
                    <a
                      href={l.isEmail ? `mailto:${l.url}` : l.url}
                      target="_blank"
                      rel="noreferrer"
                      className="min-w-0 flex-1 truncate text-[12.5px] text-fg-2 hover:text-fg"
                      title={l.url}
                    >
                      {truncateUrl(l.url, 48)}
                    </a>
                    {status && (
                      <span
                        className={cn(
                          'shrink-0 text-[11px] font-medium',
                          status === 'Canonical' ? 'text-good-text' : status === 'Wrong' ? 'text-critical-text' : 'text-fg-3',
                        )}
                      >
                        {status}
                      </span>
                    )}
                    <ExternalLink className="size-3 shrink-0 text-fg-3" />
                  </li>
                )
              })}
            </ul>
          )}
        </section>
      </div>
    </div>
  )
}
