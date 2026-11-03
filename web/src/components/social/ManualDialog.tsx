// Manual entry: profile fields of an Instagram / TikTok account, and one post
// (new or existing) with caption and counts.
import { useEffect, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { socialApi, type AccountType, type SocialAccount, type SocialPatch, type SocialPlatform, type SocialPost, type SocialPostEdit } from '@/lib/social'
import { Button, Dialog, Field, Input, Select, Switch, Textarea } from '@/components/ui'
import { CharCount, PLATFORM_META } from './shared'

const BIO_LIMIT: Record<SocialPlatform, number> = { instagram: 150, tiktok: 80 }
const CAPTION_LIMIT: Record<SocialPlatform, number> = { instagram: 2200, tiktok: 2200 }

function numOrUndef(s: string): number | undefined {
  const t = s.replace(/[\s,.]/g, '')
  if (!t) return undefined
  const n = Number(t)
  return Number.isFinite(n) && n >= 0 ? Math.round(n) : undefined
}

export function ManualDialog({
  open,
  onOpenChange,
  creatorId,
  platform,
  account,
}: {
  open: boolean
  onOpenChange: (v: boolean) => void
  creatorId: number
  platform: SocialPlatform
  account: SocialAccount | null
}) {
  const qc = useQueryClient()
  const [f, setF] = useState({ handle: '', displayName: '', bio: '', website: '', followers: '', following: '', postsCount: '', accountType: '' as AccountType, hasPhoto: false })
  const [caption, setCaption] = useState('')
  useEffect(() => {
    if (!open) return
    const a = account
    setF({
      handle: a?.handle ?? '',
      displayName: a?.displayName ?? '',
      bio: a?.bio ?? '',
      website: a?.website ?? '',
      followers: a?.followers ? String(a.followers) : '',
      following: a?.following ? String(a.following) : '',
      postsCount: a?.posts ? String(a.posts) : '',
      accountType: (a?.accountType ?? '') as AccountType,
      hasPhoto: !!(a?.avatarUrl || a?.hasPhoto),
    })
    setCaption('')
  }, [open, account])

  const save = useMutation({
    mutationFn: () => {
      const body: SocialPatch = {
        handle: f.handle,
        displayName: f.displayName,
        bio: f.bio,
        website: f.website,
        accountType: f.accountType,
        hasPhoto: f.hasPhoto,
      }
      const fol = numOrUndef(f.followers)
      if (fol !== undefined) body.followers = fol
      const fing = numOrUndef(f.following)
      if (fing !== undefined) body.following = fing
      const pc = numOrUndef(f.postsCount)
      if (pc !== undefined) body.postsCount = pc
      if (caption.trim()) body.posts = [{ caption: caption.trim(), kind: platform === 'tiktok' ? 'video' : 'reel' }]
      return socialApi.patch(creatorId, platform, body)
    },
    onSuccess: (p) => {
      qc.setQueryData(['creator-social', creatorId], p)
      toast.success(`${PLATFORM_META[platform].label} profile saved`, { description: 'Re-scored with the rubric.' })
      onOpenChange(false)
    },
    onError: (e: Error) => toast.error('Could not save', { description: e.message }),
  })

  const set = (patch: Partial<typeof f>) => setF((cur) => ({ ...cur, ...patch }))
  const limit = BIO_LIMIT[platform]
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={`Enter ${PLATFORM_META[platform].label} data manually`}
      description="Copy what the profile shows. Connected, looked-up or imported data replaces these values on the next refresh."
      footer={
        <>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button variant="primary" loading={save.isPending} disabled={!f.handle.trim()} onClick={() => save.mutate()}>
            Save and score
          </Button>
        </>
      }
    >
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        <Field label="Username" hint="Without @">
          <Input value={f.handle} onChange={(e) => set({ handle: e.target.value })} placeholder="maria.cooks" spellCheck={false} disabled={account?.connected} />
        </Field>
        <Field label={platform === 'tiktok' ? 'Nickname' : 'Name'} right={<CharCount value={f.displayName} limit={platform === 'tiktok' ? 30 : 64} />}>
          <Input value={f.displayName} onChange={(e) => set({ displayName: e.target.value })} placeholder="Maria | Συνταγές" />
        </Field>
        <Field label="Bio" right={<CharCount value={f.bio} limit={limit} />} className="md:col-span-2">
          <Textarea value={f.bio} onChange={(e) => set({ bio: e.target.value })} rows={3} placeholder="What the account is about + a call to action" />
        </Field>
        <Field label="Link in bio" hint={platform === 'tiktok' ? 'The website field (needs 1,000 followers or a business account)' : 'The first link of the profile'}>
          <Input value={f.website} onChange={(e) => set({ website: e.target.value })} placeholder="https://www.youtube.com/@…" spellCheck={false} />
        </Field>
        <Field label="Account type">
          <Select
            value={f.accountType || 'unknown'}
            onChange={(v) => set({ accountType: (v === 'unknown' ? '' : v) as AccountType })}
            options={[
              { value: 'unknown', label: 'Unknown' },
              { value: 'creator', label: 'Creator' },
              { value: 'business', label: 'Business' },
              { value: 'personal', label: 'Personal' },
            ]}
          />
        </Field>
        <div className="grid grid-cols-3 gap-3 md:col-span-2">
          <Field label="Followers">
            <Input inputMode="numeric" value={f.followers} onChange={(e) => set({ followers: e.target.value })} placeholder="12,400" />
          </Field>
          <Field label="Following">
            <Input inputMode="numeric" value={f.following} onChange={(e) => set({ following: e.target.value })} />
          </Field>
          <Field label="Posts">
            <Input inputMode="numeric" value={f.postsCount} onChange={(e) => set({ postsCount: e.target.value })} />
          </Field>
        </div>
        <Switch checked={f.hasPhoto} onChange={(v) => set({ hasPhoto: v })} label="Has a profile photo" className="md:col-span-2" />
        <Field
          label="Add a post caption (optional)"
          hint="Paste the caption of a recent post to score it; add more posts one at a time, or import the data export for all of them."
          right={<CharCount value={caption} limit={CAPTION_LIMIT[platform]} />}
          className="md:col-span-2"
        >
          <Textarea value={caption} onChange={(e) => setCaption(e.target.value)} rows={4} />
        </Field>
      </div>
    </Dialog>
  )
}

/** Edit the caption and the public counts of one post. */
export function PostEditDialog({
  post,
  onOpenChange,
  creatorId,
  platform,
}: {
  post: SocialPost | null
  onOpenChange: (v: boolean) => void
  creatorId: number
  platform: SocialPlatform
}) {
  const qc = useQueryClient()
  const [caption, setCaption] = useState('')
  const [likes, setLikes] = useState('')
  const [comments, setComments] = useState('')
  const [views, setViews] = useState('')
  useEffect(() => {
    setCaption(post?.caption ?? '')
    setLikes(post?.hasCounts ? String(post.likes) : '')
    setComments(post?.hasCounts ? String(post.comments) : '')
    setViews(post?.hasCounts && post.views ? String(post.views) : '')
  }, [post])
  const save = useMutation({
    mutationFn: () => {
      const e: SocialPostEdit = { id: post!.id, caption }
      const l = numOrUndef(likes)
      const c = numOrUndef(comments)
      const v = numOrUndef(views)
      if (l !== undefined) e.likes = l
      if (c !== undefined) e.comments = c
      if (v !== undefined) e.views = v
      return socialApi.patch(creatorId, platform, { posts: [e] })
    },
    onSuccess: (p) => {
      qc.setQueryData(['creator-social', creatorId], p)
      toast.success('Post saved and re-scored')
      onOpenChange(false)
    },
    onError: (e: Error) => toast.error('Could not save the post', { description: e.message }),
  })
  const del = useMutation({
    mutationFn: () => socialApi.patch(creatorId, platform, { deletePosts: [post!.id] }),
    onSuccess: (p) => {
      qc.setQueryData(['creator-social', creatorId], p)
      toast.success('Post removed from ViewForge')
      onOpenChange(false)
    },
    onError: (e: Error) => toast.error('Could not remove the post', { description: e.message }),
  })
  return (
    <Dialog
      open={!!post}
      onOpenChange={onOpenChange}
      size="lg"
      title="Edit post"
      description="Changes stay in ViewForge (nothing is posted to the app). A later refresh replaces them with the app's data."
      footer={
        <>
          <Button variant="ghost" className="mr-auto text-critical-text" loading={del.isPending} onClick={() => del.mutate()}>
            Remove from ViewForge
          </Button>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button variant="primary" loading={save.isPending} onClick={() => save.mutate()}>
            Save and score
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <Field label="Caption" right={<CharCount value={caption} limit={CAPTION_LIMIT[platform]} />}>
          <Textarea value={caption} onChange={(e) => setCaption(e.target.value)} rows={7} />
        </Field>
        <div className="grid grid-cols-3 gap-3">
          <Field label="Likes">
            <Input inputMode="numeric" value={likes} onChange={(e) => setLikes(e.target.value)} />
          </Field>
          <Field label="Comments">
            <Input inputMode="numeric" value={comments} onChange={(e) => setComments(e.target.value)} />
          </Field>
          <Field label="Views">
            <Input inputMode="numeric" value={views} onChange={(e) => setViews(e.target.value)} />
          </Field>
        </div>
      </div>
    </Dialog>
  )
}
