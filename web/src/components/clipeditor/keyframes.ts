// Keyframe edits on the draft (single crop track or the two split tracks).
import { boxAt, clamp, fitBox, maxBoxSize, MIN_CROP_PX, r3, r5, type Box, type Draft, type Ease, type EngineProject, type Keyframe, type SplitTracks } from '@/lib/clipeditor'

/** Keyframes closer than this are the same keyframe (the engine needs 0.04 s apart). */
export const KF_SNAP = 0.04

export function aspectOf(p: EngineProject, layout: Draft['layout']) {
  return layout === 'split' ? p.limits.split_box_aspect : p.limits.single_box_aspect
}

/** The editable track of the draft (null: none yet — face tracking / default split). */
export function trackOf(d: Draft, track: number): Keyframe[] | null {
  if (d.layout === 'split') return d.split_keyframes?.[track] ?? null
  if (d.layout === 'single') return d.crop_keyframes
  return null
}

/** The track as the preview uses it (defaults filled in). */
export function effectiveTrack(d: Draft, p: EngineProject, track: number): Keyframe[] {
  if (d.layout === 'split') return (d.split_keyframes ?? p.suggested.split)[track]
  return d.crop_keyframes?.length ? d.crop_keyframes : p.suggested.single
}

function withTrack(d: Draft, p: EngineProject, track: number, kfs: Keyframe[]): Draft {
  if (d.layout === 'split') {
    const both = (d.split_keyframes ?? (p.suggested.split.map((tr) => tr.map((k) => ({ ...k }))) as SplitTracks)).map((tr) => [...tr]) as SplitTracks
    both[track] = kfs
    return { ...d, split_keyframes: both }
  }
  return { ...d, layout: 'single', crop_keyframes: kfs.length ? kfs : null }
}

const kf = (t: number, b: Box, ease: Ease): Keyframe => ({ t: r3(t), x: r5(b[0]), y: r5(b[1]), w: r5(b[2]), h: r5(b[3]), ease })

/** Index of the keyframe at t (within KF_SNAP) or -1. */
export function kfIndexAt(track: Keyframe[] | null, t: number): number {
  if (!track) return -1
  let best = -1
  let bestD = KF_SNAP
  track.forEach((k, i) => {
    const dd = Math.abs(k.t - t)
    if (dd < bestD) {
      bestD = dd
      best = i
    }
  })
  return best
}

/** Add (or replace) a keyframe at t with box b. */
export function upsertKeyframe(d: Draft, p: EngineProject, track: number, t: number, b: Box, ease?: Ease): Draft {
  const cur = trackOf(d, track) ?? []
  const i = kfIndexAt(cur, t)
  let next: Keyframe[]
  if (i >= 0) next = cur.map((k, j) => (j === i ? kf(k.t, b, ease ?? k.ease) : k))
  else {
    // a new keyframe keeps the ease of the span it lands in
    const prev = [...cur].reverse().find((k) => k.t < t)
    next = [...cur, kf(t, b, ease ?? prev?.ease ?? 'ease_in_out')].sort((x, y) => x.t - y.t)
  }
  if (next.length > p.limits.max_keyframes) return d
  return withTrack(d, p, track, next)
}

/** Move the crop: one or no keyframe → the static crop moves; several → keyframe at the playhead. */
export function setBoxAt(d: Draft, p: EngineProject, track: number, t: number, b: Box): Draft {
  const cur = trackOf(d, track)
  if (!cur || cur.length === 0) return withTrack(d, p, track, [kf(d.layout === 'split' ? d.start_sec : t, b, 'ease_in_out')])
  if (cur.length === 1) return withTrack(d, p, track, [kf(cur[0].t, b, cur[0].ease)])
  return upsertKeyframe(d, p, track, t, b)
}

export function deleteKeyframe(d: Draft, p: EngineProject, track: number, idx: number): Draft {
  const cur = trackOf(d, track)
  if (!cur || idx < 0 || idx >= cur.length) return d
  const next = cur.filter((_, j) => j !== idx)
  if (d.layout === 'split' && !next.length) return d // a split panel needs at least one keyframe
  return withTrack(d, p, track, next)
}

export function setEase(d: Draft, p: EngineProject, track: number, idx: number, ease: Ease): Draft {
  const cur = trackOf(d, track)
  if (!cur || !cur[idx]) return d
  return withTrack(d, p, track, cur.map((k, j) => (j === idx ? { ...k, ease } : k)))
}

/** Move a keyframe in time (kept between its neighbours, 0.04 s apart). */
export function moveKeyframe(d: Draft, p: EngineProject, track: number, idx: number, t: number): Draft {
  const cur = trackOf(d, track)
  if (!cur || !cur[idx]) return d
  const lo = idx > 0 ? cur[idx - 1].t + KF_SNAP : 0
  const hi = idx + 1 < cur.length ? cur[idx + 1].t - KF_SNAP : p.source.duration
  const nt = r3(clamp(t, lo, hi))
  return withTrack(d, p, track, cur.map((k, j) => (j === idx ? { ...k, t: nt } : k)))
}

/** The box the user sees at t for a track (the dragged one wins). */
export function currentBox(d: Draft, p: EngineProject, track: number, t: number): Box {
  return boxAt(effectiveTrack(d, p, track), t)
}

/** Move a box by (dx, dy) (normalized) inside the frame. */
export function moveBox(b: Box, dx: number, dy: number): Box {
  return [r5(clamp(b[0] + dx, 0, 1 - b[2])), r5(clamp(b[1] + dy, 0, 1 - b[3])), b[2], b[3]]
}

/**
 * Resize a box from a corner with the panel aspect locked: the opposite corner
 * stays, the size follows the pointer (normalized px, py), never below 160
 * source pixels high or outside the frame.
 */
export function resizeBox(b: Box, corner: 'nw' | 'ne' | 'sw' | 'se', px: number, py: number, W: number, H: number, aspect: number): Box {
  const [x, y, w, h] = b
  const ax = corner === 'nw' || corner === 'sw' ? x + w : x
  const ay = corner === 'nw' || corner === 'ne' ? y + h : y
  const left = corner === 'nw' || corner === 'sw'
  const up = corner === 'nw' || corner === 'ne'
  const wantW = Math.abs(px - ax)
  const wantH = Math.abs(py - ay)
  const k = (H * aspect) / W // w = h * k
  let nh = Math.max(wantH, wantW / k)
  const [mw, mh] = maxBoxSize(W, H, aspect)
  const roomW = left ? ax : 1 - ax
  const roomH = up ? ay : 1 - ay
  nh = Math.min(nh, mh, roomH, roomW / k, mw / k)
  nh = Math.max(nh, MIN_CROP_PX / H)
  const nw = nh * k
  const nx = left ? ax - nw : ax
  const ny = up ? ay - nh : ay
  return [r5(clamp(nx, 0, 1 - nw)), r5(clamp(ny, 0, 1 - nh)), r5(nw), r5(nh)]
}

/** Zoom a box around its centre (factor > 1 = closer). */
export function zoomBox(b: Box, factor: number, W: number, H: number, aspect: number): Box {
  return fitBox(W, H, aspect, b[0] + b[2] / 2, b[1] + b[3] / 2, b[3] / factor)
}
