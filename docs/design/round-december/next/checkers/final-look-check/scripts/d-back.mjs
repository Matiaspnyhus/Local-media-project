// Coming back from a film: does the film that was pressed stay where it was,
// where is the row, where is the keyboard.
import { open, remote, local, phone, film, show, episode, manyFilms, manyShows, library, wait } from './h.mjs'
const b = await open()
const movies = manyFilms(300)
const shows = manyShows(12)
const P = (it, ms = 1500000) => ({ ...it, positionMs: ms })
const begunFilms = movies.filter((_, i) => i % 37 === 5).slice(0, 8).map((f) => P(f))
const next = [episode(shows[0], 1, 4, 'Fog, Then More Fog'), episode(shows[3], 2, 1, 'Neap'), episode(shows[5], 1, 2, 'The Spare Bed')]
const sizes = { '390x844': { viewport: { width: 390, height: 844 }, ...phone, base: remote }, '844x340': { viewport: { width: 844, height: 340 }, ...phone, base: remote }, '1440x900': { viewport: { width: 1440, height: 900 }, base: local } }
const look = (p, key) => p.evaluate((k) => {
  const e = document.querySelector(`[data-key="${k}"]`)
  const r = e && e.getBoundingClientRect()
  const row = document.querySelector('.now section:first-child .shelf')
  return { y: r ? Math.round(r.top) : null, x: r ? Math.round(r.left) : null, right: r ? Math.round(r.right) : null, on: document.activeElement === document.body ? 'BODY' : document.activeElement.getAttribute('data-key') || document.activeElement.className || document.activeElement.tagName, row: row ? Math.round(row.scrollLeft) : null, page: Math.round(scrollY) }
}, key)
for (const safari of [true, false]) for (const [size, o] of Object.entries(sizes)) {
  const m = { movies, shows, home: { continue: [], nextUp: [] }, homeDelay: 250, seasons: {} }
  const c = await b.context({ ...o, mock: m, safari })
  const p = await c.newPage()
  p.on('pageerror', (e) => console.log('   SCRIPT ERROR', e.message))
  const visit = async (key, after, { before, down, byKey } = {}) => {
    m.home = before
    await p.goto(c.base); await library(p); await wait(350)
    if (down !== undefined) { await p.evaluate((y) => window.scrollTo(0, y), down); await wait(60) }
    const el = p.locator(`[data-key="${key}"]`)
    if (byKey) { await el.focus(); await wait(80) } else if (down === undefined) { await el.scrollIntoViewIfNeeded(); await wait(350) }
    const was = await look(p, key)
    if (byKey) await p.keyboard.press('Enter'); else await p.evaluate((k) => document.querySelector(`[data-key="${k}"]`).click(), key)
    await p.waitForSelector('.watch'); await wait(150)
    m.home = after
    await p.goBack(); await p.waitForSelector('.switch-bar'); await wait(60)
    const first = await look(p, key)
    await wait(700)
    return { was, first, now: await look(p, key) }
  }
  console.log(`== ${size} ${safari ? 'without scroll anchoring (Safari before 27)' : 'with scroll anchoring'}`)
  // F5: nothing begun; a film far down is opened, and then it is begun
  for (const down of size === '844x340' ? [400, 900] : [600, 1200]) {
    const key = await (async () => { m.home = {}; await p.goto(c.base); await library(p); await wait(350); await p.evaluate((y) => window.scrollTo(0, y), down); await wait(50); return p.evaluate(() => Array.from(document.querySelectorAll('[data-key^="films:"]')).find((e) => e.getBoundingClientRect().top > 100).getAttribute('data-key')) })()
    const f = movies.find((x) => 'films:' + x.id === key)
    const r = await visit(key, { continue: [P(f)] }, { before: {}, down })
    console.log(`  first film begun, ${down} px down: film at y ${r.was.y} -> ${r.first.y} -> ${r.now.y} ${Math.abs(r.now.y - r.was.y) < 3 ? 'still' : '<<< MOVED'}, keyboard on ${r.now.on === key ? 'the film' : r.now.on}`)
    const r2 = await visit(key, {}, { before: { continue: [P(f)] }, down: down + 350 })
    console.log(`  the only begun film finished, ${down + 350} px down: y ${r2.was.y} -> ${r2.now.y} ${Math.abs(r2.now.y - r2.was.y) < 3 ? 'still' : '<<< MOVED'}, keyboard on ${r2.now.on === key ? 'the film' : r2.now.on}`)
  }
  // F6, F32: a film of the row comes first after it was watched
  for (const byKey of size === '1440x900' ? [true, false] : [false]) for (const n of [1, 2, 4, 7]) {
    const it = begunFilms[n], key = `continue:${it.id}`
    const r = await visit(key, { continue: [P(it, 1600000), ...begunFilms.filter((x) => x !== it)], nextUp: next }, { before: { continue: begunFilms, nextUp: next }, byKey })
    console.log(`  begun film no ${n + 1} (${byKey ? 'keyboard' : 'pressed'}): x ${r.was.x}, row ${r.was.row} -> x ${r.now.x}, row ${r.now.row} ${r.now.x >= 0 && r.now.right <= o.viewport.width ? 'in view' : '<<< OUT OF VIEW'}, y ${r.was.y}->${r.now.y}, keyboard on ${r.now.on === key ? 'the film' : '<<< ' + r.now.on}`)
    const r3 = await visit(key, { continue: begunFilms.filter((x) => x !== it), nextUp: next }, { before: { continue: begunFilms, nextUp: next }, byKey })
    console.log(`     finished and gone from the row: row ${r3.was.row} -> ${r3.now.row}, page ${r3.was.page} -> ${r3.now.page}, keyboard on ${r3.now.on.startsWith('continue:') ? 'begun film no ' + (1 + begunFilms.filter((x) => x !== it).findIndex((x) => 'continue:' + x.id === r3.now.on)) : r3.now.on}`)
  }
  for (const n of [0, 1, 2]) {
    const it = next[n], key = `next:${it.id}`
    const r = await visit(key, { continue: [P(it), ...begunFilms], nextUp: next.filter((x) => x !== it) }, { before: { continue: begunFilms, nextUp: next }, byKey: size === '1440x900' })
    console.log(`  next episode no ${n + 1} begun: keyboard on ${r.now.on === `continue:${it.id}` ? 'it, in Continue watching' : '<<< ' + r.now.on}, row ${r.was.row} -> ${r.now.row}, page ${r.was.page} -> ${r.now.page}`)
    const after = episode(shows.find((s) => s.id === it.showId), it.season, it.episode + 1, 'The One After')
    const r2 = await visit(key, { continue: begunFilms, nextUp: [after, ...next.filter((x) => x !== it)] }, { before: { continue: begunFilms, nextUp: next }, byKey: size === '1440x900' })
    console.log(`     watched to its end: keyboard on ${r2.now.on === `next:${after.id}` ? 'the episode after it' : '<<< ' + r2.now.on}`)
  }
  await c.close()
}
await b.close()
