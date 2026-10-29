// One proxy <video> drives everything: the source viewer shows it, the output
// canvas draws from it, and in "edit" mode playback follows the OUTPUT
// timeline (cut ranges skipped, speed via playbackRate, loop over the clip).
// Per-frame work runs in one requestAnimationFrame loop with plain callbacks,
// so React does not re-render per frame.
import { TimeMap } from '@/lib/clipeditor'

export interface FrameTick {
  /** Source seconds at the playhead. */
  src: number
  /** Clip seconds (output timeline, clamped). */
  out: number
  playing: boolean
}

export interface PlayerModel {
  tm: TimeMap
  start: number
  end: number
  proxyStart: number
  proxyEnd: number
  speed: number
}

export type PlayMode = 'edit' | 'source'

export class Player {
  video: HTMLVideoElement | null = null
  model: PlayerModel = { tm: new TimeMap([]), start: 0, end: 0, proxyStart: 0, proxyEnd: 0, speed: 1 }
  mode: PlayMode = 'edit'
  loop = true
  private raf = 0
  private frameFns = new Set<(t: FrameTick) => void>()
  private statusFns = new Set<() => void>()
  private dirty = true
  private lastStatus = 0
  private lastSrc = -1
  private pendingSeek: number | null = null
  private firstLoad = true

  attach(v: HTMLVideoElement | null) {
    if (this.video === v) return
    this.video = v
    if (v) {
      const on = () => {
        this.dirty = true
        this.emitStatus()
      }
      for (const ev of ['play', 'pause', 'seeked', 'loadeddata', 'ratechange', 'ended', 'waiting', 'playing']) v.addEventListener(ev, on)
      v.addEventListener('emptied', () => {
        this.firstLoad = true
      })
      v.addEventListener('loadedmetadata', () => {
        if (this.pendingSeek !== null) {
          const s = this.pendingSeek
          this.pendingSeek = null
          this.seekSource(s)
        } else if (this.firstLoad) this.seekSource(this.model.start + 0.01)
        this.firstLoad = false
        on()
      })
      this.applyRate()
    }
  }

  start() {
    if (this.raf) return
    const loop = () => {
      this.raf = requestAnimationFrame(loop)
      this.tick()
    }
    this.raf = requestAnimationFrame(loop)
  }

  stop() {
    cancelAnimationFrame(this.raf)
    this.raf = 0
  }

  setModel(m: PlayerModel) {
    this.model = m
    this.applyRate()
    this.dirty = true
  }

  setLoop(v: boolean) {
    this.loop = v
    this.dirty = true
    this.emitStatus()
  }

  setMode(mode: PlayMode) {
    this.mode = mode
    this.applyRate()
    this.dirty = true
    this.emitStatus()
  }

  /** Redraw on the next frame (draft changed, a drag moved…). */
  invalidate() {
    this.dirty = true
  }

  onFrame(fn: (t: FrameTick) => void) {
    this.frameFns.add(fn)
    this.dirty = true
    return () => {
      this.frameFns.delete(fn)
    }
  }

  /** Coarse updates (play state, ~8 per second while playing) for React. */
  subscribe = (fn: () => void) => {
    this.statusFns.add(fn)
    return () => {
      this.statusFns.delete(fn)
    }
  }

  private emitStatus() {
    this.lastStatus = performance.now()
    this.statusVersion++
    this.statusFns.forEach((f) => f())
  }
  statusVersion = 0
  getStatus = () => this.statusVersion

  get playing() {
    const v = this.video
    return !!v && !v.paused && !v.ended
  }

  get src(): number {
    const v = this.video
    if (!v) return this.model.start
    if (this.pendingSeek !== null) return this.pendingSeek
    return this.model.proxyStart + (v.currentTime || 0)
  }

  get out(): number {
    return this.model.tm.toOutputClamped(this.src)
  }

  private applyRate() {
    const v = this.video
    if (!v) return
    const rate = this.mode === 'edit' ? this.model.speed || 1 : 1
    if (Math.abs(v.playbackRate - rate) > 1e-3) v.playbackRate = rate
    ;(v as HTMLVideoElement & { preservesPitch?: boolean }).preservesPitch = true
  }

  seekSource(t: number) {
    const v = this.video
    const { proxyStart, proxyEnd } = this.model
    const c = Math.max(proxyStart, Math.min(proxyEnd - 0.04, t))
    if (!v || v.readyState < 1) {
      this.pendingSeek = c
      this.dirty = true
      this.emitStatus()
      return
    }
    v.currentTime = Math.max(0, c - proxyStart)
    this.dirty = true
    this.emitStatus()
  }

  seekOutput(o: number) {
    const { tm } = this.model
    this.seekSource(tm.toSource(Math.max(0, Math.min(tm.duration - 0.01, o))))
  }

  play() {
    const v = this.video
    if (!v) return
    if (this.mode === 'edit') {
      const { tm } = this.model
      const s = this.src
      const k = tm.pieceAt(s)
      const last = tm.keeps[tm.keeps.length - 1]
      if (k < 0 || (last && s >= last[1] - 0.05)) {
        const nxt = tm.nextKept(s)
        this.seekSource(nxt !== null && !(last && s >= last[1] - 0.05) ? nxt : tm.keeps[0]?.[0] ?? this.model.start)
      }
    }
    this.applyRate()
    void v.play().catch(() => undefined)
  }

  pause() {
    this.video?.pause()
  }

  toggle() {
    if (this.playing) this.pause()
    else this.play()
  }

  private tick() {
    const v = this.video
    const playing = this.playing
    if (v && playing && this.mode === 'edit') {
      // follow the output timeline: jump over cuts, loop at the end
      const { tm } = this.model
      const s = this.model.proxyStart + v.currentTime
      const eps = 0.012
      let k = -1
      for (let i = 0; i < tm.keeps.length; i++) {
        const [a, b] = tm.keeps[i]
        if (s >= a - 0.05 && s < b - eps) {
          k = i
          break
        }
      }
      if (k < 0) {
        const nxt = tm.keeps.find(([a]) => a > s - 0.05)
        if (nxt && s < nxt[0]) v.currentTime = nxt[0] - this.model.proxyStart
        else if (nxt && s >= nxt[0]) {
          /* inside the start tolerance */
        } else if (this.loop && tm.keeps.length) v.currentTime = tm.keeps[0][0] - this.model.proxyStart
        else {
          v.pause()
          if (tm.keeps.length) v.currentTime = tm.keeps[tm.keeps.length - 1][1] - this.model.proxyStart - 0.02
        }
      }
    }
    if (v && playing && this.mode === 'source' && this.model.proxyStart + v.currentTime >= this.model.proxyEnd - 0.05) v.pause()
    const src = this.src
    if (src !== this.lastSrc || this.dirty) {
      this.lastSrc = src
      this.dirty = false
      const t: FrameTick = { src, out: this.model.tm.toOutputClamped(src), playing }
      this.frameFns.forEach((f) => f(t))
    }
    if (playing && performance.now() - this.lastStatus > 120) this.emitStatus()
  }
}
