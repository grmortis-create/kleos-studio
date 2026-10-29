// The engine's caption faces (clipengine/app/vendor/assets/fonts, SIL OFL),
// loaded on demand for the live preview. libass sizes a face so that its OS/2
// winAscent + winDescent equals the font size, so the preview reads those
// metrics from the file and draws at the same size as the render.
import antonUrl from './fonts/Anton-Regular.ttf?url'
import archivoUrl from './fonts/ArchivoBlack-Regular.ttf?url'
import instrumentUrl from './fonts/InstrumentSerif-Italic.ttf?url'
import montBlackUrl from './fonts/Montserrat-Black.ttf?url'
import montXBoldUrl from './fonts/Montserrat-ExtraBold.ttf?url'
import popBlackUrl from './fonts/Poppins-Black.ttf?url'
import popXBoldUrl from './fonts/Poppins-ExtraBold.ttf?url'

export interface FaceMetrics {
  /** CSS family registered for the face. */
  family: string
  /** Em size per libass font-size unit (unitsPerEm / (winAscent + winDescent)). */
  em: number
  /** Baseline below the line top, per font-size unit. */
  ascent: number
}

const FACES: Record<string, string> = {
  'montserrat black': montBlackUrl,
  'montserrat extrabold': montXBoldUrl,
  'poppins black': popBlackUrl,
  'poppins extrabold': popXBoldUrl,
  anton: antonUrl,
  'archivo black': archivoUrl,
  'instrument serif italic': instrumentUrl,
  'instrument serif': instrumentUrl,
}

/** Heavy system faces the engine falls back to for Greek / Cyrillic (font_fallback.py). */
export const FALLBACK_STACK = '"Segoe UI Black", "Arial Black", "Segoe UI", Arial, sans-serif'

const DEFAULT_METRICS = { em: 0.82, ascent: 0.79 }
const loaded = new Map<string, FaceMetrics>()
const pending = new Map<string, Promise<FaceMetrics>>()
const listeners = new Set<() => void>()

function familyOf(name: string) {
  return `KCE ${name.replace(/[^A-Za-z0-9 ]/g, '')}`
}

/** OS/2 winAscent/winDescent and head.unitsPerEm of a TrueType file. */
function readMetrics(buf: ArrayBuffer): { em: number; ascent: number } | null {
  try {
    const v = new DataView(buf)
    const n = v.getUint16(4)
    const tables = new Map<string, number>()
    for (let i = 0; i < n; i++) {
      const o = 12 + 16 * i
      const tag = String.fromCharCode(v.getUint8(o), v.getUint8(o + 1), v.getUint8(o + 2), v.getUint8(o + 3))
      tables.set(tag, v.getUint32(o + 8))
    }
    const head = tables.get('head')
    const os2 = tables.get('OS/2')
    if (head === undefined || os2 === undefined) return null
    const upem = v.getUint16(head + 18)
    const winA = v.getUint16(os2 + 74)
    const winD = v.getUint16(os2 + 76)
    if (!upem || !(winA + winD)) return null
    return { em: upem / (winA + winD), ascent: winA / (winA + winD) }
  } catch {
    return null
  }
}

/** Metrics of a caption face; starts loading it when needed (the preview redraws on load). */
export function faceMetrics(fontName: string): FaceMetrics {
  const key = String(fontName || 'Montserrat Black').toLowerCase()
  const hit = loaded.get(key)
  if (hit) return hit
  void loadFace(fontName)
  return { family: 'Inter Variable', ...DEFAULT_METRICS }
}

export function loadFace(fontName: string): Promise<FaceMetrics> {
  const key = String(fontName || 'Montserrat Black').toLowerCase()
  const hit = loaded.get(key)
  if (hit) return Promise.resolve(hit)
  const p = pending.get(key)
  if (p) return p
  const url = FACES[key] ?? FACES['montserrat black']
  const family = familyOf(key in FACES ? fontName : 'Montserrat Black')
  const job = (async () => {
    let m = DEFAULT_METRICS
    try {
      const buf = await (await fetch(url)).arrayBuffer()
      m = readMetrics(buf) ?? DEFAULT_METRICS
      const face = new FontFace(family, buf)
      await face.load()
      document.fonts.add(face)
    } catch {
      /* the system fallback draws it */
    }
    const out = { family, ...m }
    loaded.set(key, out)
    listeners.forEach((l) => l())
    return out
  })()
  pending.set(key, job)
  return job
}

/** Called whenever a face finished loading. */
export function onFacesLoaded(fn: () => void): () => void {
  listeners.add(fn)
  return () => listeners.delete(fn)
}

/** CSS font shorthand for a caption face at px size. */
export function cssFont(m: FaceMetrics, px: number): string {
  return `${px.toFixed(2)}px "${m.family}", ${FALLBACK_STACK}`
}

/** The title card / hook text face (Montserrat Black, as the renderer's _resolve_font). */
export const TITLE_FACE = 'Montserrat Black'
