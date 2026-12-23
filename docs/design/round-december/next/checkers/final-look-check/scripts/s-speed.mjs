// How quick is the page with 1000 films on a slow phone (this processor
// slowed down four times)? The same steps for whichever version runs on PORT.
import { open, remote, film, episode, manyFilms, manyShows, wait, phone } from './h.mjs'
const b = await open()
const P = (it, ms = 1500000) => ({ ...it, positionMs: ms })
const shows = manyShows(75), movies = manyFilms(1000)
const home = { continue: [P(movies[0]), P(movies[40]), P(film('Kestrel Down', { year: 1979 }))], nextUp: [episode(shows[1], 1, 4, 'Fog, Then More Fog')] }
const med = (a) => [...a].sort((x, y) => x - y)[Math.floor(a.length / 2)]
const all = {}
const note = (k, v) => (all[k] = all[k] || []).push(v)
for (let round = 0; round < 3; round++) {
  const c = await b.context({ viewport: { width: 390, height: 664 }, ...phone, base: remote, mock: { movies, shows, home } })
  const p = await c.newPage()
  const s = await c.newCDPSession(p)
  await s.send('Emulation.setCPUThrottlingRate', { rate: 4 })
  await p.addInitScript(() => {
    window.long = []
    new PerformanceObserver((l) => l.getEntries().forEach((e) => window.long.push(e.duration))).observe({ type: 'longtask', buffered: true })
  })
  const t0 = Date.now()
  await p.goto(remote)
  await p.waitForSelector('[data-key^="films:"]')
  note('first films after', Date.now() - t0)
  await wait(800)
  note('busy while loading', Math.round(await p.evaluate(() => window.long.reduce((x, y) => x + y, 0))))
  // from pressing a thing until the next picture is on the screen
  const act = async (name, fn, arg) => {
    const ms = await p.evaluate(async ([f, a]) => {
      const go = new Function('a', f)
      const t = performance.now()
      go(a)
      await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)))
      return performance.now() - t
    }, [fn, arg])
    note(name, Math.round(ms))
    await wait(500)
  }
  await p.evaluate(() => scrollTo(0, 5000))
  await wait(500)
  await act('Films to Shows', `[...document.querySelectorAll('.switch button')].find((b) => b.textContent.startsWith('Shows')).click()`)
  await act('Shows to Films', `[...document.querySelectorAll('.switch button')].find((b) => b.textContent.startsWith('Films')).click()`)
  // through the list, 600 dots at a time
  await p.evaluate(() => { window.long.length = 0 })
  const frames = await p.evaluate(async () => {
    const gaps = []
    let last = performance.now()
    for (let i = 0; i < 90; i++) {
      scrollBy(0, 600)
      await new Promise((r) => requestAnimationFrame(r))
      const n = performance.now()
      gaps.push(n - last)
      last = n
    }
    return gaps
  })
  note('scrolling: middle picture', Math.round(med(frames)))
  note('scrolling: slowest picture', Math.round(Math.max(...frames)))
  await p.evaluate(() => scrollTo(0, 0))
  await wait(300)
  for (const q of ['a', 'am', 'amb', 'amber']) {
    await act('typing in the search', `const i = document.querySelector('#search'); Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(i, a); i.dispatchEvent(new Event('input', { bubbles: true }))`, q)
  }
  await c.close()
}
console.log(process.env.PORT === '18781' ? 'BEFORE' : 'NOW', Object.entries(all).map(([k, v]) => `${k}: ${med(v)} ms (${v.join(', ')})`).join('\n  '))
await b.close()
