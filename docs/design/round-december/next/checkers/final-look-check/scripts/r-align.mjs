// Does every line of facts begin exactly under (or over) the words it
// belongs to? Compares the first letter of each .facts line with the first
// letter of the block before it that starts at the same edge.
import { open, remote, film, show, episode, manyFilms, manyShows, library, wait, phone, settle } from './h.mjs'
const b = await open()
const P = (it, ms = 1500000) => ({ ...it, positionMs: ms })
const shows = manyShows(8)
const movies = [film('Hollow Everyone', { year: 2022, positionMs: 2800000 }), film('Nine Winters', { year: 2008, played: true }), ...manyFilms(20)]
const eps = [1, 2, 3, 4].map((i) => episode(shows[1], 1, i, 'Name of it', { played: i < 3, positionMs: i === 3 ? 900000 : 0 }))
const home = { continue: [P(movies[0], 2800000), P(episode(shows[0], 1, 2, 'Exact Change')), P(film('Kestrel Down', { year: 1979 }))], nextUp: [eps[2]] }
const seasons = { [shows[1].id]: [{ number: 1, title: 'Season 1', episodes: eps }] }
const look = () => {
  const start = (e) => { const w = document.createTreeWalker(e, NodeFilter.SHOW_TEXT); let n; while ((n = w.nextNode())) { const i = n.data.search(/\S/); if (i >= 0 && !n.parentElement.closest('.visually-hidden, .rest')) { const r = document.createRange(); r.setStart(n, i); r.setEnd(n, i + 1); const q = r.getBoundingClientRect(); if (q.width) return { x: q.left, y: q.top, ch: n.data[i] } } } }
  const out = []
  for (const f of document.querySelectorAll('.facts')) {
    const me = start(f)
    let prev = f.previousElementSibling
    while (prev && !start(prev)) prev = prev.previousElementSibling
    const box = f.parentElement.getBoundingClientRect()
    if (!me) continue
    out.push({ in: (f.parentElement.className || f.parentElement.tagName).slice(0, 24), text: f.textContent.slice(0, 22), offBox: +(me.x - box.left - parseFloat(getComputedStyle(f.parentElement).paddingLeft)).toFixed(1), offPrev: prev ? +(me.x - start(prev).x).toFixed(1) : null, line: prev ? Math.round(me.y - start(prev).y) : null })
  }
  const seen = new Set()
  return out.filter((o) => { const k = o.in + o.offBox; if (seen.has(k)) return false; seen.add(k); return true })
}
for (const [name, o] of Object.entries({ phone: { viewport: { width: 390, height: 664 }, ...phone }, pc: { viewport: { width: 1440, height: 900 } } })) {
  const c = await b.context({ ...o, base: remote, mock: { movies, shows, home, seasons } })
  const p = await c.newPage()
  await p.goto(remote); await library(p)
  console.log(name, 'home', JSON.stringify(await p.evaluate(look)))
  await p.fill('#search', 'hollow'); await wait(500)
  console.log(name, 'results', JSON.stringify(await p.evaluate(look)))
  await p.goto(remote + '/show/' + shows[1].id); await wait(500); await settle(p)
  console.log(name, 'show', JSON.stringify(await p.evaluate(look)))
  await p.goto(remote + '/watch/' + movies[0].id); await wait(500); await settle(p)
  console.log(name, 'player', JSON.stringify(await p.evaluate(look)))
  await p.addStyleTag({ content: '.watch-title .facts { margin-left: -.12em; }' }); await wait(100)
  console.log(name, 'player with .watch-title .facts { margin-left: -.12em }', JSON.stringify(await p.evaluate(look)))
  await c.close()
}
await b.close()
