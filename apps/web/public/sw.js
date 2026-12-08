/* Preflight service worker. App shell and hashed assets only; API, auth, docs and mail links always go to the network.
   Offline approvals are queued by the app (localStorage) and replayed with their idempotency keys when the connection returns. */
const VERSION = 'pf-shell-v2'
const SHELL = ['/', '/favicon.svg', '/manifest.webmanifest']
const NETWORK_ONLY = ['/api/', '/auth/', '/scim/', '/mcp', '/docs', '/livez', '/readyz', '/version']

self.addEventListener('install', (event) => {
  event.waitUntil(caches.open(VERSION).then((c) => c.addAll(SHELL)).then(() => self.skipWaiting()))
})

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys().then((keys) => Promise.all(keys.filter((k) => k !== VERSION).map((k) => caches.delete(k)))).then(() => self.clients.claim()),
  )
})

self.addEventListener('fetch', (event) => {
  const req = event.request
  if (req.method !== 'GET') return
  const url = new URL(req.url)
  if (url.origin !== self.location.origin) return
  if (NETWORK_ONLY.some((p) => url.pathname.startsWith(p))) return

  if (req.mode === 'navigate') {
    event.respondWith(
      fetch(req)
        .then((res) => {
          const copy = res.clone()
          if (res.ok) void caches.open(VERSION).then((c) => c.put('/', copy))
          return res
        })
        .catch(() => caches.match('/').then((r) => r || new Response('Offline', { status: 503 }))),
    )
    return
  }

  if (url.pathname.startsWith('/assets/') || url.pathname.startsWith('/fonts/')) {
    event.respondWith(
      caches.match(req).then(
        (hit) =>
          hit ||
          fetch(req).then((res) => {
            if (res.ok) {
              const copy = res.clone()
              void caches.open(VERSION).then((c) => c.put(req, copy))
            }
            return res
          }),
      ),
    )
  }
})
