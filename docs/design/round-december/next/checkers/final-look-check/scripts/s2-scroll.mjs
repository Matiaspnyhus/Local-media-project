// Scrolling through 1000 films at the speeds of a finger (60, 120 and 240
// dots per picture), with this processor slowed down four and six times.
import { open, remote, film, episode, manyFilms, manyShows, wait, phone } from './h.mjs'
const b = await open()
const P = (it, ms = 1500000) => ({ ...it, positionMs: ms })
const shows = manyShows(75), movies = manyFilms(1000)
const home = { continue: [P(movies[0]), P(movies[40])], nextUp: [episode(shows[1], 1, 4, 'Fog, Then More Fog')] }
const at = (a, q) => [...a].sort((x, y) => x - y)[Math.min(a.length - 1, Math.floor(a.length * q))]
for (const rate of [4, 6]) for (const step of [60, 120, 240]) {
  const c = await b.context({ viewport: { width: 390, height: 664 }, ...phone, base: remote, mock: { movies, shows, home } })
  const p = await c.newPage()
  const s = await c.newCDPSession(p)
  await p.goto(remote)
  await p.waitForSelector('[data-key^="films:"]')
  await wait(1200)
  await s.send('Emulation.setCPUThrottlingRate', { rate })
  const g = await p.evaluate(async (d) => {
    const gaps = []
    let last = performance.now()
    for (let i = 0; i < 240; i++) {
      scrollBy(0, d)
      await new Promise((r) => requestAnimationFrame(r))
      const n = performance.now()
      gaps.push(n - last)
      last = n
    }
    return gaps
  }, step)
  console.log(`${process.env.PORT === '18781' ? 'BEFORE' : 'NOW   '} slowed ${rate}x, ${step} dots a picture: middle ${at(g, 0.5).toFixed(0)} ms, one in ten slower than ${at(g, 0.9).toFixed(0)} ms, slowest ${at(g, 1).toFixed(0)} ms, above 34 ms: ${g.filter((x) => x > 34).length} of 240`)
  await c.close()
}
await b.close()
