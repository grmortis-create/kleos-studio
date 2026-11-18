// Opens a private page: reads the key from the part of the link after "#",
// downloads the encrypted page and decrypts it in the browser.
'use strict'
;(function () {
  const EL = {
        loading: 'Φόρτωση…',
        noKey: 'Για να δεις τη σελίδα σου, βάλε εδώ τον προσωπικό σου σύνδεσμο.',
        open: 'Άνοιγμα',
        placeholder: 'Ο σύνδεσμός σου',
        missing: 'Η σελίδα δεν είναι διαθέσιμη τώρα. Το γραφείο την ενημερώνει κάθε μέρα. Δοκίμασε ξανά αργότερα, ή ζήτησε νέο σύνδεσμο.',
        badKey: 'Ο σύνδεσμος δεν είναι σωστός. Ζήτησε νέο σύνδεσμο από το γραφείο.',
        offline: 'Δεν υπάρχει σύνδεση στο internet. Δοκίμασε ξανά.',
        ios: 'Βάλε το στην αρχική οθόνη: πάτησε «Κοινή χρήση» και μετά «Προσθήκη στην οθόνη Αφετηρίας».',
        android: 'Βάλε το στην αρχική οθόνη: πάτησε το μενού ⋮ και μετά «Προσθήκη στην αρχική οθόνη».',
        install: 'Εγκατάσταση',
        close: 'Κλείσιμο',
        play: 'Αναπαραγωγή',
        videoError: 'Το βίντεο δεν φόρτωσε. Πάτα ξανά.',
  }
  const EN = {
        loading: 'Loading…',
        noKey: 'To see your page, paste your private link here.',
        open: 'Open',
        placeholder: 'Your link',
        missing: 'The page is not available now. The agency updates it every day. Try again later, or ask for a new link.',
        badKey: 'This link is not correct. Ask the agency for a new link.',
        offline: 'There is no internet connection. Try again.',
        ios: 'Add it to your Home Screen: tap Share, then "Add to Home Screen".',
        android: 'Add it to your Home Screen: tap the ⋮ menu, then "Add to Home screen".',
        install: 'Install',
        close: 'Close',
        play: 'Play',
        videoError: 'The video did not load. Tap again.',
      }
  const T = (navigator.language || '').toLowerCase().indexOf('el') === 0 ? EL : EN

  const match = location.pathname.match(/^\/c\/([A-Za-z0-9_-]{22})\/?$/)
  if (!match) return
  const id = match[1]
  const keyName = 'vf-key-' + id
  const pageName = 'vf-page-' + id
  const hintName = 'vf-hint-closed'

  const store = {
    get(k) {
      try {
        return localStorage.getItem(k)
      } catch {
        return null
      }
    },
    set(k, v) {
      try {
        localStorage.setItem(k, v)
      } catch {
        /* private mode: the page still works with the link */
      }
    },
    del(k) {
      try {
        localStorage.removeItem(k)
      } catch {
        /* nothing to remove */
      }
    },
  }

  const bytes = (s) => Uint8Array.from(atob(s.replace(/-/g, '+').replace(/_/g, '/')), (c) => c.charCodeAt(0))

  async function decrypt(keyText, blob) {
    const key = await crypto.subtle.importKey('raw', bytes(keyText), 'AES-GCM', false, ['decrypt'])
    const plain = await crypto.subtle.decrypt({ name: 'AES-GCM', iv: bytes(blob.iv) }, key, bytes(blob.ct))
    if (!blob.z) return new TextDecoder().decode(plain)
    const stream = new Blob([plain]).stream().pipeThrough(new DecompressionStream('gzip'))
    return new Response(stream).text()
  }

  /**
   * The videos of the page are encrypted like the page. A video downloads only when the
   * viewer taps it; then it plays in the normal player (pause, sound, full screen).
   */
  function wireVideos(keyText) {
    const H = document.documentElement.lang === 'el' ? EL : EN
    document.querySelectorAll('video[data-vf-media]').forEach((v) => {
      const n = v.getAttribute('data-vf-media')
      v.querySelectorAll('source').forEach((s) => s.remove())
      v.removeAttribute('src')
      v.controls = false
      v.preload = 'none'
      const box = v.parentElement
      if (box && getComputedStyle(box).position === 'static') box.style.position = 'relative'
      const btn = document.createElement('button')
      btn.setAttribute('aria-label', H.play)
      btn.textContent = '\u25B6'
      btn.style.cssText =
        'position:absolute;left:50%;top:50%;transform:translate(-50%,-50%);width:58px;height:58px;border-radius:50%;border:0;' +
        'background:rgba(0,0,0,.55);color:#fff;font-size:22px;line-height:58px;padding:0 0 0 4px;cursor:pointer;z-index:2'
      v.after(btn)
      let busy = false
      const start = async () => {
        if (busy) return
        busy = true
        btn.textContent = '\u2026'
        try {
          const res = await fetch('/c/' + id + '/m/' + n, { cache: 'no-store' })
          if (!res.ok) throw new Error('http ' + res.status)
          const data = new Uint8Array(await res.arrayBuffer())
          const key = await crypto.subtle.importKey('raw', bytes(keyText), 'AES-GCM', false, ['decrypt'])
          const plain = await crypto.subtle.decrypt({ name: 'AES-GCM', iv: data.slice(0, 12) }, key, data.slice(12))
          v.src = URL.createObjectURL(new Blob([plain], { type: 'video/mp4' }))
          v.controls = true
          btn.remove()
          document.querySelectorAll('video').forEach((o) => {
            if (o !== v) o.pause()
          })
          await v.play().catch(() => {})
        } catch {
          btn.textContent = '\u21BB'
          btn.title = H.videoError
          busy = false
        }
      }
      btn.addEventListener('click', start)
      v.addEventListener('click', () => {
        if (!v.src) start()
      })
      v.addEventListener('play', () => {
        document.querySelectorAll('video').forEach((o) => {
          if (o !== v) o.pause()
        })
      })
    })
  }

  function message(text) {
    const el = document.getElementById('msg')
    if (el) el.textContent = text
  }

  /** The screen for a Home Screen icon that lost the key. */
  function askForLink() {
    const box = document.getElementById('msg')
    if (!box) return
    box.textContent = T.noKey
    const input = document.createElement('input')
    input.placeholder = T.placeholder
    input.autocomplete = 'off'
    const button = document.createElement('button')
    button.textContent = T.open
    button.addEventListener('click', () => {
      const at = input.value.indexOf('#')
      if (at < 0) return
      const link = input.value.slice(0, at).trim()
      const key = input.value.slice(at + 1).trim()
      if (link.endsWith('/c/' + id)) {
        store.set(keyName, key)
        load()
      } else {
        location.href = input.value.trim()
      }
    })
    box.after(input, button)
  }

  let installEvent = null
  window.addEventListener('beforeinstallprompt', (e) => {
    e.preventDefault()
    installEvent = e
  })

  function installHint() {
    const installed = matchMedia('(display-mode: standalone)').matches || navigator.standalone
    if (installed || store.get(hintName) || !matchMedia('(pointer: coarse)').matches) return
    const main = document.querySelector('main')
    if (!main) return
    const ua = navigator.userAgent
    const ios = /iphone|ipad|ipod/i.test(ua) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1)
    const card = document.createElement('div')
    card.className = 'card'
    card.style.cssText = 'display:flex;gap:10px;align-items:center;font-size:13px'
    const text = document.createElement('div')
    text.style.flex = '1'
    const H = document.documentElement.lang === 'el' ? EL : EN
    text.textContent = ios ? H.ios : H.android
    card.append(text)
    if (!ios && installEvent) {
      const b = document.createElement('button')
      b.textContent = H.install
      b.style.cssText = 'border:0;border-radius:9px;padding:8px 12px;background:var(--accent);color:#fff;font:inherit;font-weight:600'
      b.addEventListener('click', () => {
        installEvent.prompt()
        card.remove()
      })
      card.append(b)
    }
    const x = document.createElement('button')
    x.textContent = '×'
    x.setAttribute('aria-label', H.close)
    x.style.cssText = 'border:0;background:none;color:inherit;font-size:20px;line-height:1;padding:4px 6px'
    x.addEventListener('click', () => {
      store.set(hintName, '1')
      card.remove()
    })
    card.append(x)
    main.prepend(card)
  }

  function addHead(tag, attrs) {
    const el = document.createElement(tag)
    for (const k in attrs) el.setAttribute(k, attrs[k])
    document.head.append(el)
  }

  let shownAt = ''

  function render(html, at) {
    const open = [...document.querySelectorAll('input[type=radio]:checked')].map((i) => i.id)
    const doc = new DOMParser().parseFromString(html, 'text/html')
    doc.querySelectorAll('script').forEach((s) => s.remove())
    document.documentElement.lang = doc.documentElement.lang
    document.head.replaceWith(doc.head)
    document.body.replaceWith(doc.body)
    addHead('link', { rel: 'manifest', href: '/manifest.webmanifest' })
    addHead('link', { rel: 'apple-touch-icon', href: '/apple-touch-icon.png' })
    addHead('meta', { name: 'robots', content: 'noindex' })
    for (const radioId of open) {
      const again = document.getElementById(radioId)
      if (again) again.checked = true
    }
    shownAt = at
    installHint()
  }

  async function load() {
    const fromLink = location.hash.slice(1)
    if (fromLink) store.set(keyName, fromLink)
    const key = fromLink || store.get(keyName)
    if (!key) {
      askForLink()
      return
    }
    let blob = null
    try {
      const res = await fetch('/c/' + id + '/data', { cache: 'no-store' })
      if (res.status === 404) {
        // The agency cancelled the link, or the page is too old: keep no copy.
        store.del(pageName)
        if (!shownAt) message(T.missing)
        return
      }
      if (res.ok) {
        blob = await res.json()
        store.set(pageName, JSON.stringify(blob))
      }
    } catch {
      /* no network: use the last copy below */
    }
    if (!blob) {
      const copy = store.get(pageName)
      if (!copy) {
        if (!shownAt) message(T.offline)
        return
      }
      blob = JSON.parse(copy)
    }
    if (blob.at === shownAt) return
    try {
      render(await decrypt(key, blob), blob.at)
      wireVideos(key)
    } catch {
      store.del(keyName)
      message(T.badKey)
    }
  }

  message(T.loading)
  document.addEventListener('change', (e) => {
    if (e.target && e.target.name === 'tab') scrollTo(0, 0)
  })
  window.addEventListener('hashchange', () => location.reload())
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible' && shownAt) load()
  })
  load()
})()
