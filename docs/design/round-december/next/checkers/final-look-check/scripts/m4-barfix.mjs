// Does the progress bar at the foot of a drawn cover touch the title on it?
import { open, remote, film, show, episode, manyFilms, library, phone, shots } from './h.mjs'
const b = await open()
const P = (it, ms = 1500000) => ({ ...it, positionMs: ms })
const shows = [show('Northbound', { year: 2022, episodes: 6, watched: 1 })]
const names = ['The Last Ferry to Skarholm', 'Kestrel Down', 'Everyone at the Table Is Lying', 'Midsummer by the lake', "Grandad's boat trip", 'Night Shift', 'A Good Egg', 'Quarry Road', 'Paper Harbour', 'Yellow Pigs Fly', 'Moth Season', 'Salt & Copper', 'Gypsy Jazz', 'Slow Train, Blue Evening', 'The Longest Day of a Very Young Pigeon']
const begun = names.map((n, i) => P(film(n, { year: 1990 + i })))
const home = { continue: begun.slice(0, 8), nextUp: [] }
for (const [w, h, o] of [[390, 664, phone], [320, 568, phone], [844, 340, phone], [812, 325, phone], [667, 325, phone], [568, 280, phone], [768, 1024, phone], [1440, 900, {}], [1366, 625, {}], [1024, 700, {}]]) {
  const c = await b.context({ viewport: { width: w, height: h }, ...o, base: remote, mock: { movies: [...begun, ...manyFilms(20)], shows, home } })
  const p = await c.newPage()
  await p.goto(remote)
  await library(p); if (process.env.CSS) { await p.addStyleTag({ content: process.env.CSS }); await p.waitForTimeout(150) }
  const r = await p.evaluate(async () => {
    const out = []
    for (const bar of document.querySelectorAll('.film > .progress')) {
      const f = bar.parentElement, cover = f.querySelector('.cover'), t = cover.querySelector('.drawn-title text:last-child')
      if (!t) continue
      const y = Number(t.getAttribute('y')), size = Number(t.parentElement.getAttribute('font-size'))
      if (y < 200) continue
      const box = cover.getBoundingClientRect(), k = box.height / 300, top = bar.getBoundingClientRect().top - box.top
      const deep = /[gjpqy,]/.test(t.textContent)
      const foot = (y + (deep ? size * 0.22 : size * 0.01)) * k
      out.push({ text: t.textContent, where: f.closest('.now') ? 'row' : 'shelf', cover: `${Math.round(box.width)}x${Math.round(box.height)}`, letters: +(size * k).toFixed(1), gap: +(top - foot).toFixed(1) })
    }
    return out
  })
  const bad = r.filter((x) => x.gap < 0.5)
  console.log(`${w}x${h}: ${r.length} begun covers with the title at the foot; smallest gap ${Math.min(...r.map((x) => x.gap))}; touched or cut: ${bad.length}  ${bad.slice(0, 6).map((x) => `"${x.text}" (${x.where}, cover ${x.cover}, letters ${x.letters}) ${x.gap}`).join('; ')}`)
  if (w === 844 || w === 667) {
    await p.evaluate(() => { const el = document.querySelector('.now .shelf'); el.scrollLeft = 200 })
    await p.screenshot({ path: `${shots}/barfix-${w}x${h}.png` })
  }
  await c.close()
}
await b.close()
