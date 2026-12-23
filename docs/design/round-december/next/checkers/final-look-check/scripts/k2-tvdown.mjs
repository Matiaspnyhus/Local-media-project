// On a television, the page moved down a little at a time: what stands at the
// upper edge. One picture of the upper 200 dots for each step.
import { open, local, film, show, episode, manyFilms, manyShows, library, wait, shots } from './h.mjs'
const TV = 'Mozilla/5.0 (SMART-TV; Linux; Tizen 7.0) AppleWebKit/537.36 (KHTML, like Gecko) Version/7.0 Chrome/94.0.4606.31 TV Safari/537.36'
const b = await open()
const P = (it, ms = 1500000) => ({ ...it, positionMs: ms })
const shows = manyShows(8)
const home = { continue: [P(film('Everyone at the Table Is Lying', { year: 2022 })), P(episode(shows[0], 1, 2, 'Exact Change')), P(film('Kestrel Down', { year: 1979 }))], nextUp: [episode(shows[1], 1, 4, 'Fog, Then More Fog')] }
const c = await b.context({ viewport: { width: 1920, height: 1080 }, userAgent: TV, mock: { movies: manyFilms(120), shows, home } })
const p = await c.newPage()
await p.goto(local)
await library(p)
for (const y of [0, 20, 40, 60, 80, 100, 130, 480, 560]) {
  await p.evaluate((v) => window.scrollTo(0, v), y)
  await wait(200)
  await p.screenshot({ path: `${shots}/tvtop-${y}.png`, clip: { x: 0, y: 0, width: 1920, height: 190 } })
}
// by the keyboard, one stop after the other, from the top
await p.evaluate(() => window.scrollTo(0, 0))
await p.evaluate(() => document.querySelector('#search').focus())
const at = []
for (let i = 0; i < 24; i++) {
  await p.keyboard.press('Tab')
  await wait(60)
  at.push(await p.evaluate(() => `${Math.round(scrollY)}:${(document.activeElement.getAttribute('data-key') || document.activeElement.textContent).slice(0, 12)}`))
}
console.log(at.join('  '))
await c.close()
await b.close()
