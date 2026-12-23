// Tab and Shift+Tab through the first screen: how much of the focused cover
// is seen at each stop, is the focus mark visible, does anything move sideways.
import { open, local, remote, phone, film, show, episode, manyFilms, manyShows, library, wait, sideways } from './h.mjs'
const b = await open()
const movies = manyFilms(60), shows = manyShows(5)
const P = (it, ms = 1500000) => ({ ...it, positionMs: ms })
const share = (p) => p.evaluate(() => {
  const e = document.activeElement
  if (!e || e === document.body) return { name: 'BODY', share: 0 }
  const c = e.querySelector('.cover') || e
  const r = c.getBoundingClientRect(), row = e.closest('.shelf'), w = row ? row.getBoundingClientRect() : { left: 0, right: innerWidth }
  const bar = document.querySelector('.switch-bar'), bb = bar && bar.getBoundingClientRect(), inBar = bar && bar.contains(e)
  const topEdge = !inBar && bb && bb.top <= 1 && bb.bottom > 0 && !e.closest('.now') && !e.closest('.top') ? bb.bottom : 0
  const x = Math.max(0, Math.min(r.right, w.right, innerWidth) - Math.max(r.left, w.left, 0)), y = Math.max(0, Math.min(r.bottom, innerHeight) - Math.max(r.top, topEdge))
  return { name: (e.getAttribute('data-key') || e.textContent || e.id || e.tagName).slice(0, 14), share: Math.round((x * y) / (r.width * r.height) * 100), slide: row ? Math.round(row.scrollLeft) : 0 }
})
const cases = [['390x844, 3 begun', 390, 844, 3], ['390x844, 8 begun', 390, 844, 8], ['320x568, 5 begun', 320, 568, 5], ['640x700, 8 begun', 640, 700, 8], ['719x900, 8 begun', 719, 900, 8], ['667x325, 8 begun', 667, 325, 8], ['1440x900, 8 begun', 1440, 900, 8]]
for (const [name, width, height, n] of cases) for (const touch of width < 700 ? [false, true] : [false]) {
  const begun = movies.filter((_, i) => i % 7 === 2).slice(0, n).map((f) => P(f))
  const c = await b.context({ base: touch ? remote : local, viewport: { width, height }, ...(touch ? phone : {}), mock: { movies, shows, home: { continue: begun, nextUp: [episode(shows[0], 1, 4, 'Fog, Then More Fog'), episode(shows[1], 1, 2, 'Neap')] } } })
  const p = await c.newPage(); await p.goto(c.base); await library(p)
  await p.evaluate(() => { document.querySelector('.lead [data-key], .now [data-key]').focus({ preventScroll: true }) })
  const there = [], stops = []
  await p.keyboard.press('Shift+Tab'); await p.keyboard.press('Tab')
  for (let i = 0; i < n + 14; i++) { await wait(60); const s = await share(p); there.push(s); await p.keyboard.press('Tab') }
  const back = []
  for (let i = 0; i < n + 14; i++) { await p.keyboard.press('Shift+Tab'); await wait(60); back.push(await share(p)) }
  const bad = [...there.map((s) => ({ ...s, way: 'forward' })), ...back.map((s) => ({ ...s, way: 'back' }))].filter((s) => s.share < 99)
  console.log(`${name}${touch ? ', touch' : ''}: forward ${there.map((s) => s.share).join(' ')} | back ${back.map((s) => s.share).join(' ')} | sideways ${await sideways(p)}${bad.length ? ' <<< ' + bad.map((s) => `${s.way} ${s.name} ${s.share} %`).join('; ') : ''}`)
  await c.close()
}
await b.close()
