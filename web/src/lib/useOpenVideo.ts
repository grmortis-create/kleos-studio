// Open a YouTube video in ViewForge from its link (unlisted links and YouTube
// Studio links work): the server reads it with the channel's login when the
// channel is connected (private videos too), else from its public page.
import { useNavigate } from 'react-router'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { api } from '@/lib/api'

export function useOpenVideo(onDone?: () => void) {
  const nav = useNavigate()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (link: string) => api.importVideo(link),
    onSuccess: (r) => {
      toast.success(`Opened “${r.video.title}”`, {
        description: r.connected
          ? 'Fix it, publish the changes, then make it public.'
          : 'Fix it here. To send the changes to YouTube, connect the channel in Settings → Publishing.',
      })
      void qc.invalidateQueries({ queryKey: ['yt-drafts'] })
      onDone?.()
      nav(`/videos/${r.video.id}`)
    },
    onError: (e: Error) => toast.error('Could not open the video', { description: e.message }),
  })
}
