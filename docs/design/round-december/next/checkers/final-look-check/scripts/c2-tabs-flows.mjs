// What people do between the two lists: open a show and come back, search,
// go to the very end, switch several times.
import { open, remote, phone, film, manyFilms, manyShows, library, wait, shots } from './h.mjs'
const b = await open()
const begun = [film('Everyone at the Table Is Lying', { year: 2022, positionMs: 2869000, durationMs: 7174000 }), film('Kestrel Down', { year: 1979, positionMs: 700000, durationMs: 5760000 })]
const seen = (p) => p.evaluate(() => {
  const bar = document.querySelector('.switch-bar'); if (!bar) return { none: true }
  const under = bar.getBoundingClientRect().bottom
  const all = Array.from(document.querySelector('.switch-bar ~ ul').children)
  const i = all.findIndex((e) => e.querySelector('.cover').getBoundingClientRect().bottom > under + 4)
  const c = i >= 0 ? all[i].querySelector('.cover').getBoundingClientRect() : null
  return { tab: document.querySelector('.switch button[aria-pressed=true]').textContent.slice(0, 5), y: Math.round(scrollY), bar: Math.round(bar.getBoundingClientRect().top), first: i + 1, top: c ? Math.round(c.top) : null, on: (document.activeElement.textContent || document.activeElement.tagName).replace(/\s+/g, ' ').slice(0, 24) }
})
const say = (r) => `${r.tab} no ${r.first} at ${r.top} (y ${r.y})`
const press = async (p, name) => { await p.click(`.switch button >> text=/^${name}/`); await wait(80) }
const go = async (p, y) => { await p.evaluate((v) => window.scrollTo(0, v), y); await wait(80) }
for (const [size, o] of Object.entries({ '390x664': { viewport: { width: 390, height: 664 }, ...phone }, '1440x900': { viewport: { width: 1440, height: 900 } } }))
  for (const [nf, ns] of [[1000, 20], [200, 3]]) {
    const c = await b.context({ base: remote, ...o, mock: { movies: manyFilms(nf), shows: manyShows(75).slice(0, ns), home: { continue: begun, nextUp: [] } } })
    const p = await c.newPage()
    const start = async () => { await p.goto(remote); await p.evaluate(() => sessionStorage.clear()); await p.goto(remote); await library(p) }
    const back = async () => { await p.goBack(); await library(p) }
    console.log(`== ${size}, ${nf} films, ${ns} shows`)
    await start(); await go(p, 5000)
    let a = await seen(p); await press(p, 'Shows'); const s = await seen(p)
    await p.click('.switch-bar ~ ul li:nth-child(2) .film'); await p.waitForSelector('.show-page'); await back()
    const s2 = await seen(p); await press(p, 'Films'); let z = await seen(p)
    console.log(` open a show in between: was ${say(a)}; ${say(s)}; back from the show ${say(s2)} on ${s2.on}; then ${say(z)} ${z.first === a.first ? 'KEPT' : '<<< LOST'}`)
    await start(); await go(p, 5000); a = await seen(p); await press(p, 'Shows'); await p.mouse.wheel(0, 200); await go(p, (await seen(p)).y + 150)
    await p.click('.switch-bar ~ ul li:nth-child(2) .film'); await p.waitForSelector('.show-page'); await back(); const s3 = await seen(p); await press(p, 'Films'); z = await seen(p)
    console.log(` the same, a little further down in Shows: back ${say(s3)}; then ${say(z)} ${z.first === a.first ? 'KEPT' : '<<< LOST'}`)
    await start(); await go(p, 5000); a = await seen(p)
    const k = await p.evaluate(() => { const u = document.querySelector('.switch-bar').getBoundingClientRect().bottom; const e = Array.from(document.querySelectorAll('[data-key^="films:"]')).find((x) => x.querySelector('.cover').getBoundingClientRect().top > u); const r = e.getBoundingClientRect(); return e.getAttribute('data-key') })
    await p.click(`[data-key="${k}"] .cover`); await p.waitForSelector('.watch'); await back(); const f1 = await seen(p)
    await press(p, 'Shows'); const f2 = await seen(p); await press(p, 'Films'); z = await seen(p)
    console.log(` back from a film: was ${say(a)}, back ${say(f1)}; ${say(f2)}; Films again ${say(z)} ${z.first === f1.first && Math.abs(z.top - f1.top) < 3 ? 'KEPT' : '<<< LOST'}`)
    await start(); await go(p, 5000); a = await seen(p); await press(p, 'Shows'); await p.fill('#search', 'ki'); await p.waitForSelector('.slip, .bare'); await wait(400); await p.click('.clear'); await wait(300); const q = await seen(p); await press(p, 'Films'); z = await seen(p)
    console.log(` a search in between: after it ${say(q)}; Films ${say(z)} (was ${say(a)})`)
    await start(); await go(p, 1e7); a = await seen(p); await press(p, 'Shows'); const e1 = await seen(p); await press(p, 'Films'); z = await seen(p)
    console.log(` the very end: ${say(a)}; ${say(e1)}; Films ${say(z)} ${z.first === a.first ? 'KEPT' : '<<< LOST'}`)
    await start(); await go(p, 5000); const mid = await seen(p); await press(p, 'Shows'); await press(p, 'Films'); await go(p, 1e7); a = await seen(p); await press(p, 'Shows'); await press(p, 'Films'); z = await seen(p)
    console.log(` the very end after an earlier switch at ${say(mid)}: ${say(a)}; Films ${say(z)} ${z.first === a.first ? 'KEPT' : '<<< LOST'}`)
    await c.close()
  }
await b.close()
