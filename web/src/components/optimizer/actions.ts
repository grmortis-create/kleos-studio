// Mutations shared by several optimizer components.
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import type { Suggestion, SuggestionStatus } from '@/lib/types'
import { useOptimizer } from './context'

/** Use a generated image as the video's thumbnail (record it, optionally publish). */
export function useApplyImage(videoId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: { suggestionId: number; imageIndex: number; publish: boolean }) =>
      api.applySuggestion(v.suggestionId, { fields: ['thumbnail'], imageIndex: v.imageIndex, publish: v.publish }),
    onSuccess: (r) => {
      toast.success(r.published ? 'Thumbnail published to YouTube' : 'Thumbnail marked as applied', {
        description: r.published ? 'The video refreshes in a few seconds.' : 'Upload it in YouTube Studio if you have not yet.',
      })
      qc.invalidateQueries({ queryKey: ['video', videoId] })
      qc.invalidateQueries({ queryKey: ['suggestions'] })
    },
    onError: (e: Error) => toast.error('Could not apply the thumbnail', { description: e.message }),
  })
}

/** Patch a suggestion (rating / status) with an optimistic cache update. */
export function usePatchSuggestion(videoId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: { id: number; rating?: number; status?: SuggestionStatus }) => api.patchSuggestion(v.id, { rating: v.rating, status: v.status }),
    onMutate: async (v) => {
      const patch = (list: Suggestion[] | undefined) =>
        list?.map((s) => (s.id === v.id ? { ...s, ...(v.rating !== undefined ? { rating: v.rating } : {}), ...(v.status ? { status: v.status } : {}) } : s))
      qc.setQueriesData<Suggestion[]>({ queryKey: ['suggestions'] }, (old) => (Array.isArray(old) ? patch(old) : old))
      qc.setQueryData(['video', videoId], (old: unknown) => {
        if (!old || typeof old !== 'object') return old
        const d = old as { suggestions?: Suggestion[] | null }
        return { ...d, suggestions: patch(d.suggestions ?? undefined) ?? d.suggestions }
      })
    },
    onError: (e: Error) => {
      toast.error('Could not update the suggestion', { description: e.message })
      qc.invalidateQueries({ queryKey: ['suggestions'] })
      qc.invalidateQueries({ queryKey: ['video', videoId] })
    },
  })
}

/**
 * Use the current candidate thumbnail: an uploaded image is stored first
 * (1280×720 JPEG in the media folder), then recorded (`publish: false`) or
 * sent to YouTube. Generated images go through their suggestion.
 */
export function useChooseCandidate() {
  const { video, storeCandidate, setCandidate } = useOptimizer()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async ({ publish }: { publish: boolean }) => {
      const c = await storeCandidate()
      if (!c) throw new Error('There is no candidate thumbnail')
      if (c.source === 'generated' && c.suggestionId !== undefined) {
        const r = await api.applySuggestion(c.suggestionId, { fields: ['thumbnail'], imageIndex: c.imageIndex ?? 0, publish })
        return { ...r, src: c.src }
      }
      if (!c.file) throw new Error('The image could not be stored')
      const r = await api.publish(video.id, { image: c.file, publish })
      return { ...r, src: c.src }
    },
    onSuccess: (r) => {
      toast.success(r.published ? 'Thumbnail published to YouTube' : 'Thumbnail marked as chosen', {
        description: r.published ? 'The video refreshes in a few seconds.' : 'Recorded in the change history. Upload it in YouTube Studio if you publish by hand.',
      })
      if (r.published) setCandidate(null)
      qc.invalidateQueries({ queryKey: ['video', video.id] })
      qc.invalidateQueries({ queryKey: ['suggestions'] })
    },
    onError: (e: Error) => toast.error('Could not use the thumbnail', { description: e.message }),
  })
}
