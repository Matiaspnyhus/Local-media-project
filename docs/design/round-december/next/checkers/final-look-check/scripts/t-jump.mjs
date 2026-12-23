// How far does everything below move when the keyboard comes to a film with a
// long name in "Continue watching"? For several names, on a television and a PC.
import { open, remote, film, episode, manyFilms, manyShows, library, wait, shots } from './h.mjs'
const TV = 'Mozilla/5.0 (SMART-TV; Linux; Tizen 7.0) AppleWebKit/537.36 (KHTML, like Gecko) Version/7.0 Chrome/94.0.4606.31 TV Safari/537.36'
const b = await open()
const P = (it, ms = 1500000) => ({ ...it, positionMs: ms })
const shows = manyShows(8)
const names = ['Everyone at the Table Is Lying', "The Unlikely Correspondence of Margaret Thistlewood and the Clockmaker's Apprentice", 'The Longest Day of a Very Young Pigeon', 'A Small Orchestra for Large Rooms', 'Kestrel Down']
const home = { continue: names.map((n) => P(film(n, { year: 2012 }))), nextUp: [episode(shows[1], 1, 4, 'Fog, Then More Fog')] }
for (const [name, o] of Object.entries({ tv: { viewport: { width: 1920, height: 1080 }, userAgent: TV }, pc: { viewport: { width: 1440, height: 900 } } })) {
  const c = await b.context({ ...o, base: remote, mock: { movies: manyFilms(60), shows, home } })
  const p = await c.newPage()
  await p.goto(remote)
  await library(p)
  const r = await p.evaluate(async () => {
    const out = []
    const bar = () => document.querySelector('.switch-bar').getBoundingClientRect().top + scrollY
    for (const f of document.querySelectorAll('[data-key^="continue:"]')) {
      document.activeElement?.blur()
      await new Promise((r) => setTimeout(r, 60))
      const was = bar()
      f.focus({ preventScroll: true })
      await new Promise((r) => setTimeout(r, 60))
      const t = f.querySelector('.title')
      out.push(`${(t || f).textContent.slice(0, 22)}…: ${Math.round(bar() - was)}`)
    }
    return out
  })
  console.log(process.env.PORT === '18781' ? 'BEFORE' : 'NOW   ', name, r.join(' | '))
  await p.evaluate(() => document.querySelectorAll('[data-key^="continue:"]')[1].focus({ preventScroll: true }))
  await wait(150)
  await p.screenshot({ path: `${shots}/jump-${name}.png` })
  await c.close()
}
await b.close()
