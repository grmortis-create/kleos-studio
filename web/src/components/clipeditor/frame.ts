// Where the source lands on the 9:16 output at a source time: the crop
// panels of single / split keyframes (exactly the render's interpolation),
// the whole frame over a blurred copy for fit, and the analyzer's views for
// the smart layout (an approximation of the engine's per-shot framing).
import { boxAt, type Box, type Draft, type EngineProject, type Shot } from '@/lib/clipeditor'
import { FILL_ANCHOR, SPLIT_ANCHOR, fitAnchor, type Anchor } from './captions'

export interface PanelView {
  /** Normalized source box. */
  src: Box
  /** Destination rect in 1080x1920 output px. */
  dst: [number, number, number, number]
}

export interface FrameLayout {
  kind: 'crop' | 'fit'
  views: PanelView[]
  /** The framing is the engine's own (smart layout / face tracking): approximate. */
  approx: boolean
  anchor: Anchor
}

const even = (v: number) => Math.max(2, Math.floor(v / 2) * 2)

/** Fit: whole frame scaled to the width, centred (layout_renderer.letterbox_geometry). */
export function fitLayout(W: number, H: number, approx = false): FrameLayout {
  const scaled = Math.min(1920, even((1080 * H) / W + 1))
  const y = Math.floor((1920 - scaled) / 2)
  return { kind: 'fit', views: [{ src: [0, 0, 1, 1], dst: [0, y, 1080, scaled] }], approx, anchor: fitAnchor(W, H) }
}

/** The shot at t (the nearest one in the padding around the analysed range). */
function shotAt(shots: Shot[], t: number): Shot | undefined {
  const hit = shots.find((s) => s.start - 1e-3 <= t && t < s.end + 1e-3)
  if (hit || !shots.length) return hit
  let best = shots[0]
  let bestD = Infinity
  for (const s of shots) {
    const d = t < s.start ? s.start - t : t - s.end
    if (d < bestD) {
      bestD = d
      best = s
    }
  }
  return bestD < 30 ? best : undefined
}

function lerpPanels(views: { t: number; panels: number[][] }[], t: number): number[][] | null {
  if (!views.length) return null
  if (t <= views[0].t) return views[0].panels
  for (let k = 1; k < views.length; k++) {
    const a = views[k - 1]
    const b = views[k]
    if (t < b.t) {
      if (a.panels.length !== b.panels.length) return a.panels
      const p = (t - a.t) / Math.max(1e-6, b.t - a.t)
      return a.panels.map((pa, j) => pa.map((v, c) => v + (b.panels[j][c] - v) * p))
    }
  }
  return views[views.length - 1].panels
}

/** The analyzer's framing of a shot at t (smart layout). */
function analyzerLayout(p: EngineProject, t: number): FrameLayout | null {
  const { width: W, height: H } = p.source
  const shot = shotAt(p.analysis.shots ?? [], t)
  if (!shot) return null
  if (shot.layout === 'screen' && !shot.content_box) return fitLayout(W, H, true)
  const panels = lerpPanels(shot.views ?? [], t)
  if (!panels?.length) return shot.layout === 'screen' ? fitLayout(W, H, true) : null
  const heights = panels.map((b) => (1080 * (b[3] * H)) / Math.max(1e-6, b[2] * W))
  const total = heights.reduce((s, h) => s + h, 0)
  if (Math.abs(total / 1920 - 1) < 0.04) {
    let y = 0
    const views = panels.map((b, j) => {
      const h = j === panels.length - 1 ? 1920 - y : Math.round((heights[j] * 1920) / total)
      const v: PanelView = { src: [b[0], b[1], b[2], b[3]], dst: [0, y, 1080, h] }
      y += h
      return v
    })
    const anchor = panels.length >= 2 ? { align: 5 as const, y: views[0].dst[3] } : FILL_ANCHOR
    return { kind: 'crop', views, approx: true, anchor }
  }
  if (panels.length === 1) {
    // a content inset or the whole frame, fitted over a blurred copy
    const b = panels[0]
    const scale = Math.min(1080 / (b[2] * W), 1920 / (b[3] * H))
    const fw = Math.min(1080, even(b[2] * W * scale))
    const fh = Math.min(1920, even(b[3] * H * scale))
    const dy = Math.floor((1920 - fh) / 2)
    const bar = 1920 - (dy + fh)
    return {
      kind: 'fit',
      views: [{ src: [b[0], b[1], b[2], b[3]], dst: [Math.floor((1080 - fw) / 2), dy, fw, fh] }],
      approx: true,
      anchor: bar >= 200 ? { align: 2, y: 1920 - Math.floor(bar * 0.55) } : FILL_ANCHOR,
    }
  }
  return null
}

export interface FrameOverride {
  /** A crop being dragged: track index → box. */
  boxes?: Partial<Record<number, Box>>
}

/** The output framing of the draft at source time t. */
export function frameLayout(d: Draft, p: EngineProject, t: number, ov?: FrameOverride): FrameLayout {
  const { width: W, height: H } = p.source
  const pick = (j: number, box: Box) => ov?.boxes?.[j] ?? box
  if (d.layout === 'fit') return fitLayout(W, H)
  if (d.layout === 'split') {
    const tracks = d.split_keyframes ?? p.suggested.split
    return {
      kind: 'crop',
      views: [0, 1].map((j) => ({ src: pick(j, boxAt(tracks[j], t)), dst: [0, j * 960, 1080, 960] as [number, number, number, number] })),
      approx: false,
      anchor: SPLIT_ANCHOR,
    }
  }
  if (d.layout === 'single') {
    if (d.crop_keyframes?.length) return { kind: 'crop', views: [{ src: pick(0, boxAt(d.crop_keyframes, t)), dst: [0, 0, 1080, 1920] }], approx: false, anchor: FILL_ANCHOR }
    // face tracking: the analyzer's single crops, else the suggested track
    const a = analyzerLayout(p, t)
    const box = a && a.kind === 'crop' && a.views.length === 1 ? a.views[0].src : boxAt(p.suggested.single, t)
    return { kind: 'crop', views: [{ src: pick(0, box), dst: [0, 0, 1080, 1920] }], approx: !ov?.boxes?.[0], anchor: FILL_ANCHOR }
  }
  return analyzerLayout(p, t) ?? { kind: 'crop', views: [{ src: boxAt(p.suggested.single, t), dst: [0, 0, 1080, 1920] }], approx: true, anchor: FILL_ANCHOR }
}

// ---------------------------------------------------------------------------
// Drawing the frame
// ---------------------------------------------------------------------------

let blurCanvas: HTMLCanvasElement | null = null

/** Draws the video through the layout onto ctx (already scaled to 1080x1920 units). */
export function drawFrame(ctx: CanvasRenderingContext2D, video: HTMLVideoElement, lay: FrameLayout) {
  const vw = video.videoWidth
  const vh = video.videoHeight
  ctx.fillStyle = '#000'
  ctx.fillRect(0, 0, 1080, 1920)
  if (!vw || !vh || video.readyState < 2) return
  if (lay.kind === 'fit') {
    // background: a 9:16 centre crop, blurred at a small size and darkened
    const bw = Math.min(vw, (vh * 1080) / 1920)
    const bh = bw === vw ? Math.min(vh, (vw * 1920) / 1080) : vh
    if (!blurCanvas) blurCanvas = document.createElement('canvas')
    blurCanvas.width = 68
    blurCanvas.height = 120
    const b = blurCanvas.getContext('2d')!
    b.filter = 'blur(2.5px)'
    b.drawImage(video, (vw - bw) / 2, (vh - bh) / 2, bw, bh, -6, -6, 80, 132)
    b.filter = 'none'
    ctx.save()
    ctx.imageSmoothingQuality = 'high'
    ctx.drawImage(blurCanvas, 0, 0, 1080, 1920)
    ctx.fillStyle = 'rgba(0,0,0,0.09)'
    ctx.fillRect(0, 0, 1080, 1920)
    ctx.restore()
  }
  for (const v of lay.views) {
    const [x, y, w, h] = v.src
    const [dx, dy, dw, dh] = v.dst
    const sx = Math.max(0, x * vw)
    const sy = Math.max(0, y * vh)
    const sw = Math.min(vw - sx, w * vw)
    const sh = Math.min(vh - sy, h * vh)
    if (sw > 1 && sh > 1) ctx.drawImage(video, sx, sy, sw, sh, dx, dy, dw, dh)
  }
}
