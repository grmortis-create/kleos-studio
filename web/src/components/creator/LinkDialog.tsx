// The private link of a creator: the creator app online, on any phone or PC.
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Globe, RefreshCw, Trash2 } from 'lucide-react'
import { api } from '@/lib/api'
import { ago } from '@/lib/format'
import type { Creator } from '@/lib/types'
import { Button, CopyButton, Dialog, Skeleton } from '@/components/ui'

/** The button on the creator page. */
export function LinkButton({ creator }: { creator: Creator }) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <Button size="sm" variant="secondary" icon={<Globe className="size-3.5" />} onClick={() => setOpen(true)}>
        Private link
      </Button>
      <LinkDialog creator={creator} open={open} onOpenChange={setOpen} />
    </>
  )
}

export function messageFor(c: { title: string; language?: string }, url: string) {
  if (c.language === 'en') {
    return `Hi ${c.title}! This is your private page with the numbers of your channel, the alerts and the changes that we make:\n${url}\n\nAdd it to your Home Screen, and it opens like an app:\n- iPhone: open it in Safari, tap Share, then "Add to Home Screen".\n- Android: open it in Chrome, tap the ⋮ menu, then "Add to Home screen".\n\nThe link is personal, so do not share it. The page updates every day.`
  }
  return `Γεια σου ${c.title}! Αυτή είναι η προσωπική σου σελίδα με τα στατιστικά του καναλιού, τις ειδοποιήσεις και τις αλλαγές που κάνουμε:\n${url}\n\nΒάλ' την στην αρχική οθόνη για να ανοίγει σαν εφαρμογή:\n- iPhone: άνοιξέ την με το Safari, πάτησε «Κοινή χρήση» και μετά «Προσθήκη στην οθόνη Αφετηρίας».\n- Android: άνοιξέ την με το Chrome, πάτησε το μενού ⋮ και μετά «Προσθήκη στην αρχική οθόνη».\n\nΟ σύνδεσμος είναι προσωπικός, μην τον δίνεις σε άλλους. Η σελίδα ενημερώνεται κάθε μέρα.`
}

export function LinkDialog({ creator: c, open, onOpenChange }: { creator: Creator; open: boolean; onOpenChange: (v: boolean) => void }) {
  const qc = useQueryClient()
  const [sure, setSure] = useState(false)
  const key = ['creator-link', c.id]
  const q = useQuery({ queryKey: key, queryFn: () => api.creatorLink(c.id), enabled: open })
  const publish = useMutation({
    mutationFn: () => api.publishCreatorLink(c.id),
    onSuccess: (d) => {
      qc.setQueryData(key, d)
      toast.success('The page is online and up to date')
    },
    onError: (e: Error) => toast.error('Could not update the page', { description: e.message }),
  })
  const remove = useMutation({
    mutationFn: () => api.deleteCreatorLink(c.id),
    onSuccess: (d) => {
      qc.setQueryData(key, d)
      setSure(false)
      toast.success('Link cancelled. The old address no longer works.')
    },
    onError: (e: Error) => toast.error('Could not cancel the link', { description: e.message }),
  })
  const d = q.data
  const message = useMemo(() => (d?.url ? messageFor(c, d.url) : ''), [c, d?.url])
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title="Private link for the creator"
      description="The creator opens this link on any phone or PC. ViewForge encrypts the page, and the online service cannot read it. The page updates every day while this PC is on, and right after each publish."
    >
      {q.isLoading || !d ? (
        <Skeleton className="h-32" />
      ) : !d.configured ? (
        <p className="text-[13px] text-fg-2">
          The online service is not set up on this PC. Open{' '}
          <Link to="/settings?tab=publishing" className="font-medium text-accent hover:underline">
            Settings → Publishing
          </Link>{' '}
          and fill in “Private links for creators”.
        </p>
      ) : !d.url ? (
        <div className="space-y-3">
          <p className="text-[13px] text-fg-2">
            This makes the page of {c.title} available online for anyone who has the link. Give the link only to the creator. Tell the creator about it first: the privacy page explains it.
          </p>
          <Button variant="brand" loading={publish.isPending} onClick={() => publish.mutate()}>
            Make the private link
          </Button>
        </div>
      ) : (
        <div className="space-y-3">
          <div className="break-all rounded-xl border border-line bg-surface-2 p-3 font-mono text-[12px] text-fg-2">{d.url}</div>
          <div className="flex flex-wrap items-center gap-2">
            <CopyButton text={d.url} size="sm" label="Copy link" />
            <CopyButton text={message} size="sm" label="Copy message for the creator" />
            <a href={d.url} target="_blank" rel="noreferrer">
              <Button size="sm" variant="secondary">
                Open
              </Button>
            </a>
          </div>
          <p className="text-[12.5px] text-fg-3">
            {d.publishedAt ? `Last update: ${ago(d.publishedAt)}.` : 'The page is not online now.'} {d.error && <span className="text-critical-text">{d.error}</span>}
          </p>
          <div className="flex flex-wrap items-center gap-2 border-t border-line pt-3">
            <Button size="sm" variant="secondary" icon={<RefreshCw className="size-3.5" />} loading={publish.isPending} onClick={() => publish.mutate()}>
              Update now
            </Button>
            {sure ? (
              <>
                <span className="text-[12.5px] text-fg-2">The old address stops working. Are you sure?</span>
                <Button size="sm" variant="danger" loading={remove.isPending} onClick={() => remove.mutate()}>
                  Yes, cancel the link
                </Button>
                <Button size="sm" variant="ghost" onClick={() => setSure(false)}>
                  No
                </Button>
              </>
            ) : (
              <Button size="sm" variant="ghost" icon={<Trash2 className="size-3.5" />} onClick={() => setSure(true)}>
                Cancel the link
              </Button>
            )}
          </div>
        </div>
      )}
    </Dialog>
  )
}
