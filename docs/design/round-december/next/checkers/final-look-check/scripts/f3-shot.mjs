import { open, local, manyFilms, manyShows, library, wait, shots } from './h.mjs'
const b = await open()
for (const [w, h] of [[844, 340], [640, 700], [320, 568]]) {
  const c = await b.context({ viewport: { width: w, height: h }, deviceScaleFactor: 2, mock: { movies: manyFilms(50), shows: manyShows(5), home: {} } })
  const p = await c.newPage(); await p.goto(local); await library(p)
  await p.focus('#open-settings'); await p.keyboard.press('Enter'); await p.waitForSelector('[data-testid=updates]'); await wait(200)
  for (let i = 0; i < 25; i++) { await p.keyboard.press('Tab'); await wait(30) }
  for (let i = 0; i < 40; i++) {
    await p.keyboard.press('Shift+Tab'); await wait(80)
    const r = await p.evaluate(() => { const e = document.activeElement; if (e.tagName !== 'SELECT') return null; const l = (e.closest('label') || e).getBoundingClientRect(), s = e.getBoundingClientRect(), h = document.querySelector('.panel-head').getBoundingClientRect(), box = e.parentElement.getBoundingClientRect(); return { id: e.dataset.testid, label: [l.top, l.bottom].map(Math.round), select: [s.top, s.bottom].map(Math.round), box: [box.top, box.bottom].map(Math.round), head: Math.round(h.bottom), top: Math.round(h.top), window: innerHeight } })
    if (r) { console.log(`${w}x${h}`, JSON.stringify(r)); await p.screenshot({ path: `${shots}/hidden-${w}-${r.id}.png` }) }
    if (r && r.id === 'pref-sound') break
  }
  await c.close()
}
await b.close()
