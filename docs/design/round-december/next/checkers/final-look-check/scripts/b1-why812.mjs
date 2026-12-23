// Why are the words above the cover at 812 x 325? Walk the width.
import { open, remote, phone, film, show, episode, manyFilms } from './h.mjs'
const b = await open()
const sh = [show('The Tide Office'), show('Northbound'), show('Allotment Wars', { overview: undefined })]
const m = { movies: manyFilms(30), shows: sh, home: { continue: [film('Everyone at the Table Is Lying', { year: 2022, positionMs: 2869000, durationMs: 7174000 }), episode(sh[1], 1, 2, 'Exact Change', { positionMs: 900000 }), film('Kestrel Down', { year: 1979, positionMs: 700000, durationMs: 5760000 })], nextUp: [] } }
const c = await b.context({ base: remote, viewport: { width: 812, height: 325 }, ...phone, mock: m })
const p = await c.newPage()
await p.goto(remote); await p.waitForSelector('.go'); await p.evaluate(() => document.fonts.ready)
for (const h of [300, 304, 325, 338, 343, 360]) {
  const out = []
  for (let w = 568; w <= 960; w += 4) {
    await p.setViewportSize({ width: w, height: h })
    const r = await p.evaluate(() => { const g = document.querySelector('.go').getBoundingClientRect(), a = document.querySelector('.lead-words').getBoundingClientRect(), k = document.querySelector('.lead .cover').getBoundingClientRect(), l = document.querySelector('.lead').getBoundingClientRect(); return [Math.round(g.bottom), a.bottom <= k.top + 1, Math.round(k.width), Math.round(a.width), Math.round(l.width)] })
    out.push([w, ...r])
  }
  const bad = out.filter((o) => o[1] > h)
  const above = out.filter((o) => o[2])
  console.log(`height ${h}: Carry on out of sight at widths ${bad.map((o) => o[0]).join(' ') || 'none'}`)
  console.log(`   words above the cover at ${above.length ? above[0][0] + '..' + above[above.length - 1][0] : 'none'}; e.g. ${out.filter((o) => [740, 800, 812, 844].includes(o[0])).map((o) => `${o[0]}: button ends ${o[1]}, cover ${o[3]}, words ${o[4]}, lead ${o[5]}`).join(' | ')}`)
}
await b.close()
