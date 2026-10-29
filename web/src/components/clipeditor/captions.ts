// Canvas port of the engine's caption look (caption_generator.py): word
// groups, the active word, and the five ASS layers (plate, shadow, glow,
// pill, face), the title card and the hook text card (rendering_service.py).
// All geometry is in 1080x1920 output pixels; the caller scales the context.
import { displayWord, type CaptionState, type CaptionStyle, type OutWord } from '@/lib/clipeditor'
import { cssFont, faceMetrics, FALLBACK_STACK, TITLE_FACE, type FaceMetrics } from './fonts'

export const BASE_STYLE: CaptionStyle = {
  font_name: 'Montserrat Black',
  font_size: 84,
  bold: false,
  italic: false,
  uppercase: true,
  letter_spacing: 0,
  position: 'bottom',
  alignment: 'center',
  max_words_per_line: 3,
  word_by_word_highlight: true,
  primary_color: '#FFFFFF',
  highlight_color: '#FFE234',
  outline_color: '#000000',
  outline_width: 6,
  shadow_color: '#000000',
  shadow_opacity: 0.6,
  shadow_blur: 10,
  shadow_offset: 7,
  shadow_spread: 2,
  future_words: 'show',
  dim_opacity: 0.45,
  entrance_pop: true,
  karaoke_fill: false,
  color_transition: false,
  highlight_box_color: null,
  highlight_box_padding: 16,
  glow_color: null,
  glow_opacity: 0.8,
  glow_radius: 8,
  glow_blur: 14,
  glow_active_only: true,
  line_box_color: null,
  line_box_opacity: 0.6,
  line_box_padding: 22,
  emphasis_color: null,
}

const SCALED: (keyof CaptionStyle)[] = [
  'font_size',
  'outline_width',
  'shadow_blur',
  'shadow_offset',
  'shadow_spread',
  'highlight_box_padding',
  'glow_radius',
  'glow_blur',
  'line_box_padding',
]

/** The preset style with the editor's overrides (editor.caption_custom). */
export function effectiveStyle(preset: Partial<CaptionStyle> | undefined, cap: Pick<CaptionState, 'scale' | 'max_words_per_line' | 'uppercase' | 'highlight_color'>): CaptionStyle {
  const s: CaptionStyle = { ...BASE_STYLE, ...(preset ?? {}) } as CaptionStyle
  const scale = Number(cap.scale || 1)
  if (Math.abs(scale - 1) > 1e-3) {
    for (const k of SCALED) {
      const v = s[k] as unknown
      if (typeof v === 'number' && v) (s as unknown as Record<string, number>)[k] = Math.max(1, Math.round(v * scale))
    }
  }
  if (cap.max_words_per_line) s.max_words_per_line = cap.max_words_per_line
  if (cap.uppercase !== null && cap.uppercase !== undefined) s.uppercase = cap.uppercase
  if (cap.highlight_color) {
    if (s.highlight_box_color) s.highlight_box_color = cap.highlight_color
    else s.highlight_color = cap.highlight_color
  }
  return s
}

// ---------------------------------------------------------------------------
// Groups (caption_generator._group_words) on the pre-speed clip clock (ms)
// ---------------------------------------------------------------------------

const MAX_LINGER_MS = 700

export interface CapWord {
  text: string
  start: number
  end: number
  /** Karaoke sweep length (ms). */
  sweep: number
}

export interface CapGroup {
  words: CapWord[]
  start: number
  end: number
  /** Measured layout (filled lazily). */
  layout?: GroupLayout
}

interface GroupLayout {
  lines: { tokens: number[]; width: number }[]
  widths: number[]
  gap: number
}

const SENTENCE_END = /[.!?]$/

export function buildGroups(words: OutWord[], style: CaptionStyle, speed: number): CapGroup[] {
  const per = Math.max(1, style.max_words_per_line)
  const ms = words.map((w) => ({ text: displayWord(w.word, style.uppercase), raw: w.word.trim(), start: Math.round(w.start * speed * 1000), end: Math.round(w.end * speed * 1000) }))
  const groups: (typeof ms)[] = []
  let cur: typeof ms = []
  for (const w of ms) {
    cur.push(w)
    const atLimit = cur.length >= per
    const atSentence = !!w.raw && SENTENCE_END.test(w.raw)
    const atComma = !!w.raw && w.raw.endsWith(',') && cur.length >= 2
    if (atLimit || atSentence || atComma) {
      groups.push(cur)
      cur = []
    }
  }
  if (cur.length) groups.push(cur)
  const out: CapGroup[] = []
  groups.forEach((g, gi) => {
    const next = groups[gi + 1]
    const lastEnd = g[g.length - 1].end + MAX_LINGER_MS
    const end = next ? Math.min(next[0].start, lastEnd) : lastEnd
    out.push({
      words: g.map((w, k) => ({ text: w.text, start: w.start, end: w.end, sweep: Math.max(10, (k + 1 < g.length ? g[k + 1].start : w.end) - w.start) })),
      start: Math.max(0, g[0].start),
      end,
    })
  })
  return out
}

export function groupAt(groups: CapGroup[], tms: number): CapGroup | null {
  let lo = 0
  let hi = groups.length - 1
  while (lo <= hi) {
    const m = (lo + hi) >> 1
    const g = groups[m]
    if (tms < g.start) hi = m - 1
    else if (tms >= g.end) lo = m + 1
    else return g
  }
  return null
}

// ---------------------------------------------------------------------------
// Placement (layout_renderer.caption_anchor; caption_y override)
// ---------------------------------------------------------------------------

export interface Anchor {
  /** ASS alignment: 5 = centred on y, 2 = bottom on y. */
  align: 2 | 5
  y: number
}

export const FILL_ANCHOR: Anchor = { align: 5, y: 1340 }
export const SPLIT_ANCHOR: Anchor = { align: 5, y: 960 }

/** Fit (letterbox) anchor for a source of w x h. */
export function fitAnchor(w: number, h: number): Anchor {
  const scaled = Math.min(1920, Math.floor((1080 * h) / w + 1) & ~1)
  const overlay = Math.floor((1920 - scaled) / 2)
  const bar = 1920 - (overlay + scaled)
  return bar >= 200 ? { align: 2, y: 1920 - Math.floor(bar * 0.55) } : FILL_ANCHOR
}

export function positionAnchor(position: number): Anchor {
  return { align: 5, y: Math.round(1920 * Math.max(0.1, Math.min(0.9, position))) }
}

// ---------------------------------------------------------------------------
// Drawing
// ---------------------------------------------------------------------------

type Ctx = CanvasRenderingContext2D

/** Offscreen layers (one per target canvas) to composite translucent / blurred effects in one pass. */
const layers = new WeakMap<HTMLCanvasElement, HTMLCanvasElement>()
function layer(ctx: Ctx): Ctx {
  const c = ctx.canvas
  let lc = layers.get(c)
  if (!lc) {
    lc = document.createElement('canvas')
    layers.set(c, lc)
  }
  if (lc.width !== c.width || lc.height !== c.height) {
    lc.width = c.width
    lc.height = c.height
  }
  const l = lc.getContext('2d')!
  l.setTransform(1, 0, 0, 1, 0, 0)
  l.clearRect(0, 0, lc.width, lc.height)
  l.setTransform(ctx.getTransform())
  return l
}

function composite(ctx: Ctx, alpha: number, blurPx: number) {
  const lc = layers.get(ctx.canvas)
  if (!lc || alpha <= 0.002) return
  ctx.save()
  ctx.setTransform(1, 0, 0, 1, 0, 0)
  ctx.globalAlpha = Math.min(1, alpha)
  if (blurPx > 0.3) ctx.filter = `blur(${blurPx.toFixed(2)}px)`
  ctx.drawImage(lc, 0, 0)
  ctx.restore()
}

/** libass \blur N ≈ a gaussian of sigma ~0.6 N (output px) → device px. */
const blurDevice = (ctx: Ctx, n: number) => n * 0.6 * ctx.getTransform().a

function hexA(hex: string | null | undefined, fallback = '#FFFFFF') {
  return /^#[0-9a-f]{6}$/i.test(hex ?? '') ? (hex as string) : fallback
}

function measureGroup(ctx: Ctx, g: CapGroup, style: CaptionStyle, m: FaceMetrics): GroupLayout {
  const px = style.font_size * m.em
  ctx.save()
  ctx.font = cssFont(m, px)
  ;(ctx as Ctx & { letterSpacing?: string }).letterSpacing = `${style.letter_spacing}px`
  const pill = !!style.highlight_box_color && !style.karaoke_fill
  const gap = ctx.measureText(' ').width * (pill ? 2 : 1)
  const widths = g.words.map((w) => ctx.measureText(w.text).width)
  ctx.restore()
  const wrapW = 1080 - 120
  const per = Math.max(1, style.max_words_per_line)
  const lines: { tokens: number[]; width: number }[] = []
  const lineW = (toks: number[]) => toks.reduce((s, t, k) => s + widths[t] + (k ? gap : 0), 0)
  for (let i = 0; i < g.words.length; i += per) {
    const toks = Array.from({ length: Math.min(per, g.words.length - i) }, (_, k) => i + k)
    // libass smart wrapping (WrapStyle 0): break a too-wide line into even lines, top one wider.
    const queue = [toks]
    while (queue.length) {
      const t = queue.shift()!
      const w = lineW(t)
      if (w <= wrapW || t.length < 2) {
        lines.push({ tokens: t, width: w })
        continue
      }
      let best = 1
      let bestD = Infinity
      for (let k = 1; k < t.length; k++) {
        const top = lineW(t.slice(0, k))
        const bot = lineW(t.slice(k))
        const d = Math.abs(top - bot) + (top < bot ? 0.5 : 0)
        if (d < bestD) {
          bestD = d
          best = k
        }
      }
      queue.unshift(t.slice(best))
      queue.unshift(t.slice(0, best))
    }
  }
  return { lines, widths, gap }
}

type TokState = 'past' | 'active' | 'future'

export interface CaptionDrawOpts {
  style: CaptionStyle
  anchor: Anchor
}

/** Draws the caption group visible at tms (pre-speed clip ms). */
export function drawCaptions(ctx: Ctx, groups: CapGroup[], tms: number, { style, anchor }: CaptionDrawOpts) {
  const g = groupAt(groups, tms)
  if (!g) return
  const m = faceMetrics(style.font_name)
  if (!g.layout) g.layout = measureGroup(ctx, g, style, m)
  const L = g.layout
  const fs = style.font_size
  const px = fs * m.em
  const nLines = L.lines.length
  const top = anchor.align === 5 ? anchor.y - (nLines * fs) / 2 : anchor.y - nLines * fs
  const pos: { x: number; y: number }[] = []
  L.lines.forEach((ln, li) => {
    let x = 540 - ln.width / 2
    const y = top + li * fs + m.ascent * fs
    for (const t of ln.tokens) {
      pos[t] = { x, y }
      x += L.widths[t] + L.gap
    }
  })

  // Word states (karaoke: one event for the group; else the active word runs to the next word start).
  const words = g.words
  let active = -1
  if (!style.karaoke_fill) {
    for (let k = 0; k < words.length; k++) {
      const s = words[k].start
      const e = k + 1 < words.length ? words[k + 1].start : g.end
      if (tms >= s && tms < e) active = k
    }
    if (active < 0) active = tms < words[0].start ? -1 : words.length - 1
    if (tms < words[0].start) active = 0 // the group is up from its first word
  }
  const state = (k: number): TokState => (style.karaoke_fill ? 'future' : k === active ? 'active' : k < active ? 'past' : 'future')
  const visibility = (k: number) => {
    const st = state(k)
    if (st !== 'future' || style.karaoke_fill) return 1
    return style.future_words === 'hide' ? 0 : style.future_words === 'dim' ? style.dim_opacity : 1
  }
  const activeStart = active >= 0 ? words[active].start : g.start
  const activeEnd = active >= 0 ? (active + 1 < words.length ? words[active + 1].start : g.end) : g.end
  const activeMs = activeEnd - activeStart

  ctx.save()
  // Entrance pop on the group's first event (\fscx82 → 106 → 100 over 170 ms), around the \pos point.
  const since = tms - g.start
  const firstEvent = style.karaoke_fill || active <= 0
  if (style.entrance_pop && firstEvent && since < 170) {
    const sc = since < 90 ? 0.82 + (1.06 - 0.82) * (since / 90) : 1.06 + (1 - 1.06) * ((since - 90) / 80)
    ctx.translate(540, anchor.y)
    ctx.scale(sc, sc)
    ctx.translate(-540, -anchor.y)
  }
  const font = cssFont(m, px)
  const spacing = `${style.letter_spacing}px`
  const prep = (c: Ctx) => {
    c.font = font
    ;(c as Ctx & { letterSpacing?: string }).letterSpacing = spacing
    c.textBaseline = 'alphabetic'
    c.textAlign = 'left'
    c.lineJoin = 'round'
    c.miterLimit = 2
  }
  const blob = (c: Ctx, k: number, bord: number, color: string) => {
    c.fillStyle = color
    c.strokeStyle = color
    if (bord > 0) {
      c.lineWidth = bord * 2
      c.strokeText(words[k].text, pos[k].x, pos[k].y)
    }
    c.fillText(words[k].text, pos[k].x, pos[k].y)
  }
  const pill = !!style.highlight_box_color && !style.karaoke_fill

  // 0 plate: one translucent rounded box behind the whole line.
  if (style.line_box_color) {
    const l = layer(ctx)
    prep(l)
    words.forEach((_, k) => blob(l, k, style.line_box_padding, hexA(style.line_box_color, '#000000')))
    composite(ctx, style.line_box_opacity, blurDevice(ctx, 1))
  }
  // 1 shadow: the stroked text, offset down and blurred.
  if (style.shadow_opacity > 0) {
    const byAlpha = new Map<number, number[]>()
    words.forEach((_, k) => {
      let v = visibility(k)
      if (pill && state(k) === 'active') v *= 0.5
      const a = Math.round(style.shadow_opacity * v * 100) / 100
      if (a > 0) byAlpha.set(a, [...(byAlpha.get(a) ?? []), k])
    })
    for (const [a, ks] of byAlpha) {
      const l = layer(ctx)
      prep(l)
      l.translate(0, style.shadow_offset)
      ks.forEach((k) => blob(l, k, style.outline_width + style.shadow_spread, hexA(style.shadow_color, '#000000')))
      composite(ctx, a, blurDevice(ctx, style.shadow_blur))
    }
  }
  // 2 glow around the active word (or all words).
  if (style.glow_color) {
    const lit = words.map((_, k) => (state(k) === 'active' || !style.glow_active_only || style.karaoke_fill ? visibility(k) : 0))
    const ks = lit.map((v, k) => (v > 0 ? k : -1)).filter((k) => k >= 0)
    if (ks.length) {
      const l = layer(ctx)
      prep(l)
      ks.forEach((k) => blob(l, k, style.glow_radius, hexA(style.glow_color)))
      composite(ctx, style.glow_opacity, blurDevice(ctx, style.glow_blur))
    }
  }
  // 3 pill behind the active word (swells from pad/2 to pad over 80 ms).
  if (pill && active >= 0) {
    const pad = style.highlight_box_padding
    const p = Math.min(1, Math.max(0, (tms - activeStart) / 80))
    const bord = Math.max(1, Math.floor(pad / 2)) + (pad - Math.max(1, Math.floor(pad / 2))) * p
    prep(ctx)
    blob(ctx, active, bord, hexA(style.highlight_box_color))
  }
  // 4 face: crisp text with its stroke.
  const primary = hexA(style.primary_color)
  const highlight = hexA(style.highlight_color, '#FFE234')
  const drawFace = (c: Ctx, k: number, color: string, outline: number) => {
    if (outline > 0) {
      c.strokeStyle = hexA(style.outline_color, '#000000')
      c.lineWidth = outline * 2
      c.strokeText(words[k].text, pos[k].x, pos[k].y)
    }
    c.fillStyle = color
    c.fillText(words[k].text, pos[k].x, pos[k].y)
  }
  prep(ctx)
  words.forEach((w, k) => {
    const st = state(k)
    if (style.karaoke_fill) {
      // \kf: the colour sweeps from left to right while the word is spoken.
      const frac = Math.max(0, Math.min(1, (tms - w.start) / Math.max(10, w.sweep)))
      const dim = style.dim_opacity
      if (frac < 1) {
        if (dim < 0.999) {
          const l = layer(ctx)
          prep(l)
          drawFace(l, k, primary, style.outline_width)
          composite(ctx, dim, 0)
        } else drawFace(ctx, k, primary, style.outline_width)
      }
      if (frac > 0) {
        ctx.save()
        ctx.beginPath()
        ctx.rect(pos[k].x - style.outline_width, pos[k].y - fs * 1.5, L.widths[k] * frac + style.outline_width, fs * 2.5)
        ctx.clip()
        drawFace(ctx, k, highlight, style.outline_width)
        ctx.restore()
      }
      return
    }
    if (st === 'active') {
      const outline = pill ? 0 : style.outline_width
      let color = highlight
      if (style.color_transition && activeMs >= 150) {
        const p = Math.min(1, Math.max(0, (tms - activeStart) / (activeMs * 0.3)))
        color = mixHex(primary, highlight, p)
      }
      drawFace(ctx, k, color, outline)
      return
    }
    const v = visibility(k)
    if (v <= 0) return
    if (v < 0.999) {
      const l = layer(ctx)
      prep(l)
      drawFace(l, k, primary, style.outline_width)
      composite(ctx, v, 0)
    } else drawFace(ctx, k, primary, style.outline_width)
  })
  ctx.restore()
}

function mixHex(a: string, b: string, p: number) {
  const pa = [1, 3, 5].map((i) => parseInt(a.slice(i, i + 2), 16))
  const pb = [1, 3, 5].map((i) => parseInt(b.slice(i, i + 2), 16))
  return `rgb(${pa.map((v, i) => Math.round(v + (pb[i] - v) * p)).join(',')})`
}

// ---------------------------------------------------------------------------
// Title card and hook text (Pillow PNG overlays in the renderer)
// ---------------------------------------------------------------------------

function roundRect(ctx: Ctx, x: number, y: number, w: number, h: number, r: number) {
  ctx.beginPath()
  ctx.roundRect(x, y, w, h, r)
}

function titleFont(px: number) {
  const m = faceMetrics(TITLE_FACE)
  return `${px}px "${m.family}", ${FALLBACK_STACK}`
}

/** White rounded card with black text at y 110 (rendering_service._build_title_card). */
export function drawTitleCard(ctx: Ctx, text: string, y = 110) {
  const clean = String(text ?? '').split(/\s+/).filter(Boolean).join(' ').slice(0, 120)
  if (!clean) return
  let words = clean.split(' ')
  if (words.length < 2) words = [...words, ...words].slice(0, 2)
  else if (words.length > 7) words = words.slice(0, 7)
  const lines = words.length <= 3 ? [words.join(' ')] : [words.slice(0, Math.ceil(words.length / 2)).join(' '), words.slice(Math.ceil(words.length / 2)).join(' ')]
  const size = 42
  const padX = 28
  const padY = 20
  const spacing = Math.floor(size * 1.35)
  ctx.save()
  ctx.font = titleFont(size)
  ctx.textBaseline = 'top'
  const widths = lines.map((l) => ctx.measureText(l).width)
  const w = Math.max(...widths) + padX * 2
  const h = size + (lines.length - 1) * spacing + padY * 2
  const x = Math.round((1080 - w) / 2)
  ctx.fillStyle = 'rgba(255,255,255,0.95)'
  roundRect(ctx, x, y, w, h, 16)
  ctx.fill()
  ctx.fillStyle = '#000'
  lines.forEach((l, i) => ctx.fillText(l, x + (w - widths[i]) / 2, y + padY + i * spacing + size * 0.1))
  ctx.restore()
}

/** White bold text on a dark rounded plate (rendering_service._hook_overlay_image). */
export function drawHook(ctx: Ctx, text: string, position: number) {
  const clean = String(text ?? '').split(/\s+/).filter(Boolean).join(' ').slice(0, 120)
  if (!clean) return
  const size = 58
  ctx.save()
  ctx.font = titleFont(size)
  ctx.textBaseline = 'top'
  const maxW = Math.floor(1080 * 0.84)
  const lines: string[] = []
  let line = ''
  for (const word of clean.split(' ')) {
    const trial = line ? `${line} ${word}` : word
    if (line && ctx.measureText(trial).width > maxW) {
      lines.push(line)
      line = word
    } else line = trial
  }
  lines.push(line)
  const shown = lines.slice(0, 3)
  const widths = shown.map((l) => ctx.measureText(l).width)
  const lineH = Math.floor(size * 1.25)
  const w = Math.min(1080 - 20, Math.max(...widths) + 68)
  const h = lineH * shown.length + 44
  const pos = Math.min(1, Math.max(0, position))
  const y = Math.floor(Math.max(10, Math.min(1920 - h - 10, pos * 1920 - h / 2)))
  const x = Math.floor((1080 - w) / 2)
  ctx.fillStyle = 'rgba(12,12,12,0.8)'
  roundRect(ctx, x, y, w, h, 22)
  ctx.fill()
  ctx.lineJoin = 'round'
  ctx.lineWidth = 4
  ctx.strokeStyle = '#000'
  ctx.fillStyle = '#fff'
  shown.forEach((l, i) => {
    const lx = x + (w - widths[i]) / 2
    const ly = y + 22 + i * lineH + size * 0.1
    ctx.strokeText(l, lx, ly)
    ctx.fillText(l, lx, ly)
  })
  ctx.restore()
}
