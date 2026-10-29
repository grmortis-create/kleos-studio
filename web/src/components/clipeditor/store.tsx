// Editor state: the draft with undo/redo history, what the engine will make
// of it (cuts, time map, caption words), selection, and the shared player.
import { createContext, useCallback, useContext, useEffect, useMemo, useReducer, useRef, useState, useSyncExternalStore, type ReactNode, type RefObject } from 'react'
import {
  canonDraft,
  draftFromState,
  effectiveCuts,
  keepRanges,
  outputWords,
  TimeMap,
  validateDraft,
  type CaptionPreset,
  type Cut,
  type Draft,
  type EditState,
  type EngineProject,
  type OutWord,
  type WordIndex,
} from '@/lib/clipeditor'
import { buildGroups, effectiveStyle, type CapGroup } from './captions'
import { Player } from './player'
import type { CaptionStyle } from '@/lib/clipeditor'

const MAX_HISTORY = 200
const COALESCE_MS = 700

interface History {
  past: Draft[]
  present: Draft
  future: Draft[]
  key?: string
  at: number
}

type Action =
  | { type: 'update'; fn: (d: Draft) => Draft; coalesce?: string }
  | { type: 'undo' }
  | { type: 'redo' }
  | { type: 'reset'; draft: Draft; keepHistory?: boolean }

function reducer(h: History, a: Action): History {
  switch (a.type) {
    case 'update': {
      const next = a.fn(h.present)
      if (next === h.present) return h
      const now = Date.now()
      if (a.coalesce && h.key === a.coalesce && now - h.at < COALESCE_MS) return { ...h, present: next, future: [], at: now }
      return { past: [...h.past, h.present].slice(-MAX_HISTORY), present: next, future: [], key: a.coalesce, at: now }
    }
    case 'undo':
      if (!h.past.length) return h
      return { past: h.past.slice(0, -1), present: h.past[h.past.length - 1], future: [h.present, ...h.future].slice(0, MAX_HISTORY), at: 0 }
    case 'redo':
      if (!h.future.length) return h
      return { past: [...h.past, h.present].slice(-MAX_HISTORY), present: h.future[0], future: h.future.slice(1), at: 0 }
    case 'reset':
      return a.keepHistory ? { past: [...h.past, h.present].slice(-MAX_HISTORY), present: a.draft, future: [], at: 0 } : { past: [], present: a.draft, future: [], at: 0 }
  }
}

export type CutReason = 'user' | 'filler' | 'silence'

export interface Derived {
  cuts: Cut[]
  keeps: [number, number][]
  tm: TimeMap
  outWords: OutWord[]
  duration: number
  errors: Record<string, string>
  dirty: boolean
  canon: string
  /** Transcript word i → why it is cut (its middle sits in a cut). */
  removed: Map<number, CutReason>
  preset: CaptionPreset | undefined
  style: CaptionStyle
  groups: CapGroup[]
}

export interface Selection {
  /** Inclusive positions in wi.words. */
  words: [number, number] | null
  /** Selected keyframe: track (0 single/top, 1 bottom) and index. */
  kf: { track: number; idx: number } | null
  /** Selected raw user cut (index into draft.user_cuts). */
  cut: number | null
}

export interface EditorApi {
  clipId: string
  project: EngineProject
  wi: WordIndex
  base: EditState
  baseDraft: Draft
  draft: Draft
  derived: Derived
  player: Player
  update: (fn: (d: Draft) => Draft, coalesce?: string) => void
  undo: () => void
  redo: () => void
  reset: (d: Draft, keepHistory?: boolean) => void
  canUndo: boolean
  canRedo: boolean
  sel: Selection
  setSel: (s: Partial<Selection>) => void
  /** Engine validation errors (field → message) from the last render request. */
  serverErrors: Record<string, string>
  setServerErrors: (e: Record<string, string>) => void
  /** A crop box being dragged (track → box), shown live before it is committed. */
  dragRef: RefObject<Partial<Record<number, [number, number, number, number]>>>
  /** Cache-buster for the editor media (changes when the media window moves). */
  mediaKey: string
  /** Track shown in the split editor (0 top, 1 bottom). */
  splitTrack: number
  setSplitTrack: (n: number) => void
}

const Ctx = createContext<EditorApi | null>(null)

export function useEditor(): EditorApi {
  const v = useContext(Ctx)
  if (!v) throw new Error('useEditor outside EditorProvider')
  return v
}

/** Re-renders on play / pause / seek and ~8x a second while playing. */
export function usePlayerStatus() {
  const { player } = useEditor()
  useSyncExternalStore(player.subscribe, player.getStatus)
  return { playing: player.playing, src: player.src, out: player.out, mode: player.mode, loop: player.loop }
}

export function EditorProvider({
  clipId,
  project,
  wi,
  initialDraft,
  children,
}: {
  clipId: string
  project: EngineProject
  wi: WordIndex
  initialDraft: Draft
  children: ReactNode
}) {
  const base = project.edit
  const baseDraft = useMemo(() => draftFromState(base, wi), [base, wi])
  const [hist, dispatch] = useReducer(reducer, undefined, () => ({ past: [], present: initialDraft, future: [], at: 0 }))
  const draft = hist.present
  const [sel, setSelState] = useState<Selection>({ words: null, kf: null, cut: null })
  const [serverErrors, setServerErrors] = useState<Record<string, string>>({})
  const [splitTrack, setSplitTrack] = useState(0)
  const dragRef = useRef<Partial<Record<number, [number, number, number, number]>>>({})
  const playerRef = useRef<Player | null>(null)
  if (!playerRef.current) playerRef.current = new Player()
  const player = playerRef.current

  const baseCanon = useMemo(() => canonDraft(baseDraft), [baseDraft])
  const derived = useMemo<Derived>(() => {
    const cuts = effectiveCuts(draft, base, wi)
    const keeps = keepRanges(draft.start_sec, draft.end_sec, cuts)
    const tm = new TimeMap(keeps, draft.speed)
    const outWords = outputWords(draft, wi.words, tm)
    const errors = validateDraft(draft, tm, project.limits, project.source.duration)
    const canon = canonDraft(draft)
    const removed = new Map<number, CutReason>()
    for (const w of wi.words) {
      if (w.end <= draft.start_sec || w.start >= draft.end_sec) continue
      const m = (w.start + w.end) / 2
      const c = cuts.find((c) => m >= c.start && m <= c.end)
      if (c) removed.set(w.i, c.kind)
    }
    const preset = project.caption_presets.find((p) => p.id === draft.captions.preset) ?? project.caption_presets[0]
    const style = effectiveStyle(preset?.style, draft.captions)
    const groups = buildGroups(outWords, style, draft.speed)
    return { cuts, keeps, tm, outWords, duration: tm.duration, errors, dirty: canon !== baseCanon, canon, removed, preset, style, groups }
  }, [draft, base, wi, project, baseCanon])

  useEffect(() => {
    player.setModel({
      tm: derived.tm,
      start: draft.start_sec,
      end: draft.end_sec,
      proxyStart: project.proxy.start_sec,
      proxyEnd: project.proxy.end_sec,
      speed: draft.speed,
    })
  }, [player, derived.tm, draft.start_sec, draft.end_sec, draft.speed, project.proxy.start_sec, project.proxy.end_sec])

  useEffect(() => {
    player.start()
    return () => player.stop()
  }, [player])

  const update = useCallback((fn: (d: Draft) => Draft, coalesce?: string) => dispatch({ type: 'update', fn, coalesce }), [])
  const undo = useCallback(() => dispatch({ type: 'undo' }), [])
  const redo = useCallback(() => dispatch({ type: 'redo' }), [])
  const reset = useCallback((d: Draft, keepHistory?: boolean) => dispatch({ type: 'reset', draft: d, keepHistory }), [])
  const setSel = useCallback((s: Partial<Selection>) => setSelState((p) => ({ ...p, ...s })), [])

  // a server error disappears once its field changes
  const lastCanon = useRef(derived.canon)
  useEffect(() => {
    if (lastCanon.current !== derived.canon && Object.keys(serverErrors).length) setServerErrors({})
    lastCanon.current = derived.canon
  }, [derived.canon, serverErrors])

  const mediaKey = `${project.proxy.start_sec}-${project.proxy.end_sec}`

  const api: EditorApi = {
    clipId,
    project,
    wi,
    base,
    baseDraft,
    draft,
    derived,
    player,
    update,
    undo,
    redo,
    reset,
    canUndo: hist.past.length > 0,
    canRedo: hist.future.length > 0,
    sel,
    setSel,
    serverErrors,
    setServerErrors,
    dragRef,
    mediaKey,
    splitTrack,
    setSplitTrack,
  }
  return <Ctx.Provider value={api}>{children}</Ctx.Provider>
}

/** The error for a field (engine's first, then the client check). */
export function useFieldError(...fields: string[]): string | undefined {
  const { serverErrors, derived } = useEditor()
  for (const f of fields) {
    const s = Object.entries(serverErrors).find(([k]) => k === f || k.startsWith(`${f}.`) || k.startsWith(`${f}[`))
    if (s) return s[1]
  }
  for (const f of fields) if (derived.errors[f]) return derived.errors[f]
  return undefined
}
