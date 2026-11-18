// Service worker панели. Единственная задача — показать офлайн-страницу, когда запрос
// страницы не прошёл. Кроме неё ничего не кэширует, поэтому устаревшую панель отдать
// не может. При правке offline.html поменять имя кэша: по нему браузер поймёт, что
// service worker изменился, и перечитает страницу.
const CACHE = 'offline-v2'
const OFFLINE_URL = '/offline.html'
const DOWN = [502, 503, 504]

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches.open(CACHE).then((cache) => cache.add(new Request(OFFLINE_URL, { cache: 'reload' }))),
  )
  self.skipWaiting()
})

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  )
})

self.addEventListener('fetch', (event) => {
  // Только запросы страниц: API, скрипты и стили идут в сеть мимо service worker.
  if (event.request.mode !== 'navigate') return
  event.respondWith(
    fetch(event.request)
      .then((r) => (DOWN.includes(r.status) ? caches.match(OFFLINE_URL) : r))
      .catch(() => caches.match(OFFLINE_URL)),
  )
})
