// Social tab: the creator's Instagram and TikTok on the 1-10 rubric. Profile
// card with element scores, the fixes (with sources), score details, the posts
// grid with per-post scores and AI rewrites, and the four ways to get the data.
import { useMemo, useState } from 'react'
import { useSearchParams } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { BadgeCheck, Eye, ListChecks, MoreHorizontal, PenLine, RefreshCw, Sparkles, Trash2, TriangleAlert, Unplug, Users, X } from 'lucide-react'
import { ago, compact, date } from '@/lib/format'
import { trackJob } from '@/lib/live'
import { SOCIAL_PLATFORMS, socialApi, type SocialAccount, type SocialPlatform, type SocialPost, type SocialReport } from '@/lib/social'
import { Avatar, Badge, Button, Card, CardBody, CardHeader, Dialog, EmptyState, ErrorState, IconButton, Menu, Segmented, Skeleton } from '@/components/ui'
import { BandBadge, ScorePill, ScoreRing } from '@/components/score'
import { MetricTile } from '@/components/creator/shared'
import { Callout, useMe } from '@/components/settings/shared'
import { DataPanel } from '@/components/social/DataPanel'
import { ManualDialog, PostEditDialog } from '@/components/social/ManualDialog'
import { PostsGrid } from '@/components/social/PostsGrid'
import { RewriteDialog, type RewriteTarget } from '@/components/social/RewriteDialog'
import { FixList, PLATFORM_META, PlatformIcon, SOCIAL_ELEMENT_ORDER, SOURCE_LABEL, SocialElementBlock, SocialElementRow } from '@/components/social/shared'
import type { TabProps } from './common'

function useCanEdit(): boolean {
  const me = useMe()
  if (!me.data) return true // the server enforces it anyway
  const role = me.data.user?.role
  return me.data.mode === 'open' || role === 'editor' || role === 'admin'
}

function Banner() {
  const [params, setParams] = useSearchParams()
  const connected = params.get('connected')
  const error = params.get('error')
  if (!connected && !error) return null
  const dismiss = () => {
    const next = new URLSearchParams(params)
    next.delete('connected')
    next.delete('error')
    setParams(next, { replace: true })
  }
  return (
    <Callout
      tone={connected ? 'success' : 'danger'}
      title={connected ? `Connected ${connected}` : 'Could not connect the account'}
      action={
        <IconButton label="Dismiss" size="sm" onClick={dismiss}>
          <X className="size-4" />
        </IconButton>
      }
    >
      {connected ? 'ViewForge is reading the profile, the latest posts and their insights in the background; the scores update when it is done.' : error}
    </Callout>
  )
}

function ProfileCard({
  account,
  report,
  onRewrite,
  onEdit,
  canEdit,
  onElement,
}: {
  account: SocialAccount
  report: SocialReport
  onRewrite: () => void
  onEdit: () => void
  canEdit: boolean
  onElement: (el: string) => void
}) {
  const byEl = new Map(report.elements.map((e) => [e.element, e]))
  return (
    <Card className="h-full">
      <CardBody className="space-y-4 pt-5">
        <div className="flex items-start gap-4">
          <Avatar src={account.avatarUrl || undefined} name={account.displayName || account.handle} size={56} />
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-1.5">
              <a href={account.profileUrl || undefined} target="_blank" rel="noreferrer" className="truncate text-[16px] font-semibold text-fg hover:underline">
                @{account.handle}
              </a>
              {account.verified && <BadgeCheck className="size-4 text-accent" aria-label="Verified" />}
            </div>
            <div className="truncate text-[13px] text-fg-2">{account.displayName || <span className="text-fg-3">No name</span>}</div>
            <div className="mt-1.5 flex flex-wrap gap-1.5">
              <Badge tone={account.connected ? 'good' : 'neutral'}>{account.connected ? 'Connected' : SOURCE_LABEL[account.source] ?? account.source}</Badge>
              {account.accountType && <Badge>{account.accountType}</Badge>}
            </div>
          </div>
          <div className="flex flex-col items-center gap-1">
            <ScoreRing value={report.overall} size={84} stroke={8} />
            <BandBadge value={report.overall} />
          </div>
        </div>
        <div className="grid grid-cols-4 gap-2 rounded-xl border border-line bg-surface-2 p-3 text-center">
          {[
            ['Followers', account.followers],
            ['Following', account.following],
            ['Posts', account.posts],
            ['Likes', account.likes],
          ].map(([label, v]) => (
            <div key={label as string} className="min-w-0">
              <div className="text-[15px] font-semibold text-fg tabular">{v ? compact(v as number) : '–'}</div>
              <div className="text-[11px] text-fg-3">{label}</div>
            </div>
          ))}
        </div>
        <div>
          <p className="text-[13px] whitespace-pre-wrap text-fg-2">{account.bio || <span className="text-fg-3">No bio</span>}</p>
          {account.website && (
            <a href={account.website} target="_blank" rel="noreferrer" className="mt-1 block truncate text-[12.5px] font-medium text-accent hover:underline">
              {account.website}
            </a>
          )}
        </div>
        {canEdit && (
          <div className="flex flex-wrap gap-2">
            <Button size="sm" variant="subtle" icon={<Sparkles className="size-3.5" />} onClick={onRewrite}>
              Better bio with AI
            </Button>
            <Button size="sm" variant="ghost" icon={<PenLine className="size-3.5" />} onClick={onEdit}>
              Edit manually
            </Button>
          </div>
        )}
        <div className="space-y-0.5 border-t border-line pt-3">
          {SOCIAL_ELEMENT_ORDER.map((el) => {
            const es = byEl.get(el)
            return es ? <SocialElementRow key={el} score={es} onClick={() => onElement(el)} /> : null
          })}
        </div>
      </CardBody>
    </Card>
  )
}

export function SocialTab({ creator }: TabProps) {
  const qc = useQueryClient()
  const canEdit = useCanEdit()
  const [params, setParams] = useSearchParams()
  const fromUrl = params.get('platform') as SocialPlatform | null
  const [platform, setPlatformState] = useState<SocialPlatform>(fromUrl && SOCIAL_PLATFORMS.includes(fromUrl) ? fromUrl : 'instagram')
  const [manual, setManual] = useState(false)
  const [rewrite, setRewrite] = useState<RewriteTarget | null>(null)
  const [editPost, setEditPost] = useState<SocialPost | null>(null)
  const [confirm, setConfirm] = useState<'disconnect' | 'purge' | null>(null)
  const [showAllFixes, setShowAllFixes] = useState(false)
  const key = ['creator-social', creator.id]
  const q = useQuery({ queryKey: key, queryFn: () => socialApi.creator(creator.id) })

  const setPlatform = (p: SocialPlatform) => {
    setPlatformState(p)
    const next = new URLSearchParams(params)
    next.set('platform', p)
    setParams(next, { replace: true })
  }

  const refresh = useMutation({
    mutationFn: () => socialApi.refresh(creator.id, platform),
    onSuccess: (job) =>
      trackJob(job, {
        success: `${PLATFORM_META[platform].label} refreshed`,
        onDone: () => qc.invalidateQueries({ queryKey: key }),
      }),
    onError: (e: Error) => toast.error('Could not refresh', { description: e.message }),
  })
  const remove = useMutation({
    mutationFn: (purge: boolean) => socialApi.disconnect(creator.id, platform, purge),
    onSuccess: (p, purge) => {
      qc.setQueryData(key, p)
      setConfirm(null)
      toast.success(purge ? 'Data removed' : 'Disconnected', { description: purge ? undefined : 'The stored token was deleted; the data stays until you remove it.' })
    },
    onError: (e: Error) => toast.error('Could not do that', { description: e.message }),
  })

  const view = q.data?.platforms[platform]
  const account = view?.account ?? null
  const report = view?.report ?? null
  const elements = useMemo(() => {
    const m = new Map((report?.elements ?? []).map((e) => [e.element, e]))
    return SOCIAL_ELEMENT_ORDER.map((el) => m.get(el)).filter((e): e is NonNullable<typeof e> => !!e)
  }, [report])

  if (q.isLoading)
    return (
      <div className="space-y-4">
        <Skeleton className="h-10 w-72" />
        <div className="grid grid-cols-12 gap-4">
          <Skeleton className="col-span-12 h-96 lg:col-span-5" />
          <Skeleton className="col-span-12 h-96 lg:col-span-7" />
        </div>
      </div>
    )
  if (q.error || !q.data)
    return (
      <div className="card">
        <ErrorState error={q.error ?? 'Not found'} onRetry={() => q.refetch()} />
      </div>
    )
  const status = q.data.status
  const canRefresh = !!account && (account.connected || (platform === 'instagram' && status.discovery.connected && !!account.handle))
  const meta = PLATFORM_META[platform]

  return (
    <div className="space-y-4">
      <Banner />
      <div className="flex flex-wrap items-center gap-3">
        <Segmented
          value={platform}
          onChange={setPlatform}
          options={SOCIAL_PLATFORMS.map((p) => {
            const r = q.data!.platforms[p]?.report
            return {
              value: p,
              icon: <PlatformIcon platform={p} className="size-3.5" />,
              label: (
                <span className="inline-flex items-center gap-1.5">
                  {PLATFORM_META[p].label}
                  {r && <span className="text-[11.5px] font-semibold text-fg-3 tabular">{r.overall.toFixed(1)}</span>}
                </span>
              ),
            }
          })}
        />
        {account && (
          <>
            <span className="text-[12.5px] text-fg-3">
              {SOURCE_LABEL[account.source] ?? account.source} · updated {ago(account.fetchedAt)}
              {account.connected && account.tokenExpiresAt ? ` · access until ${date(account.tokenExpiresAt)}` : ''}
            </span>
            <div className="ml-auto flex items-center gap-1.5">
              {canEdit && (
                <Button size="sm" icon={<RefreshCw className="size-3.5" />} loading={refresh.isPending} disabled={!canRefresh} onClick={() => refresh.mutate()} title={canRefresh ? undefined : 'Connect the account or set up Instagram look-ups to refresh'}>
                  Refresh
                </Button>
              )}
              {canEdit && (
                <Menu
                  trigger={
                    <IconButton label="More">
                      <MoreHorizontal className="size-4" />
                    </IconButton>
                  }
                  items={[
                    ...(account.connected ? [{ label: 'Disconnect (keep the data)', icon: <Unplug className="size-4" />, onSelect: () => setConfirm('disconnect') }] : []),
                    { label: 'Remove the data from ViewForge', icon: <Trash2 className="size-4" />, danger: true, onSelect: () => setConfirm('purge') },
                  ]}
                />
              )}
            </div>
          </>
        )}
      </div>

      {account?.lastError && (
        <Callout tone="warning" icon={<TriangleAlert className="size-4" />} title="Last refresh had a problem">
          {account.lastError}
        </Callout>
      )}

      {!account || !report ? (
        <>
          <Card>
            <EmptyState
              icon={<PlatformIcon platform={platform} className="size-6" />}
              title={`No ${meta.label} data for ${creator.title} yet`}
              description={`Pick one of the four ways below. ViewForge then rates the profile, bio, links, captions, hashtags, format, cadence, engagement and consistency with YouTube on the same 1-10 scale.`}
            />
          </Card>
          <DataPanel creatorId={creator.id} platform={platform} status={status} connected={false} onManual={() => setManual(true)} />
        </>
      ) : (
        <>
          <div className="grid grid-cols-12 gap-4">
            <div className="col-span-12 lg:col-span-5">
              <ProfileCard
                account={account}
                report={report}
                canEdit={canEdit}
                onRewrite={() => setRewrite({ target: 'bio', current: account.bio })}
                onEdit={() => setManual(true)}
                onElement={(el) => document.getElementById(`social-el-${el}`)?.scrollIntoView({ behavior: 'smooth', block: 'center' })}
              />
            </div>
            <div className="col-span-12 lg:col-span-7">
              <Card className="h-full">
                <CardHeader
                  title="What to fix"
                  subtitle={`${report.fixes.length} rule${report.fixes.length === 1 ? '' : 's'} not passing, most important first. Every fix links to its source.`}
                  icon={<ListChecks className="size-4" />}
                  actions={
                    report.fixes.length > 8 ? (
                      <Button size="xs" variant="ghost" onClick={() => setShowAllFixes((v) => !v)}>
                        {showAllFixes ? 'Show fewer' : `Show all ${report.fixes.length}`}
                      </Button>
                    ) : undefined
                  }
                />
                <CardBody>
                  <FixList fixes={report.fixes} limit={showAllFixes ? undefined : 8} />
                </CardBody>
              </Card>
            </div>
          </div>

          {account.insights && (
            <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
              <MetricTile label={`Reach · ${account.insights.days} days`} value={compact(account.insights.reach)} icon={<Users />} />
              <MetricTile label="Views" value={compact(account.insights.views)} icon={<Eye />} />
              <MetricTile label="Accounts engaged" value={compact(account.insights.accountsEngaged)} />
              <MetricTile label="Interactions" value={compact(account.insights.totalInteractions)} />
            </div>
          )}

          <Card>
            <CardHeader
              title="Score details"
              subtitle={
                report.topics.length
                  ? `Keywords looked for: ${report.topics.slice(0, 8).join(', ')}. Captions, hashtags and format average the latest ${report.postsScored} posts.`
                  : 'No topic keywords yet: audit the YouTube channel so captions and bios can be checked for them.'
              }
            />
            <CardBody className="grid grid-cols-1 gap-2 lg:grid-cols-2">
              {elements.map((es) => (
                <div key={es.element} id={`social-el-${es.element}`}>
                  <SocialElementBlock score={es} />
                </div>
              ))}
            </CardBody>
          </Card>

          <Card>
            <CardHeader
              title={`Posts · ${view?.posts.length ?? 0}`}
              subtitle="Per post: caption · hashtags · format. Rewrite a caption with AI, or edit it if the source did not provide it."
              actions={<ScorePill value={report.overall} showLabel />}
            />
            <PostsGrid
              posts={view?.posts ?? []}
              scores={report.posts}
              canEdit={canEdit}
              onRewrite={(p) => setRewrite({ target: 'caption', postId: p.id, current: p.caption })}
              onEdit={(p) => setEditPost(p)}
            />
          </Card>

          <DataPanel creatorId={creator.id} platform={platform} status={status} connected={account.connected} onManual={() => setManual(true)} defaultHandle={account.handle} />
        </>
      )}

      <ManualDialog open={manual} onOpenChange={setManual} creatorId={creator.id} platform={platform} account={account} />
      <PostEditDialog post={editPost} onOpenChange={(v) => !v && setEditPost(null)} creatorId={creator.id} platform={platform} />
      <RewriteDialog creatorId={creator.id} platform={platform} target={rewrite} onOpenChange={(v) => !v && setRewrite(null)} />
      <Dialog
        open={!!confirm}
        onOpenChange={(v) => !v && setConfirm(null)}
        size="sm"
        title={confirm === 'purge' ? `Remove the ${meta.label} data?` : `Disconnect ${meta.label}?`}
        description={
          confirm === 'purge'
            ? 'The profile, posts and any stored token of this account are deleted from ViewForge. Nothing changes on the app.'
            : 'The stored token is deleted (TikTok also revokes it). The profile and posts stay; connect again any time.'
        }
        footer={
          <>
            <Button variant="ghost" onClick={() => setConfirm(null)}>
              Cancel
            </Button>
            <Button variant="danger" loading={remove.isPending} onClick={() => remove.mutate(confirm === 'purge')}>
              {confirm === 'purge' ? 'Remove' : 'Disconnect'}
            </Button>
          </>
        }
      >
        <p className="text-[13px] text-fg-2">@{account?.handle}</p>
      </Dialog>
    </div>
  )
}

export default SocialTab
