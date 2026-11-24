// ViewForge online pages. The studio uploads an encrypted page for each
// creator; the creator opens a private link. The key is in the part of the
// link after "#", which browsers do not send, so this service cannot read
// the pages. A page deletes itself after 7 days without an update: YouTube's
// rules ask for deletion within 7 days after a creator removes the access.
//
// The preview card of a link (the title, text and picture that Instagram,
// WhatsApp or Messenger show) is NOT encrypted, because these apps must read
// it. The studio puts only public data in it: the channel name, the title of a
// public video and a YouTube picture.

const PAGE_TTL_SECONDS = 7 * 24 * 3600
const MAX_BODY_BYTES = 2 * 1024 * 1024
const MAX_MEDIA_BYTES = 24 * 1024 * 1024 // a value of KV can be 25 MiB
const MEDIA_RE = /^[1-9][0-9]?$/
const ID_RE = /^[A-Za-z0-9_-]{22}$/
const B64_RE = /^[A-Za-z0-9_-]+$/
// A card shows only a YouTube picture: a video thumbnail or a channel picture.
const CARD_IMAGE_RE = /^https:\/\/(i[0-9]?\.ytimg\.com|yt3\.googleusercontent\.com|yt3\.ggpht\.com)\/[^\s"'<>\\]{1,450}$/

const SHELL = `<!doctype html>
<html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<meta name="robots" content="noindex"><meta name="referrer" content="no-referrer"><meta name="theme-color" content="#7c5cff">
<title>ViewForge</title><link rel="manifest" href="/manifest.webmanifest"><link rel="apple-touch-icon" href="/apple-touch-icon.png">
<style>
:root{color-scheme:light dark}
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;font:15px/1.5 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;background:#f5f5f7;color:#14141a;padding:24px;box-sizing:border-box}
@media (prefers-color-scheme:dark){body{background:#0d0d11;color:#f3f3f6}}
#boot{max-width:360px;text-align:center}
#boot img{width:64px;height:64px;border-radius:16px;margin-bottom:14px}
#boot input{width:100%;box-sizing:border-box;padding:11px;border-radius:10px;border:1px solid #8a8a94;margin:12px 0 8px;font:inherit;background:transparent;color:inherit}
#boot button{width:100%;padding:11px;border:0;border-radius:10px;background:#7c5cff;color:#fff;font:inherit;font-weight:600}
</style></head><body><div id="boot"><img src="/icon-192.png" alt=""><div id="msg">...</div></div><script src="/app.js"></script></body></html>`

function esc(s) {
  return String(s).replace(/[&<>"']/g, (ch) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[ch])
}

/** Keeps the safe part of a preview card from the studio, or null. */
function cleanCard(c) {
  if (!c || typeof c !== 'object') return null
  const str = (v, n) => (typeof v === 'string' ? v.replace(/[\u0000-\u001f\u007f]/g, ' ').trim().slice(0, n) : '')
  const card = { title: str(c.title, 120), description: str(c.description, 300), site: str(c.site, 60), lang: c.lang === 'en' ? 'en' : 'el' }
  const image = str(c.image, 500)
  if (CARD_IMAGE_RE.test(image)) card.image = image
  return card.title ? card : null
}

/** The page shell with the tags of its preview card (Open Graph). */
function shellFor(card, url) {
  const title = card?.title || 'ViewForge'
  const site = card?.site || 'ViewForge'
  const image = card?.image || url.origin + '/icon-512.png'
  const tags = [
    ['property', 'og:type', 'website'],
    ['property', 'og:site_name', site],
    ['property', 'og:title', title],
    ['property', 'og:url', url.origin + url.pathname],
    ['property', 'og:image', image],
    ['property', 'og:image:alt', title],
    ['property', 'og:locale', card?.lang === 'en' ? 'en_US' : 'el_GR'],
    ['name', 'twitter:card', card?.image ? 'summary_large_image' : 'summary'],
    ['name', 'twitter:title', title],
    ['name', 'twitter:image', image],
  ]
  if (card?.description) tags.push(['name', 'description', card.description], ['property', 'og:description', card.description], ['name', 'twitter:description', card.description])
  const head = '<title>' + esc(title) + '</title>' + tags.map(([k, n, v]) => '<meta ' + k + '="' + n + '" content="' + esc(v) + '">').join('')
  return SHELL.replace('<title>ViewForge</title>', () => head)
}

const CSP = [
  "default-src 'none'",
  "script-src 'self'",
  "style-src 'unsafe-inline'",
  'img-src https: data:',
  'media-src blob:',
  "connect-src 'self'",
  "manifest-src 'self'",
  "base-uri 'none'",
  "form-action 'none'",
  "frame-ancestors 'none'",
].join('; ')

const PRIVATE_HEADERS = {
  'Cache-Control': 'no-store',
  'Referrer-Policy': 'no-referrer',
  'X-Content-Type-Options': 'nosniff',
  'X-Robots-Tag': 'noindex',
}

function json(status, body) {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json', ...PRIVATE_HEADERS } })
}

/** Compares the upload token in constant time. */
async function authorized(request, env) {
  if (!env.UPLOAD_TOKEN) return false
  const given = (request.headers.get('Authorization') || '').replace(/^Bearer /, '')
  const enc = new TextEncoder()
  const [a, b] = await Promise.all([crypto.subtle.digest('SHA-256', enc.encode(given)), crypto.subtle.digest('SHA-256', enc.encode(env.UPLOAD_TOKEN))])
  return crypto.subtle.timingSafeEqual(a, b)
}

async function handleApi(request, env, parts) {
  if (!(await authorized(request, env))) return json(401, { error: 'not authorized' })
  if (parts[1] === 'health' && request.method === 'GET') return json(200, { ok: true })
  const id = parts[2]
  // The videos of a page: encrypted with the key of the page, like the page itself.
  if (parts[1] === 'media' && ID_RE.test(id || '') && MEDIA_RE.test(parts[3] || '')) {
    if (request.method !== 'PUT') return json(405, { error: 'method not allowed' })
    const buf = await request.arrayBuffer()
    if (buf.byteLength > MAX_MEDIA_BYTES) return json(413, { error: 'the video is too large' })
    if (buf.byteLength < 29) return json(400, { error: 'send an encrypted video' })
    await env.PAGES.put('media:' + id + ':' + parts[3], buf, { expirationTtl: PAGE_TTL_SECONDS })
    return json(200, { ok: true })
  }
  if (parts[1] !== 'pages' || !ID_RE.test(id || '')) return json(404, { error: 'not found' })
  if (request.method === 'DELETE') {
    await env.PAGES.delete('page:' + id)
    await env.PAGES.delete('card:' + id)
    const media = await env.PAGES.list({ prefix: 'media:' + id + ':' })
    await Promise.all(media.keys.map((k) => env.PAGES.delete(k.name)))
    return json(200, { ok: true })
  }
  if (request.method !== 'PUT') return json(405, { error: 'method not allowed' })
  const text = await request.text()
  if (text.length > MAX_BODY_BYTES) return json(413, { error: 'the page is too large' })
  let body
  try {
    body = JSON.parse(text)
  } catch {
    return json(400, { error: 'send JSON' })
  }
  if (!B64_RE.test(body.iv || '') || !B64_RE.test(body.ct || '')) return json(400, { error: 'send an encrypted page' })
  const at = new Date().toISOString()
  await env.PAGES.put('page:' + id, JSON.stringify({ iv: body.iv, ct: body.ct, z: body.z ? 1 : 0, at }), { expirationTtl: PAGE_TTL_SECONDS })
  const card = cleanCard(body.card)
  if (card) await env.PAGES.put('card:' + id, JSON.stringify(card), { expirationTtl: PAGE_TTL_SECONDS })
  return json(200, { ok: true, at })
}

export default {
  async fetch(request, env) {
    const url = new URL(request.url)
    const parts = url.pathname.split('/').filter(Boolean)

    if (parts[0] === 'api') return handleApi(request, env, parts)

    if (parts[0] === 'c' && ID_RE.test(parts[1] || '') && request.method === 'GET') {
      if (parts.length === 2) {
        let card = null
        try {
          card = await env.PAGES.get('card:' + parts[1], 'json')
        } catch {
          card = null
        }
        return new Response(shellFor(card, url), { headers: { 'Content-Type': 'text/html; charset=utf-8', 'Content-Security-Policy': CSP, ...PRIVATE_HEADERS } })
      }
      if (parts.length === 4 && parts[2] === 'm' && MEDIA_RE.test(parts[3])) {
        const video = await env.PAGES.get('media:' + parts[1] + ':' + parts[3], 'arrayBuffer')
        if (!video) return json(404, { error: 'no video' })
        return new Response(video, { headers: { 'Content-Type': 'application/octet-stream', ...PRIVATE_HEADERS } })
      }
      if (parts.length === 3 && parts[2] === 'data') {
        const page = await env.PAGES.get('page:' + parts[1])
        if (!page) return json(404, { error: 'no page' })
        return new Response(page, { headers: { 'Content-Type': 'application/json', ...PRIVATE_HEADERS } })
      }
    }
    if (url.pathname === '/') {
      return new Response('ViewForge', { headers: { 'Content-Type': 'text/plain; charset=utf-8', 'X-Robots-Tag': 'noindex' } })
    }
    return new Response('Not found', { status: 404, headers: { 'X-Robots-Tag': 'noindex' } })
  },
}
