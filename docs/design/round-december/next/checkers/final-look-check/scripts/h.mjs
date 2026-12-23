// Shared by the measuring scripts: one browser, a signed-in session, and an
// invented library put in front of the page where one is asked for.
import { createRequire } from 'node:module'
import { createHash } from 'node:crypto'
import { networkInterfaces } from 'node:os'
import { mkdirSync } from 'node:fs'
const require = createRequire(import.meta.url)
export const playwright = require('/opt/node-tools/node_modules/playwright')
export const S = '/tmp/claude-0/s/468649698126/scratchpad/final-look-check'
export const PORT = Number(process.env.PORT || 18771)
export const local = `http://localhost:${PORT}`
const lan = Object.values(networkInterfaces()).flat().find((a) => a && a.family === 'IPv4' && !a.internal)
export const remote = lan ? `http://${lan.address}:${PORT}` : local
export const wait = (ms) => new Promise((r) => setTimeout(r, ms))
export const who = { name: 'owner', password: 'a good password' }
export const shots = `${S}/out/m${PORT === 18771 ? '' : '-before'}`
mkdirSync(shots, { recursive: true })

export async function open(args = []) {
  const browser = await playwright.chromium.launch({ args: ['--autoplay-policy=no-user-gesture-required', ...args] })
  let session
  return {
    browser,
    async context(o = {}) {
      const base = o.base || local
      const { base: _b, mock, safari, init, old, guest, ...rest } = o
      if (!guest && !session) {
        const c = await browser.newContext()
        const r = await c.request.post(base + '/api/login', { data: who, headers: { 'X-Requested-With': 'localmedia' } })
        if (!r.ok()) throw new Error('sign in: ' + (await r.text()))
        session = await c.storageState()
        await c.close()
      }
      const cookies = guest ? undefined : { ...session, cookies: session.cookies.map((k) => ({ ...k, domain: new URL(base).hostname })) }
      const c = await browser.newContext({ locale: 'en-GB', timezoneId: 'UTC', storageState: cookies, ...rest })
      c.base = base
      if (safari) await c.addInitScript(() => {
        // As Safari before 27: the page is not held still by the browser.
        const was = CSS.supports.bind(CSS)
        CSS.supports = (...a) => (/overflow-anchor/.test(a.join(' ')) ? false : was(...a))
        const add = () => { const s = document.createElement('style'); s.textContent = 'html, body, body * { overflow-anchor: none !important }'; document.documentElement.appendChild(s) }
        if (document.documentElement) add(); else document.addEventListener('DOMContentLoaded', add)
      })
      if (init) await c.addInitScript(init)
      if (mock) await pretend(c, mock)
      return c
    },
    close: () => browser.close(),
  }
}

export const id = (s) => createHash('md5').update(s).digest('hex')
const A = 'Amber,Blue,Copper,Distant,Early,Frozen,Golden,Hollow,Iron,Jade,Kestrel,Last,Midnight,Northern,Orchard,Paper,Quiet,Rainy,Silver,Tidal,Upper,Velvet,Winter,Yellow,Zephyr'.split(',')
const B = 'Kitchen,Signal,Letter,Garden,Harbour,Carriage,Street,Detectives,Ward,Meadow,Lantern,Bridge,Orchestra,Museum,Ferry,Window,Winter,Compass,Staircase,Lighthouse,Tunnel,Market,Station,Island,Library,Theatre,Balcony,Engine,Mirror,Parade,Passage,Quarry,River,Road,Room,School,Season,Shore,Square,Summer'.split(',')
const story = 'A small invented story about people who live beside each other, disagree about nearly everything, and in the end put up a shelf together because nobody else would.'
export const film = (title, o = {}) => ({ id: id('film' + title + (o.year || '')), kind: 'movie', title, year: 1960 + (parseInt(id(title).slice(0, 4), 16) % 65), season: 0, episode: 0, container: 'mov', durationMs: 5400000 + (parseInt(id(title).slice(4, 8), 16) % 3600) * 1000, positionMs: 0, played: false, playable: 'yes', reasons: [], poster: false, overview: story, ...o })
export const show = (title, o = {}) => ({ id: id('show' + title), title, year: 1980 + (parseInt(id(title).slice(0, 4), 16) % 45), episodes: 12, watched: 0, poster: false, overview: story, ...o })
export const episode = (sh, s, e, title, o = {}) => ({ id: id(`ep${sh.title}${s}x${e}`), kind: 'episode', title: title || `Episode ${e}`, showId: sh.id, showTitle: sh.title, season: s, episode: e, container: 'matroska', durationMs: 2640000, positionMs: 0, played: false, playable: 'yes', reasons: [], poster: false, ...o })
const sortKey = (t) => t.trim().toLowerCase().replace(/^(the|a|an) (?=.)/, '')
export const sorted = (l) => [...l].sort((a, b) => (sortKey(a.title) < sortKey(b.title) ? -1 : sortKey(a.title) > sortKey(b.title) ? 1 : 0))
export function manyFilms(n) {
  const all = []
  for (let i = 0; all.length < n; i++) {
    const a = A[i % A.length], b = B[Math.floor(i / A.length) % B.length], k = Math.floor(i / (A.length * B.length))
    all.push(film(`${i % 3 ? '' : 'The '}${a} ${b}${k ? ' ' + 'II,III,IV,V'.split(',')[k - 1] : ''}`))
  }
  return sorted(all)
}
export const manyShows = (n) => sorted(Array.from({ length: n }, (_, i) => show(`${A[(i * 7) % A.length]} ${B[(i * 11 + Math.floor(i / 25)) % B.length]}`)))

// pretend answers the page's questions about the library. m: { movies, shows,
// home, search?, delay?, seasons? } where home may be a function that is asked each time.
export async function pretend(c, m) {
  const json = async (route, body, ms) => { if (ms) await wait(ms); await route.fulfill({ json: body }) }
  const byId = () => new Map([...(m.movies || []), ...Object.values(m.seasons || {}).flat(2)].map((x) => [x.id, x]))
  await c.route((u) => u.pathname === '/api/movies', (r) => json(r, { items: typeof m.movies === 'function' ? m.movies() : m.movies }, m.delay))
  await c.route((u) => u.pathname === '/api/shows', (r) => json(r, { shows: m.shows }, m.delay))
  await c.route((u) => u.pathname === '/api/home', (r) => { const h = typeof m.home === 'function' ? m.home() : m.home; return json(r, { continue: [], nextUp: [], counts: {}, inspection: { available: true, pending: 0, unreadable: 0, running: false }, lookups: { on: false, pending: 0, running: false }, ...h }, m.homeDelay ?? m.delay) })
  await c.route((u) => u.pathname === '/api/search', (r) => {
    const q = (new URL(r.request().url()).searchParams.get('q') || '').toLowerCase()
    const hit = (t) => t.toLowerCase().split(/[\s-]+/).some((w) => w.startsWith(q))
    return json(r, { items: m.movies.filter((f) => hit(f.title)).slice(0, 60), shows: m.shows.filter((s) => hit(s.title)).slice(0, 20) })
  })
  await c.route((u) => /^\/api\/shows\/[0-9a-f]+$/.test(u.pathname), (r) => {
    const k = new URL(r.request().url()).pathname.split('/').pop()
    const sh = m.shows.find((s) => s.id === k)
    const seasons = (m.seasons && m.seasons[k]) || [{ number: 1, title: 'Season 1', episodes: Array.from({ length: 6 }, (_, i) => episode(sh, 1, i + 1, i % 2 ? '' : 'Something Happens Here')) }]
    return json(r, { show: sh, seasons })
  })
  await c.route((u) => /^\/api\/items\/[0-9a-f]+\/play$/.test(u.pathname), (r) => {
    const k = new URL(r.request().url()).pathname.split('/')[3]
    const it = byId().get(k) || { title: 'Film', durationMs: 6000000, positionMs: 0, container: 'mov' }
    return json(r, { title: it.kind === 'episode' ? `${it.showTitle} · S${it.season} E${it.episode}` : `${it.title}${it.year ? ` (${it.year})` : ''}`, url: '/nothing.mp4', mimeType: 'video/mp4', container: it.container, positionMs: 0, durationMs: it.durationMs, explain: 'This file is sent as it is.', plan: { playable: 'yes', method: 'direct', reasons: [], lost: [], hasAudio: true, audioTrack: 0, video: {} }, audio: [], subtitles: [], pictureSubtitles: 0, ...(m.play || {}) })
  })
  await c.route((u) => u.pathname === '/nothing.mp4', (r) => r.fulfill({ status: 404, body: '' }))
  await c.route((u) => /^\/api\/items\/[^/]+\/(progress|choice)$/.test(u.pathname), (r) => json(r, { ok: true }))
  await c.route((u) => u.pathname === '/api/client-events', (r) => json(r, { ok: true }))
}

// what every script asks about a page
export const sideways = (p) => p.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
export const rect = (p, s) => p.evaluate((q) => { const e = document.querySelector(q); if (!e) return null; const r = e.getBoundingClientRect(); return { x: +r.x.toFixed(1), y: +r.y.toFixed(1), w: +r.width.toFixed(1), h: +r.height.toFixed(1), right: +r.right.toFixed(1), bottom: +r.bottom.toFixed(1) } }, s)
export async function settle(p) {
  await p.evaluate(() => document.fonts.ready)
  await wait(250)
}
export const library = async (p) => { await p.waitForSelector('.switch-bar, .bare'); await settle(p) }
export const phone = { isMobile: true, hasTouch: true, deviceScaleFactor: 2 }
