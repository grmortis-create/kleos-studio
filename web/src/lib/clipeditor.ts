// Shorts editor: types of the built-in clip engine's editor API (engine 1.1,
// clipengine/README.md "Editor API") and the engine's own edit math ported
// 1:1 from clipengine/app/services/editor.py, so the live preview, the time
// map and the output duration match what a render produces.
import { api } from './api'

// ---------------------------------------------------------------------------
// Engine types
// ---------------------------------------------------------------------------

export type Layout = 'auto' | 'single' | 'split' | 'fit'
export type Ease = 'linear' | 'ease_in_out' | 'hold'
export type CutKind = 'user' | 'filler' | 'silence'

export interface Keyframe {
  t: number
  x: number
  y: number
  w: number
  h: number
  ease: Ease
}

export type SplitTracks = [Keyframe[], Keyframe[]]

export interface Cut {
  start: number
  end: number
  kind: CutKind
}

export interface Word {
  i: number
  word: string
  start: number
  end: number
}

export interface CaptionState {
  enabled: boolean
  preset: string
  position: number | null
  scale: number
  max_words_per_line: number | null
  uppercase: boolean | null
  highlight_color: string | null
  emoji_free: boolean
  word_edits: Record<string, string>
}

export interface TitleCard {
  enabled: boolean
  text: string
}

export interface HookText {
  enabled: boolean
  text: string
  start_sec: number
  end_sec: number
  position: number
}

export interface EditState {
  version?: number
  start_sec: number
  end_sec: number
  cuts: Cut[]
  remove_fillers: boolean
  tighten_silences: { enabled: boolean; max_pause_sec: number | null }
  speed: number
  layout: Layout
  crop_keyframes: Keyframe[] | null
  split_keyframes: SplitTracks | null
  captions: CaptionState
  title_card: TitleCard
  hook_text: HookText
}

/** clip_engine.config.CaptionStyle (sizes in 1080x1920 output pixels). */
export interface CaptionStyle {
  font_name: string
  font_size: number
  bold: boolean
  italic: boolean
  uppercase: boolean
  letter_spacing: number
  position: 'top' | 'center' | 'bottom'
  alignment: 'left' | 'center' | 'right'
  max_words_per_line: number
  word_by_word_highlight: boolean
  primary_color: string
  highlight_color: string
  outline_color: string
  outline_width: number
  shadow_color: string
  shadow_opacity: number
  shadow_blur: number
  shadow_offset: number
  shadow_spread: number
  future_words: 'show' | 'dim' | 'hide'
  dim_opacity: number
  entrance_pop: boolean
  karaoke_fill: boolean
  color_transition: boolean
  highlight_box_color: string | null
  highlight_box_padding: number
  glow_color: string | null
  glow_opacity: number
  glow_radius: number
  glow_blur: number
  glow_active_only: boolean
  line_box_color: string | null
  line_box_opacity: number
  line_box_padding: number
  emphasis_color: string | null
}

export interface CaptionPreset {
  id: string
  name: string
  description: string
  preview_colors: { primary: string; highlight: string }
  style: Partial<CaptionStyle>
}

export interface Shot {
  start: number
  end: number
  layout: string
  source?: string
  people?: number[][] | null
  cam_box?: number[] | null
  screen_box?: number[] | null
  content_box?: number[] | null
  views?: { t: number; panels: number[][] }[] | null
}

export interface Version {
  id: number
  kind: 'auto' | 'polish' | 'edit' | 'preview' | 'legacy' | string
  preview: boolean
  created_at: string
  summary: string
  duration_sec?: number
  variants: string[]
  window?: [number, number]
  size_bytes?: Record<string, number>
}

export interface FilmstripLayout {
  url: string
  count: number
  columns: number
  rows: number
  tile_width: number
  tile_height: number
  times: number[]
  start_sec?: number
  end_sec?: number
}

export interface EngineLimits {
  min_duration_sec: number
  max_duration_sec: number
  min_output_sec: number
  speed: [number, number]
  caption_scale: [number, number]
  max_words_per_line: [number, number]
  max_pause_sec: [number, number]
  max_keyframes: number
  title_chars: number
  hook_chars: number
  word_chars: number
  single_box_aspect: number
  split_box_aspect: number
  aspect_tolerance: number
}

export interface EngineProject {
  clip: {
    id: number
    title: string
    caption?: string
    hashtags?: string[]
    score?: number
    status?: string
    aspect?: string
    start_sec: number
    end_sec: number
    current_version: number | null
  }
  source: {
    duration: number
    width: number
    height: number
    fps: number
    has_audio: boolean
    available: boolean
    url?: string
    offset_sec: number
    kind: string
  }
  proxy: { url: string; start_sec: number; end_sec: number; height: number; ready: boolean }
  edit: EditState
  edit_map: { keeps: [number, number, number][]; speed: number; duration_sec: number }
  transcript: {
    start_sec: number
    end_sec: number
    language?: string
    segments: { start: number; end: number; text: string }[]
    words: Word[]
  }
  fillers: Word[]
  silences: { start: number; end: number; duration: number }[]
  captions: { words: (Word & { src_start: number; src_end: number; edited?: boolean })[]; edits: Record<string, string> }
  analysis: { ranges: [number, number][]; shots: Shot[]; faces: [number, number[][]][] }
  suggested: { single: Keyframe[]; split: SplitTracks }
  caption_presets: CaptionPreset[]
  layouts: { id: Layout; name: string; description: string }[]
  eases: Ease[]
  versions: Version[]
  features: Record<string, unknown> | null
  cut: Record<string, unknown> | null
  waveform: { url: string; interval_sec: number }
  filmstrip: FilmstripLayout
  limits: EngineLimits
}

export interface Waveform {
  start_sec: number
  end_sec: number
  interval_sec: number
  count: number
  peaks: number[]
}

export type EngineJobStatus = 'queued' | 'running' | 'succeeded' | 'failed' | 'cancelled'

export interface EngineJob {
  job: {
    id: number
    type: string
    status: EngineJobStatus
    progress: number
    current_stage?: string | null
    error?: string | null
    result?: { clips?: number[]; clip_id?: number; version?: number; preview?: boolean; duration_sec?: number } | null
    created_at?: string
    started_at?: string | null
    finished_at?: string | null
  }
  events: { ts: string; stage?: string; level?: string; message: string }[]
}

export interface RenderAnswer {
  job_id: number
  clip_id: number
  preview: boolean
  summary: string
  duration_sec: number
}

// ---------------------------------------------------------------------------
// Engine HTTP (through the studio: /api/clipengine/x/...)
// ---------------------------------------------------------------------------

/** A request the engine refused; ``field`` names the offending edit value. */
export class EngineError extends Error {
  status: number
  field?: string
  constructor(status: number, message: string, field?: string) {
    super(message)
    this.status = status
    this.field = field
  }
}

async function engineFetch<R>(path: string, init?: RequestInit): Promise<R> {
  const res = await fetch(api.clipEngineUrl(path), { credentials: 'same-origin', ...init })
  const text = await res.text()
  let data: any = null
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      data = text
    }
  }
  if (!res.ok) {
    const d = data && typeof data === 'object' ? data.detail ?? data : null
    let msg = res.statusText || 'Request failed'
    let field: string | undefined
    if (d && typeof d === 'object') {
      msg = d.error || d.message || msg
      field = d.field
    } else if (typeof d === 'string' && d) msg = d
    else if (data && typeof data === 'object' && data.error) msg = data.error
    throw new EngineError(res.status, msg, field)
  }
  return data as R
}

export const engine = {
  project: (clipId: string) => engineFetch<EngineProject>(`clips/${clipId}/project`),
  waveform: (clipId: string, bust = '') => engineFetch<Waveform>(`clips/${clipId}/waveform.json${bust}`),
  render: (clipId: string, body: Record<string, unknown>) =>
    engineFetch<RenderAnswer>(`clips/${clipId}/render`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    }),
  job: (jobId: number) => engineFetch<EngineJob>(`jobs/${jobId}`),
  cancel: (jobId: number) => engineFetch<{ ok: boolean }>(`jobs/${jobId}/cancel`, { method: 'POST' }),
  url: (path: string) => api.clipEngineUrl(path),
}

// ---------------------------------------------------------------------------
// Constants (editor.py)
// ---------------------------------------------------------------------------

export const OUT_W = 1080
export const OUT_H = 1920
export const SPLIT_PANEL_H = 960
export const KEEP_PAUSE = 0.26
export const LEAD_IN = 0.12
export const TAIL = 0.38
export const MIN_CUT = 0.1
export const MIN_PIECE = 0.2
export const FRAME = 1 / 30
export const DEFAULT_MAX_PAUSE = 0.7
export const MIN_CROP_PX = 160
/** Air the engine keeps before the first / after the last word (cuts.py). */
export const LEAD_AIR = 0.25
export const TAIL_AIR = 0.3

const FILLER_WORDS = new Set(['um', 'uh', 'uhm', 'umm', 'uhh', 'erm', 'er', 'hmm', 'hm', 'mm', 'mhm', 'εε', 'εεε', 'εμ', 'εμμ', 'μμ', 'χμ', 'ααα'])

export const r3 = (v: number) => Math.round(v * 1000) / 1000
export const r5 = (v: number) => Math.round(v * 100000) / 100000
export const clamp = (v: number, lo: number, hi: number) => Math.max(lo, Math.min(hi, v))

export function isFiller(word: string): boolean {
  return FILLER_WORDS.has(String(word ?? '').toLowerCase().replace(/[^\p{L}\p{N}_]/gu, ''))
}

const SENTENCE_END = /[.!?…]["')\]»”’]*$/
/** A word that ends a sentence (engine smartclip._ends_sentence). */
export function endsSentence(word: string): boolean {
  return SENTENCE_END.test(String(word ?? '').trim())
}

/** Words with valid timings, in time order (cuts.clean_words). */
export function cleanWords(words: Word[] | null | undefined): Word[] {
  const out: Word[] = []
  for (const w of words ?? []) {
    const s = Number(w.start)
    const e = Number(w.end)
    if (!Number.isFinite(s) || !Number.isFinite(e) || !String(w.word ?? '').trim()) continue
    out.push({ ...w, start: s, end: Math.max(s, e) })
  }
  out.sort((a, b) => a.start - b.start || a.end - b.end)
  return out
}

// ---------------------------------------------------------------------------
// Cut math (editor.py)
// ---------------------------------------------------------------------------

/** Removed words (transcript indices) → source ranges (editor.word_cuts). */
export function wordCuts(indices: number[], byI: Map<number, Word>, order: number[], lo: number, hi: number): Cut[] {
  const pos = new Map<number, number>()
  order.forEach((i, n) => pos.set(i, n))
  const idx = [...new Set(indices.filter((i) => byI.has(i)))].sort((a, b) => (pos.get(a) ?? 0) - (pos.get(b) ?? 0))
  const runs: number[][] = []
  let run: number[] = []
  for (const i of idx) {
    if (run.length && pos.get(i)! !== pos.get(run[run.length - 1])! + 1) {
      runs.push(run)
      run = []
    }
    run.push(i)
  }
  if (run.length) runs.push(run)
  const cuts: Cut[] = []
  for (const r of runs) {
    const first = byI.get(r[0])!
    const last = byI.get(r[r.length - 1])!
    const n = pos.get(r[r.length - 1])! + 1
    const nxt = n < order.length ? byI.get(order[n]) : undefined
    const a = Math.max(lo, first.start - 0.01)
    const b = nxt !== undefined && nxt.start < hi ? Math.min(hi, nxt.start - 0.03) : Math.min(hi, last.end + 0.05)
    if (b - a >= MIN_CUT) cuts.push({ start: r3(a), end: r3(b), kind: 'user' })
  }
  return cuts
}

function mergeCuts(cuts: Cut[], kind?: CutKind): Cut[] {
  const out: Cut[] = []
  for (const c of [...cuts].sort((a, b) => a.start - b.start)) {
    if (out.length && c.start <= out[out.length - 1].end + 1e-6) {
      out[out.length - 1] = { ...out[out.length - 1], end: Math.max(out[out.length - 1].end, c.end) }
    } else out.push({ ...c, kind: kind ?? c.kind ?? 'user' })
  }
  return out
}

/** Hesitation sounds cut with the pause around them shortened (editor.filler_cuts). */
export function fillerCuts(words: Word[], start: number, end: number): Cut[] {
  const ws = words.filter((w) => w.end > start && w.start < end)
  const spoken = ws.filter((w) => !isFiller(w.word))
  const out: Cut[] = []
  for (const w of ws) {
    if (!isFiller(w.word)) continue
    let prev: Word | undefined
    let nxt: Word | undefined
    for (const s of spoken) {
      if (s.end <= w.start + 1e-6 && (!prev || s.end > prev.end)) prev = s
      if (s.start >= w.end - 1e-6 && (!nxt || s.start < nxt.start)) nxt = s
    }
    const left = prev ? prev.end + KEEP_PAUSE / 2 : start
    const right = nxt ? nxt.start - KEEP_PAUSE / 2 : end
    let a = Math.max(prev ? prev.end : start, Math.min(left, w.start - FRAME))
    let b = Math.min(nxt ? nxt.start : end, Math.max(right, w.end + FRAME))
    a = Math.max(start, a)
    b = Math.min(end, b)
    if (b - a >= MIN_CUT) out.push({ start: r3(a), end: r3(b), kind: 'filler' })
  }
  return mergeCuts(out, 'filler')
}

/** Pauses longer than max_pause shortened to KEEP_PAUSE, dead air at the ends (editor.silence_cuts). */
export function silenceCuts(words: Word[], start: number, end: number, maxPause: number): Cut[] {
  const spoken = words.filter((w) => w.end > start && w.start < end && !isFiller(w.word))
  const out: Cut[] = []
  if (!spoken.length) return out
  if (spoken[0].start - start > LEAD_IN + 0.2) out.push({ start: r3(start), end: r3(spoken[0].start - LEAD_IN), kind: 'silence' })
  for (let k = 1; k < spoken.length; k++) {
    const p = spoken[k - 1]
    const n = spoken[k]
    const gap = n.start - p.end
    if (gap > Math.max(maxPause, KEEP_PAUSE) && gap - KEEP_PAUSE >= MIN_CUT) {
      out.push({ start: r3(p.end + KEEP_PAUSE / 2), end: r3(n.start - KEEP_PAUSE / 2), kind: 'silence' })
    }
  }
  const last = spoken[spoken.length - 1]
  if (end - last.end > TAIL + 0.2) out.push({ start: r3(last.end + TAIL), end: r3(end), kind: 'silence' })
  return out
}

/** Kept source ranges: the window minus every cut, no flash pieces (editor.keeps). */
export function keepRanges(start: number, end: number, cuts: Cut[]): [number, number][] {
  const spans = cuts
    .map((c) => [Math.max(start, c.start), Math.min(end, c.end)] as [number, number])
    .filter(([s, e]) => e > s)
    .sort((x, y) => x[0] - y[0] || x[1] - y[1])
  const merged: [number, number][] = []
  for (const [s, e] of spans) {
    if (merged.length && s <= merged[merged.length - 1][1] + 1e-6) merged[merged.length - 1][1] = Math.max(merged[merged.length - 1][1], e)
    else merged.push([s, e])
  }
  const out: [number, number][] = []
  let cursor = start
  for (const [s, e] of merged) {
    if (s - cursor >= MIN_PIECE) out.push([r3(cursor), r3(s)])
    cursor = Math.max(cursor, e)
  }
  if (end - cursor >= MIN_PIECE) out.push([r3(cursor), r3(end)])
  return out
}

/** Source seconds ↔ clip seconds for kept ranges and a speed (editor.TimeMap). */
export class TimeMap {
  keeps: [number, number][]
  speed: number
  offsets: number[]
  duration: number
  constructor(keep: [number, number][], speed = 1) {
    this.keeps = keep.map(([a, b]) => [Number(a), Number(b)] as [number, number])
    this.speed = Number(speed) || 1
    this.offsets = []
    let total = 0
    for (const [a, b] of this.keeps) {
      this.offsets.push(total)
      total += b - a
    }
    this.duration = total / this.speed
  }
  /** Clip seconds of a source second, or null when it was cut. */
  toOutput(t: number): number | null {
    for (let k = 0; k < this.keeps.length; k++) {
      const [a, b] = this.keeps[k]
      if (a - 1e-6 <= t && t <= b + 1e-6) return (this.offsets[k] + Math.min(Math.max(t, a), b) - a) / this.speed
    }
    return null
  }
  toOutputClamped(t: number): number {
    for (let k = 0; k < this.keeps.length; k++) {
      const [a, b] = this.keeps[k]
      if (t < a) return this.offsets[k] / this.speed
      if (t <= b) return (this.offsets[k] + t - a) / this.speed
    }
    return this.duration
  }
  toSource(o: number): number {
    const x = o * this.speed
    for (let k = 0; k < this.keeps.length; k++) {
      const [a, b] = this.keeps[k]
      if (x <= this.offsets[k] + (b - a) + 1e-9) return a + Math.max(0, x - this.offsets[k])
    }
    return this.keeps.length ? this.keeps[this.keeps.length - 1][1] : 0
  }
  /** Index of the kept piece holding source second t (or -1). */
  pieceAt(t: number): number {
    for (let k = 0; k < this.keeps.length; k++) if (this.keeps[k][0] - 1e-6 <= t && t < this.keeps[k][1]) return k
    return -1
  }
  /** First kept source second at or after t (or null past the end). */
  nextKept(t: number): number | null {
    for (const [a, b] of this.keeps) {
      if (t < a) return a
      if (t < b) return t
    }
    return null
  }
}

// ---------------------------------------------------------------------------
// Captions on the clip clock (editor.caption_words / output_words)
// ---------------------------------------------------------------------------

const EMOJI =
  /[\u{1F000}-\u{1FAFF}\u{2600}-\u{27BF}\u{1F1E6}-\u{1F1FF}\u{2B00}-\u{2BFF}\u{FE00}-\u{FE0F}\u{200D}\u{20E3}\u{1F3FB}-\u{1F3FF}\u{2190}-\u{21FF}\u{2300}-\u{23FF}\u{3030}\u{303D}\u{3297}\u{3299}]+/gu

export function stripEmoji(text: string): string {
  return String(text ?? '').replace(EMOJI, '').split(/\s+/).filter(Boolean).join(' ')
}

export interface OutWord {
  i: number
  word: string
  /** Clip seconds (after cuts and speed). */
  start: number
  end: number
  src_start: number
  src_end: number
}

export function captionWords(d: Pick<Draft, 'start_sec' | 'end_sec' | 'captions'>, words: Word[]): Word[] {
  const edits = d.captions.word_edits ?? {}
  const out: Word[] = []
  for (const w of words) {
    if (w.end <= d.start_sec || w.start >= d.end_sec) continue
    let text = String(w.i) in edits ? edits[String(w.i)] : w.word
    if (d.captions.emoji_free) text = stripEmoji(text)
    text = String(text).split(/\s+/).filter(Boolean).join(' ')
    if (!text) continue
    out.push({ i: w.i, word: text, start: r3(w.start), end: r3(w.end) })
  }
  return out
}

export function outputWords(d: Pick<Draft, 'start_sec' | 'end_sec' | 'captions'>, words: Word[], tm: TimeMap): OutWord[] {
  const out: OutWord[] = []
  for (const w of captionWords(d, words)) {
    if (!tm.keeps.some(([a, b]) => Math.min(b, w.end) - Math.max(a, w.start) > 0)) continue
    let s = tm.toOutput(w.start)
    let e = tm.toOutput(w.end)
    s = s ?? tm.toOutputClamped(w.start)
    e = e ?? Math.max(s + 0.001, tm.toOutputClamped(w.end))
    out.push({ i: w.i, word: w.word, start: r3(s), end: r3(Math.max(e, s + 0.001)), src_start: w.start, src_end: w.end })
  }
  return out
}

// ---------------------------------------------------------------------------
// Crop tracks (editor._box_at / ease)
// ---------------------------------------------------------------------------

export type Box = [number, number, number, number]

export function ease(kind: Ease | string, p: number): number {
  p = clamp(p, 0, 1)
  if (kind === 'hold') return 0
  if (kind === 'linear') return p
  return p * p * (3 - 2 * p)
}

/** Interpolated box of a keyframe track at source time t (exactly like the render). */
export function boxAt(track: Keyframe[], t: number): Box {
  if (!track.length) return [0, 0, 1, 1]
  if (t <= track[0].t) {
    const k = track[0]
    return [k.x, k.y, k.w, k.h]
  }
  for (let n = 1; n < track.length; n++) {
    const k0 = track[n - 1]
    const k1 = track[n]
    if (t < k1.t) {
      const p = (t - k0.t) / Math.max(1e-6, k1.t - k0.t)
      const e = ease(k0.ease ?? 'ease_in_out', p)
      return [k0.x + (k1.x - k0.x) * e, k0.y + (k1.y - k0.y) * e, k0.w + (k1.w - k0.w) * e, k0.h + (k1.h - k0.h) * e]
    }
  }
  const k = track[track.length - 1]
  return [k.x, k.y, k.w, k.h]
}

/** Largest box of the panel aspect (output w/h) inside a W x H frame, as normalized w/h. */
export function maxBoxSize(W: number, H: number, aspect: number): [number, number] {
  let h = 1
  let w = (h * H * aspect) / W
  if (w > 1) {
    w = 1
    h = W / aspect / H
  }
  return [w, h]
}

/** Box of the panel aspect centred on (cx, cy) with height h (normalized), kept inside the frame. */
export function fitBox(W: number, H: number, aspect: number, cx: number, cy: number, h: number): Box {
  const [mw, mh] = maxBoxSize(W, H, aspect)
  const minH = Math.min(mh, MIN_CROP_PX / H)
  h = clamp(h, minH, mh)
  const w = Math.min(mw, (h * H * aspect) / W)
  const x = clamp(cx - w / 2, 0, 1 - w)
  const y = clamp(cy - h / 2, 0, 1 - h)
  return [r5(x), r5(y), r5(w), r5(h)]
}

/** The largest panel-aspect box divided by zoom, centred on (cx, cy) inside the frame (editor.center_box). */
export function centerBox(W: number, H: number, aspect: number, cx = 0.5, cy = 0.5, zoom = 1): Box {
  return fitBox(W, H, aspect, cx, cy, maxBoxSize(W, H, aspect)[1] / zoom)
}

// ---------------------------------------------------------------------------
// Editor draft (what the user changes; maps 1:1 to the render body)
// ---------------------------------------------------------------------------

export interface Draft {
  start_sec: number
  end_sec: number
  /** User cuts that are not whole words (source seconds). */
  user_cuts: [number, number][]
  /** Cut transcript words (index i). */
  cut_words: number[]
  remove_fillers: boolean
  tighten_silences: { enabled: boolean; max_pause_sec: number | null }
  speed: number
  layout: Layout
  crop_keyframes: Keyframe[] | null
  split_keyframes: SplitTracks | null
  captions: CaptionState
  title_card: TitleCard
  hook_text: HookText
}

/** Words of the transcript indexed for the cut math. */
export interface WordIndex {
  words: Word[]
  byI: Map<number, Word>
  order: number[]
}

export function indexWords(words: Word[]): WordIndex {
  const ws = cleanWords(words)
  const byI = new Map<number, Word>()
  for (const w of ws) byI.set(w.i, w)
  return { words: ws, byI, order: [...byI.keys()].sort((a, b) => a - b) }
}

const mid = (w: Word) => (w.start + w.end) / 2

/** The draft of a server edit state: user cuts that are runs of words become cut words. */
export function draftFromState(st: EditState, wi: WordIndex): Draft {
  const cutWords = new Set<number>()
  const raw: [number, number][] = []
  for (const c of st.cuts ?? []) {
    if (c.kind !== 'user') continue
    const inside = wi.words.filter((w) => mid(w) >= c.start && mid(w) <= c.end && w.end > st.start_sec && w.start < st.end_sec)
    const expect = inside.length ? wordCuts(inside.map((w) => w.i), wi.byI, wi.order, st.start_sec, st.end_sec) : []
    if (expect.length === 1 && Math.abs(expect[0].start - c.start) < 0.006 && Math.abs(expect[0].end - c.end) < 0.006) {
      inside.forEach((w) => cutWords.add(w.i))
    } else raw.push([c.start, c.end])
  }
  const cap = st.captions ?? ({} as CaptionState)
  return {
    start_sec: st.start_sec,
    end_sec: st.end_sec,
    user_cuts: raw,
    cut_words: [...cutWords].sort((a, b) => a - b),
    remove_fillers: !!st.remove_fillers,
    tighten_silences: { enabled: !!st.tighten_silences?.enabled, max_pause_sec: st.tighten_silences?.max_pause_sec ?? null },
    speed: st.speed || 1,
    layout: st.layout || 'auto',
    crop_keyframes: st.crop_keyframes ? st.crop_keyframes.map((k) => ({ ...k })) : null,
    split_keyframes: st.split_keyframes ? (st.split_keyframes.map((tr) => tr.map((k) => ({ ...k }))) as SplitTracks) : null,
    captions: {
      enabled: cap.enabled ?? true,
      preset: cap.preset || 'pop',
      position: cap.position ?? null,
      scale: cap.scale ?? 1,
      max_words_per_line: cap.max_words_per_line ?? null,
      uppercase: cap.uppercase ?? null,
      highlight_color: cap.highlight_color ?? null,
      emoji_free: !!cap.emoji_free,
      word_edits: { ...(cap.word_edits ?? {}) },
    },
    title_card: { enabled: !!st.title_card?.enabled, text: st.title_card?.text ?? '' },
    hook_text: {
      enabled: !!st.hook_text?.enabled,
      text: st.hook_text?.text ?? '',
      start_sec: st.hook_text?.start_sec ?? 0,
      end_sec: st.hook_text?.end_sec ?? 3,
      position: st.hook_text?.position ?? 0.3,
    },
  }
}

const windowChanged = (d: Draft, base: EditState) => Math.abs(d.start_sec - base.start_sec) > 1e-6 || Math.abs(d.end_sec - base.end_sec) > 1e-6
const tightChanged = (d: Draft, base: EditState) =>
  d.tighten_silences.enabled !== !!base.tighten_silences?.enabled || (d.tighten_silences.max_pause_sec ?? null) !== (base.tighten_silences?.max_pause_sec ?? null)

/** Every cut of the draft, as the engine will compute it (editor.apply_edit). */
export function effectiveCuts(d: Draft, base: EditState, wi: WordIndex): Cut[] {
  const { start_sec: a, end_sec: b } = d
  const user: Cut[] = []
  for (const [s, e] of d.user_cuts) {
    const s2 = Math.max(a, s)
    const e2 = Math.min(b, e)
    if (e2 - s2 >= MIN_CUT) user.push({ start: r3(s2), end: r3(e2), kind: 'user' })
  }
  const inWin = d.cut_words.filter((i) => {
    const w = wi.byI.get(i)
    return w && w.end > a && w.start < b
  })
  user.push(...wordCuts(inWin, wi.byI, wi.order, a, b))
  const win = windowChanged(d, base)
  const auto = (base.cuts ?? []).filter((c) => c.kind === 'filler' || c.kind === 'silence')
  let fillers = auto.filter((c) => c.kind === 'filler')
  let silences = auto.filter((c) => c.kind === 'silence')
  if (win || d.remove_fillers !== !!base.remove_fillers) fillers = d.remove_fillers ? fillerCuts(wi.words, a, b) : []
  if (win || tightChanged(d, base))
    silences = d.tighten_silences.enabled ? silenceCuts(wi.words, a, b, d.tighten_silences.max_pause_sec || DEFAULT_MAX_PAUSE) : []
  const inside = (c: Cut) => c.end > a && c.start < b
  return [...user.filter(inside), ...fillers.filter(inside), ...silences.filter(inside)].sort((x, y) => x.start - y.start || x.end - y.end)
}

/** The render body for a draft: only what the engine needs to reproduce it. */
export function renderBody(d: Draft, base: EditState, wi: WordIndex): Record<string, unknown> {
  const { start_sec: a, end_sec: b } = d
  const body: Record<string, unknown> = {
    start_sec: r3(a),
    end_sec: r3(b),
    cuts: d.user_cuts
      .map(([s, e]) => [r3(Math.max(a, s)), r3(Math.min(b, e))] as [number, number])
      .filter(([s, e]) => e - s >= MIN_CUT),
    cut_words: d.cut_words.filter((i) => {
      const w = wi.byI.get(i)
      return w && w.end > a && w.start < b
    }),
    speed: d.speed,
    layout: d.layout,
  }
  if (d.remove_fillers !== !!base.remove_fillers) body.remove_fillers = d.remove_fillers
  if (tightChanged(d, base)) body.tighten_silences = { enabled: d.tighten_silences.enabled, max_pause_sec: d.tighten_silences.max_pause_sec }
  if (d.layout === 'single') body.crop_keyframes = d.crop_keyframes && d.crop_keyframes.length ? d.crop_keyframes : null
  if (d.layout === 'split') body.split_keyframes = d.split_keyframes
  const baseEdits = base.captions?.word_edits ?? {}
  const edits: { i: number; text: string | null }[] = []
  for (const k of Object.keys(baseEdits)) if (!(k in d.captions.word_edits)) edits.push({ i: Number(k), text: null })
  for (const [k, v] of Object.entries(d.captions.word_edits)) if (baseEdits[k] !== v) edits.push({ i: Number(k), text: v })
  const cap: Record<string, unknown> = {
    enabled: d.captions.enabled,
    preset: d.captions.preset,
    position: d.captions.position,
    scale: d.captions.scale,
    max_words_per_line: d.captions.max_words_per_line,
    uppercase: d.captions.uppercase,
    highlight_color: d.captions.highlight_color,
    emoji_free: d.captions.emoji_free,
  }
  if (edits.length) cap.word_edits = edits
  body.captions = cap
  body.title_card = { enabled: d.title_card.enabled, text: d.title_card.text }
  body.hook_text = {
    enabled: d.hook_text.enabled,
    text: d.hook_text.text,
    start_sec: r3(d.hook_text.start_sec),
    end_sec: r3(d.hook_text.end_sec),
    position: d.hook_text.position,
  }
  return body
}

const normText = (s: string) => String(s ?? '').split(/\s+/).filter(Boolean).join(' ')

/** Canonical form of a draft for "changed since the last render" checks. */
export function canonDraft(d: Draft): string {
  const kf = (k: Keyframe) => [r3(k.t), r5(k.x), r5(k.y), r5(k.w), r5(k.h), k.ease]
  const edits = Object.entries(d.captions.word_edits)
    .map(([k, v]) => [Number(k), normText(v)] as const)
    .sort((x, y) => x[0] - y[0])
  return JSON.stringify([
    r3(d.start_sec),
    r3(d.end_sec),
    d.user_cuts.map(([s, e]) => [r3(Math.max(d.start_sec, s)), r3(Math.min(d.end_sec, e))]).filter(([s, e]) => e - s >= MIN_CUT),
    [...d.cut_words].sort((x, y) => x - y),
    d.remove_fillers,
    d.tighten_silences.enabled,
    d.tighten_silences.enabled ? d.tighten_silences.max_pause_sec : null,
    Math.round(d.speed * 10000) / 10000,
    d.layout,
    d.layout === 'single' && d.crop_keyframes?.length ? d.crop_keyframes.map(kf) : null,
    d.layout === 'split' && d.split_keyframes ? d.split_keyframes.map((tr) => tr.map(kf)) : null,
    d.captions.enabled,
    d.captions.preset,
    d.captions.position,
    d.captions.scale,
    d.captions.max_words_per_line,
    d.captions.uppercase,
    d.captions.highlight_color?.toUpperCase() ?? null,
    d.captions.emoji_free,
    edits,
    d.title_card.enabled,
    normText(d.title_card.text),
    d.hook_text.enabled,
    d.hook_text.enabled ? [normText(d.hook_text.text), r3(d.hook_text.start_sec), r3(d.hook_text.end_sec), d.hook_text.position] : null,
  ])
}

/** Client-side checks of the engine's strict rules, as {field: message}. */
export function validateDraft(d: Draft, tm: TimeMap, limits: EngineLimits, sourceDuration: number): Record<string, string> {
  const err: Record<string, string> = {}
  const len = d.end_sec - d.start_sec
  if (d.start_sec < 0) err.start_sec = 'starts before the source'
  if (d.end_sec > sourceDuration + 0.05) err.end_sec = 'ends after the source'
  if (len < limits.min_duration_sec) err.end_sec = `the clip must be at least ${limits.min_duration_sec} s long (got ${len.toFixed(2)} s)`
  if (len > limits.max_duration_sec) err.end_sec = `the clip must be at most ${limits.max_duration_sec} s long (got ${len.toFixed(1)} s)`
  if (tm.duration < limits.min_output_sec) err.cuts = `the cuts leave only ${tm.duration.toFixed(2)} s (at least ${limits.min_output_sec} s needed)`
  if (tm.duration > limits.max_duration_sec) err.speed = `the clip would be ${tm.duration.toFixed(1)} s long (at most ${limits.max_duration_sec} s)`
  if (d.title_card.enabled && !normText(d.title_card.text)) err['title_card.text'] = 'an enabled title card needs text'
  if (d.title_card.text.length > limits.title_chars) err['title_card.text'] = `is longer than ${limits.title_chars} characters`
  const hk = d.hook_text
  if (hk.text.length > limits.hook_chars) err['hook_text.text'] = `is longer than ${limits.hook_chars} characters`
  if (hk.enabled) {
    if (!normText(hk.text)) err['hook_text.text'] = 'an enabled hook text needs text'
    if (hk.end_sec - hk.start_sec < 0.3) err['hook_text.end_sec'] = 'must be at least 0.3 s after the start'
    if (hk.start_sec >= tm.duration) err['hook_text.start_sec'] = `is after the end of the clip (${tm.duration.toFixed(2)} s)`
  }
  const tracks = d.layout === 'single' ? (d.crop_keyframes ? [d.crop_keyframes] : []) : d.layout === 'split' ? d.split_keyframes ?? [] : []
  for (const tr of tracks) {
    if (tr.length > limits.max_keyframes) err.crop_keyframes = `at most ${limits.max_keyframes} keyframes per track`
    for (let n = 1; n < tr.length; n++) if (tr[n].t - tr[n - 1].t < 0.04) err.crop_keyframes = 'keyframes must be at least 0.04 s apart'
  }
  return err
}

// ---------------------------------------------------------------------------
// Snapping (word boundaries + the engine's air)
// ---------------------------------------------------------------------------

/** Clip start that begins with word w (keeps LEAD_AIR, never into the word before). */
export function startBefore(w: Word, prev: Word | undefined): number {
  const air = prev ? Math.min(LEAD_AIR, Math.max(0, (w.start - prev.end) / 2)) : LEAD_AIR
  return r3(Math.max(0, w.start - air))
}

/** Clip end that finishes with word w (keeps TAIL_AIR, never into the next word). */
export function endAfter(w: Word, next: Word | undefined): number {
  const air = next ? Math.min(TAIL_AIR, Math.max(0, (next.start - w.end) / 2)) : TAIL_AIR
  return r3(w.end + air)
}

/** Snap a clip start near t to the closest word start. */
export function snapStart(t: number, words: Word[]): number {
  let best = t
  let bestD = Infinity
  for (let k = 0; k < words.length; k++) {
    const s = startBefore(words[k], words[k - 1])
    const dd = Math.abs(s - t)
    if (dd < bestD) {
      bestD = dd
      best = s
    }
  }
  return best
}

/** Snap a clip end near t to the closest word end. */
export function snapEnd(t: number, words: Word[]): number {
  let best = t
  let bestD = Infinity
  for (let k = 0; k < words.length; k++) {
    const e = endAfter(words[k], words[k + 1])
    const dd = Math.abs(e - t)
    if (dd < bestD) {
      bestD = dd
      best = e
    }
  }
  return best
}

/** Index of the word at source time t (or the nearest one). */
export function wordAt(words: Word[], t: number): number {
  if (!words.length) return -1
  let lo = 0
  let hi = words.length - 1
  while (lo < hi) {
    const m = (lo + hi + 1) >> 1
    if (words[m].start <= t) lo = m
    else hi = m - 1
  }
  if (lo + 1 < words.length && t > words[lo].end && words[lo + 1].start - t < t - words[lo].end) return lo + 1
  return lo
}

// ---------------------------------------------------------------------------
// Formatting
// ---------------------------------------------------------------------------

/** 75.25 → "1:15.25" (seconds with two decimals). */
export function fmtTime(sec: number, digits = 2): string {
  if (!Number.isFinite(sec)) return '–'
  const neg = sec < 0
  const s = Math.abs(sec)
  const m = Math.floor(s / 60)
  const rest = s - m * 60
  const str = `${m}:${rest.toFixed(digits).padStart(digits ? digits + 3 : 2, '0')}`
  return neg ? `-${str}` : str
}

export function fmtDur(sec: number): string {
  if (!Number.isFinite(sec)) return '–'
  return sec >= 60 ? fmtTime(sec, 1) : `${sec.toFixed(1)} s`
}

/** Greek in capitals drops its accents (font_fallback.greek_caps). */
export function greekCaps(text: string): string {
  if (!/[Ͱ-Ͽἀ-῿]/.test(text)) return text
  return text.normalize('NFD').replace(/[́͂̓̔]/g, '').normalize('NFC')
}

/** Caption text of a word (caption_generator._display_word). */
export function displayWord(word: string, uppercase: boolean): string {
  let text = String(word ?? '').split(/\s+/).filter(Boolean).join(' ').replace(/[{}\\]/g, '')
  if (text.length > 1 && /[,.;:]$/.test(text)) text = text.replace(/[,.;:]+$/, '')
  return uppercase ? greekCaps(text.toUpperCase()) : text
}
