// Real phone sizes with the browser's bars; as it is, and with one line more
// (put into the running page only).
import { open, remote, phone, film, show, episode, manyFilms, shots } from './h.mjs'
const b = await open()
const sh = [show('The Tide Office'), show('Northbound'), show('Allotment Wars', { overview: undefined })]
const L = "The Unlikely Correspondence of Margaret Thistlewood and the Clockmaker's Apprentice"
const homes = {
  short: film('Tarn', { year: 2023, positionMs: 1200000, durationMs: 5220000 }),
  usual: film('Everyone at the Table Is Lying', { year: 2022, positionMs: 2869000, durationMs: 7174000 }),
  long: film(L, { year: 2012, positionMs: 4783000, durationMs: 7500000 }),
  oneword: film('Counterrevolutionaries', { year: 2012, positionMs: 4783000, durationMs: 7500000 }),
}
const m = { movies: manyFilms(30), shows: sh, home: {} }
const sizes = [['iPhone SE 1', 568, 280, 0], ['iPhone SE 2/3', 667, 325, 0], ['iPhone X/XS/11 Pro/12-13 mini', 812, 325, 47], ['iPhone 12/13/14', 844, 338, 47], ['iPhone 14/15 Pro', 852, 341, 59], ['iPhone 16/17 Pro', 874, 350, 62], ['iPhone 11/XR', 896, 364, 48], ['iPhone Plus/Max', 932, 378, 59], ['Android 360 wide', 740, 280, 0], ['Android 360 wide', 800, 280, 0], ['Android 393 wide', 851, 313, 0], ['Android 412 wide', 892, 332, 0], ['Android 412 wide', 915, 332, 0]]
const more = `@media (max-height: 500px) and (orientation: landscape) { .now, .now.alone { --half: max(calc(var(--cover) / 2 + .6rem), 3.4rem); } .lead .title { --room: calc(5 * var(--half) - var(--button) - 2.3rem); } }`
for (const fixed of [false, true]) {
  console.log(fixed ? 'WITH THE EXTRA LINE' : 'AS IT IS')
  for (const [name, width, height, side] of sizes) {
    const c = await b.context({ base: remote, viewport: { width, height }, ...phone, mock: m })
    const p = await c.newPage()
    const cdp = await c.newCDPSession(p)
    await cdp.send('Emulation.setSafeAreaInsetsOverride', { insets: { left: side, right: side, bottom: side ? 21 : 0, top: 0 } })
    const line = []
    for (const k of Object.keys(homes)) {
      m.home = { continue: [homes[k], episode(sh[1], 1, 2, 'Exact Change', { positionMs: 900000 }), film('Kestrel Down', { year: 1979, positionMs: 700000, durationMs: 5760000 }), film('The Last Ferry to Skarholm', { year: 2016, positionMs: 60000, durationMs: 6720000 })], nextUp: [] }
      await p.goto(remote); await p.waitForSelector('.go'); await p.evaluate(() => document.fonts.ready)
      if (fixed) await p.evaluate((css) => { const s = document.styleSheets[0]; s.insertRule(css, s.cssRules.length) }, more)
      const r = await p.evaluate(() => {
        const g = document.querySelector('.go').getBoundingClientRect(), a = document.querySelector('.lead-words').getBoundingClientRect(), k = document.querySelector('.lead .cover').getBoundingClientRect()
        const cut = Array.from(document.querySelectorAll('.now .facts')).filter((e) => e.scrollWidth > e.clientWidth + 1).length
        const t = document.querySelector('.lead .title'); const w = document.createTreeWalker(t, NodeFilter.SHOW_TEXT); const broken = []
        for (let n = w.nextNode(); n; n = w.nextNode()) for (const h of n.data.matchAll(/[\p{L}\p{N}']+/gu)) { const q = document.createRange(); q.setStart(n, h.index); q.setEnd(n, h.index + h[0].length); if (new Set(Array.from(q.getClientRects(), (z) => Math.round(z.top))).size > 1) broken.push(h[0]) }
        return `${Math.round(g.top)}-${Math.round(g.bottom)}${g.bottom > innerHeight ? ' OUT' : ''}${a.bottom <= k.top + 1 ? ' above' : ''}${cut ? ` ${cut} cut` : ''}${broken.length ? ' broken ' + broken : ''} ${parseFloat(getComputedStyle(t).fontSize).toFixed(0)}px`
      })
      line.push(`${k} ${r}`)
      if (k === 'usual' && [812, 740, 844].includes(width)) await p.screenshot({ path: `${shots}/side-${fixed ? 'fix' : 'is'}-${width}x${height}.png` })
    }
    console.log(`  ${name} ${width}x${height}: ${line.join(' | ')}`)
    await c.close()
  }
}
await b.close()
