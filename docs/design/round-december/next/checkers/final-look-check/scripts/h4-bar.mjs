// Is the bar with Films and Shows visible as a rectangle when nothing is
// begun? The colour just outside each edge against the colour just inside.
import { open, local, remote, phone, manyFilms, manyShows, library, shots, playwright } from './h.mjs'
import { writeFileSync } from 'node:fs'
const b = await open()
const TV = 'Mozilla/5.0 (SMART-TV; Linux; Tizen 7.0) AppleWebKit/537.36 (KHTML, like Gecko) Version/7.0 Chrome/94.0.4606.31 TV Safari/537.36'
const sizes = [['pc', { viewport: { width: 1440, height: 900 } }], ['pc-low', { viewport: { width: 1280, height: 580 } }], ['tablet', { viewport: { width: 768, height: 1024 } }], ['phone', { viewport: { width: 390, height: 844 }, ...phone, base: remote }], ['small', { viewport: { width: 320, height: 568 }, ...phone, base: remote }], ['side', { viewport: { width: 844, height: 340 }, ...phone, base: remote }], ['side-small', { viewport: { width: 667, height: 325 }, ...phone, base: remote }], ['tv', { viewport: { width: 1920, height: 1080 }, userAgent: TV }]]
const list = []
for (const scheme of ['light', 'dark'])
  for (const [name, o] of sizes) {
    if (name === 'tv' && scheme === 'light') continue
    const c = await b.context({ ...o, mock: { movies: manyFilms(60), shows: manyShows(5), home: {} }, colorScheme: scheme, deviceScaleFactor: 1 })
    const p = await c.newPage()
    await p.goto(c.base)
    await library(p)
    const r = await p.evaluate(() => { const q = document.querySelector('.switch-bar').getBoundingClientRect(); return [q.left, q.top, q.right, q.bottom] })
    const file = `${shots}/bar-${name}-${scheme}.png`
    await p.screenshot({ path: file })
    list.push({ name, scheme, r, file })
    await c.close()
  }
writeFileSync(`${shots}/bar.json`, JSON.stringify(list))
await b.close()
