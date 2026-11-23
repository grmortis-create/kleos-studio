// A YouTube video id from a link or a text (the same rules as youtube.ParseVideoID
// on the server): watch?v=, youtu.be/, /shorts/, /embed/, /live/, YouTube Studio
// links (studio.youtube.com/video/<id>/edit), a link inside other text, or a bare id.
const ID = /^[A-Za-z0-9_-]{11}$/

function fromUrl(s: string): string | null {
  let u: URL
  try {
    u = new URL(/^https?:\/\//i.test(s) ? s : `https://${s.replace(/^\/\//, '')}`)
  } catch {
    return null
  }
  const host = u.hostname.toLowerCase().replace(/^www\./, '')
  const segs = u.pathname.split('/').filter(Boolean)
  if (host === 'youtu.be') return segs[0] && ID.test(segs[0]) ? segs[0] : null
  const yt = ['youtube.com', 'm.youtube.com', 'music.youtube.com', 'youtube-nocookie.com'].includes(host) || host.endsWith('.youtube.com')
  if (!yt) return null
  const v = u.searchParams.get('v')
  if (v && ID.test(v)) return v
  if (segs.length >= 2 && ID.test(segs[1])) {
    const first = segs[0].toLowerCase()
    if (['shorts', 'embed', 'live', 'v', 'e', 'watch'].includes(first)) return segs[1]
    if (first === 'video' && host.startsWith('studio.')) return segs[1]
  }
  return null
}

/** The video id in the text, or null. */
export function videoIdFrom(text: string): string | null {
  const s = (text ?? '').trim().replace(/^["'<([]+|["'>)\]]+$/g, '')
  if (!s) return null
  if (ID.test(s)) return s
  if (/\s/.test(s)) {
    for (const w of s.split(/\s+/)) {
      if (/youtu/i.test(w)) {
        const id = videoIdFrom(w)
        if (id) return id
      }
    }
    return null
  }
  return fromUrl(s)
}

/** True when the text holds a YouTube video link (a bare id does not count: too many words look like one). */
export function hasVideoLink(text: string): boolean {
  return /youtu/i.test(text ?? '') && videoIdFrom(text) !== null
}
