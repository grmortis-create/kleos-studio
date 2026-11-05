// Live updates: one EventSource to /api/events feeds a tiny job store and
// invalidates TanStack Query caches, so every page refreshes by itself.
import { useEffect, useSyncExternalStore } from 'react'
import { QueryClient, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import type { Activity, Job } from './types'
import { api } from './api'

type Listener = () => void

class JobStore {
  private jobs = new Map<string, Job>()
  private listeners = new Set<Listener>()
  private snapshot: Job[] = []
  private waiters = new Map<string, ((j: Job) => void)[]>()

  subscribe = (l: Listener) => {
    this.listeners.add(l)
    return () => this.listeners.delete(l)
  }
  getSnapshot = () => this.snapshot

  private emit() {
    this.snapshot = [...this.jobs.values()].sort((a, b) => b.createdAt.localeCompare(a.createdAt)).slice(0, 60)
    this.listeners.forEach((l) => l())
  }

  setAll(list: Job[]) {
    for (const j of list) this.jobs.set(j.id, j)
    this.emit()
  }

  upsert(j: Job) {
    this.jobs.set(j.id, j)
    this.emit()
    if (j.status === 'done' || j.status === 'error' || j.status === 'canceled') {
      const w = this.waiters.get(j.id)
      if (w) {
        this.waiters.delete(j.id)
        w.forEach((fn) => fn(j))
      }
    }
  }

  get(id: string) {
    return this.jobs.get(id)
  }

  /** Resolves when the job finishes (done, error or canceled). */
  wait(id: string): Promise<Job> {
    const cur = this.jobs.get(id)
    if (cur && (cur.status === 'done' || cur.status === 'error' || cur.status === 'canceled')) return Promise.resolve(cur)
    return new Promise((resolve) => {
      const list = this.waiters.get(id) ?? []
      list.push(resolve)
      this.waiters.set(id, list)
      // safety net: poll in case an SSE event was missed
      const poll = async () => {
        if (!this.waiters.has(id)) return
        try {
          const j = await api.job(id)
          this.upsert(j)
        } catch {
          /* ignore */
        }
        if (this.waiters.has(id)) setTimeout(poll, 4000)
      }
      setTimeout(poll, 4000)
    })
  }
}

export const jobStore = new JobStore()

export function useJobs(): Job[] {
  return useSyncExternalStore(jobStore.subscribe, jobStore.getSnapshot)
}

export function useJob(id?: string | null): Job | undefined {
  const all = useJobs()
  return id ? all.find((j) => j.id === id) : undefined
}

export function useActiveJobs(): Job[] {
  return useJobs().filter((j) => j.status === 'queued' || j.status === 'running')
}

/** Track a job started by the UI: remember it and toast when it ends. */
export function trackJob(job: Job, opts: { success?: string; onDone?: (j: Job) => void; silent?: boolean } = {}) {
  jobStore.upsert(job)
  jobStore.wait(job.id).then((j) => {
    if (j.status === 'done') {
      if (!opts.silent) toast.success(opts.success ?? `${j.title} finished`, { description: j.message })
      opts.onDone?.(j)
    } else if (j.status === 'error') {
      toast.error(`${j.title} failed`, { description: j.error })
      opts.onDone?.(j)
    }
  })
  return job
}

function invalidateFor(qc: QueryClient, type: string, data: any) {
  switch (type) {
    case 'creator':
      qc.invalidateQueries({ queryKey: ['creators'] })
      qc.invalidateQueries({ queryKey: ['dashboard'] })
      qc.invalidateQueries({ queryKey: ['leads'] })
      if (data?.id) {
        qc.invalidateQueries({ queryKey: ['creator', data.id] })
        qc.invalidateQueries({ queryKey: ['creator-videos', data.id] })
        qc.invalidateQueries({ queryKey: ['creator-links', data.id] })
        qc.invalidateQueries({ queryKey: ['creator-history', data.id] })
        qc.invalidateQueries({ queryKey: ['creator-keywords', data.id] })
      }
      qc.invalidateQueries({ queryKey: ['video'] })
      break
    case 'video':
      qc.invalidateQueries({ queryKey: ['video', data?.id] })
      break
    case 'suggestion':
      qc.invalidateQueries({ queryKey: ['suggestions'] })
      if (data?.videoId) qc.invalidateQueries({ queryKey: ['video', data.videoId] })
      qc.invalidateQueries({ queryKey: ['arena'] })
      break
    case 'lead':
      qc.invalidateQueries({ queryKey: ['leads'] })
      qc.invalidateQueries({ queryKey: ['discovery-run'] })
      break
    case 'clips':
      qc.invalidateQueries({ queryKey: ['clip-jobs'] })
      break
    case 'update':
      qc.setQueryData(['update'], data)
      break
    case 'brief':
      qc.invalidateQueries({ queryKey: ['briefs'] })
      if (data?.id) qc.invalidateQueries({ queryKey: ['brief', data.id] })
      break
    case 'activity':
      qc.setQueryData<Activity[]>(['activity'], (old) => (old ? [data as Activity, ...old].slice(0, 100) : old))
      qc.invalidateQueries({ queryKey: ['activity'] })
      break
  }
}

// The server version this page was loaded with. A different version in a
// later "hello" means the studio was updated and restarted in the background.
let pageVersion = ''
let reloadShown = false

function onHello(data: string) {
  let v = ''
  try {
    v = (JSON.parse(data) as { version?: string }).version ?? ''
  } catch {
    return
  }
  if (!v) return
  if (!pageVersion) {
    pageVersion = v
    return
  }
  if (v !== pageVersion && !reloadShown) {
    reloadShown = true
    toast.success(`ViewForge was updated to ${v}`, {
      description: 'Reload the page to use the new version.',
      duration: Infinity,
      action: { label: 'Reload', onClick: () => window.location.reload() },
    })
  }
}

/** Mount once (in the app shell). */
export function useLiveEvents() {
  const qc = useQueryClient()
  useEffect(() => {
    let es: EventSource | null = null
    let closed = false
    let retry = 1000
    api.jobs(40).then((list) => jobStore.setAll(list)).catch(() => {})
    const connect = () => {
      if (closed) return
      es = new EventSource('/api/events')
      es.addEventListener('hello', (e) => {
        retry = 1000
        onHello((e as MessageEvent).data)
      })
      es.addEventListener('job', (e) => {
        const j = JSON.parse((e as MessageEvent).data) as Job
        const prev = jobStore.get(j.id)
        jobStore.upsert(j)
        if (prev?.status !== j.status && (j.status === 'done' || j.status === 'error')) {
          qc.invalidateQueries({ queryKey: ['jobs'] })
          if (j.creatorId) {
            invalidateFor(qc, 'creator', { id: j.creatorId })
          }
          if (j.videoId) invalidateFor(qc, 'video', { id: j.videoId })
          if (j.type === 'discovery') invalidateFor(qc, 'lead', {})
          if (j.type === 'ai' || j.type === 'thumbgen') invalidateFor(qc, 'suggestion', { videoId: j.videoId })
          if (j.type === 'clips') invalidateFor(qc, 'clips', {})
          if (j.type === 'sponsors') qc.invalidateQueries({ queryKey: ['brands'] })
          if (j.type === 'pitch_page') qc.invalidateQueries({ queryKey: ['pitch-pages'] })
          if (j.type === 'social' && j.creatorId) qc.invalidateQueries({ queryKey: ['creator-social', j.creatorId] })
          if (j.type === 'clipengine') {
            qc.invalidateQueries({ queryKey: ['clipengine'] })
            qc.invalidateQueries({ queryKey: ['clips-status'] })
          }
          if (j.type === 'brief') invalidateFor(qc, 'brief', {})
          if (j.type === 'review') invalidateFor(qc, 'creator', { id: j.creatorId })
        }
      })
      for (const t of ['creator', 'video', 'suggestion', 'lead', 'clips', 'activity', 'brief', 'update']) {
        es.addEventListener(t, (e) => invalidateFor(qc, t, JSON.parse((e as MessageEvent).data)))
      }
      es.onerror = () => {
        es?.close()
        if (!closed) {
          setTimeout(connect, retry)
          retry = Math.min(retry * 2, 15000)
        }
      }
    }
    connect()
    return () => {
      closed = true
      es?.close()
    }
  }, [qc])
}
