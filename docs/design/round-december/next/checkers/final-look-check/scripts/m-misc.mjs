// Leftover measurements: a heading in a very small window, letters twice as
// large, the facts line in the player, titles against the progress bar.
import { open, local, remote, film, show, episode, manyFilms, manyShows, library, wait, sideways, phone, settle, shots, rect } from './h.mjs'
const b = await open()
const P = (it, ms = 1500000) => ({ ...it, positionMs: ms })
const shows = [show('Northbound', { year: 2022, episodes: 6, watched: 1 }), show('Allotment Wars', { episodes: 8 }), show('The Tide Office', { year: 2019 }), show('Correspondences', { year: 2001 }), show('Extraordinarily', { year: 2003 })]
const long = "The Unlikely Correspondence of Margaret Thistlewood and the Clockmaker's Apprentice"
const movies = manyFilms(60)
const begun = [P(film('The Last Ferry to Skarholm', { year: 2016 })), P(episode(shows[0], 1, 2, 'Exact Change')), P(film(long, { year: 2012 })), P(film('Kestrel Down', { year: 1979 })), P(film('The Last Ferry to Skarholm Again', { year: 2017 })), P(film('Everyone at the Table Is Lying', { year: 2022 })), P(film('Midsummer at the lake', { year: 0 })), P(film("Grandad's boat", { year: 0 }))]
const home = { continue: begun, nextUp: [episode(shows[1], 1, 4, 'Fog, Then More Fog')] }

// how a heading is broken: the words that are cut in the middle
const broken = (p, sel) => p.evaluate((q) => {
  const out = []
  for (const h of document.querySelectorAll(q)) {
    const w = document.createTreeWalker(h, NodeFilter.SHOW_TEXT)
    let n, last = null
    while ((n = w.nextNode())) {
      for (let i = 0; i < n.data.length; i++) {
        const r = document.createRange()
        r.setStart(n, i); r.setEnd(n, i + 1)
        const b = r.getClientRects()[0]
        if (!b || !b.width) { last = null; continue }
        const ch = n.data[i]
        if (/\s/.test(ch)) { last = null; continue }
        if (last && b.top > last.b.top + last.b.height * 0.5 && !/[-/\u00ad]/.test(last.ch)) out.push(h.textContent.slice(0, 30) + ' … breaks between "' + last.ch + '" and "' + ch + '"')
        last = { b, ch }
      }
    }
  }
  return out
}, sel)

console.log('--- the heading of a show in small windows')
for (const [w, h] of [[320, 256], [320, 568], [360, 200], [375, 553], [667, 325], [568, 280], [812, 325], [844, 338], [480, 300], [600, 320], [720, 300], [1440, 900]]) {
  const c = await b.context({ viewport: { width: w, height: h }, ...phone, base: remote, mock: { movies, shows, home } })
  const p = await c.newPage()
  const say = []
  for (const s of [shows[0], shows[3], shows[4]]) {
    await p.goto(remote + '/show/' + s.id)
    await p.waitForSelector('.show-page')
    await settle(p)
    const m = await broken(p, 'h1, h2')
    if (m.length || (await sideways(p))) say.push(m.join('; ') + ' sideways ' + (await sideways(p)))
  }
  console.log(`${w}x${h}: ${say.join(' || ') || 'whole words, sideways 0'}`)
  await c.close()
}

console.log('--- letters twice as large (root 32 dots) and one and a half times')
for (const [w, h, o] of [[390, 664, phone], [844, 340, phone], [1440, 900, {}], [320, 568, phone]]) {
  for (const f of [24, 32]) {
    const c = await b.context({ viewport: { width: w, height: h }, ...o, base: remote, mock: { movies, shows, home, play: { audio: [{ index: 0, label: 'English · Dolby Digital Plus (E-AC-3) 5.1', selected: true, language: 'en' }, { index: 1, label: 'Deutsch · AAC stereo', language: 'de' }] } }, init: `document.addEventListener('DOMContentLoaded', () => { const s = document.createElement('style'); s.textContent = 'html{font-size:${f}px !important}'; document.head.appendChild(s) })` })
    const p = await c.newPage()
    await p.goto(remote + '/watch/' + movies[0].id)
    await p.waitForSelector('.screen')
    await settle(p)
    const s = await rect(p, '.screen'), b2 = await rect(p, '.watch-bar')
    const sw = await sideways(p)
    await p.goto(remote)
    await library(p)
    const go = await rect(p, '.lead .go')
    console.log(`${w}x${h}, letters ${f}: film page bar ends ${b2 && b2.bottom}, picture ${s.y}-${s.bottom} (${s.w}x${s.h}) of ${h}, sideways ${sw}; home sideways ${await sideways(p)}, Carry on ${go && go.y}-${go && go.bottom}`)
    if (f === 32) await p.screenshot({ path: `${shots}/large-home-${w}x${h}.png` })
    await c.close()
  }
}

console.log('--- the facts line in the player against the title')
for (const [w, h] of [[390, 664], [844, 340], [320, 568], [1440, 900]]) {
  const c = await b.context({ viewport: { width: w, height: h }, ...(w < 1000 ? phone : {}), base: remote, mock: { movies, shows, home } })
  const p = await c.newPage()
  await p.goto(remote + '/watch/' + movies[0].id)
  await p.waitForSelector('.watch-title')
  await settle(p)
  console.log(`${w}x${h}:`, await p.evaluate(() => {
    const first = (e) => { const w = document.createTreeWalker(e, NodeFilter.SHOW_TEXT); let n; while ((n = w.nextNode())) { if (n.data.trim()) { const r = document.createRange(); r.setStart(n, 0); r.setEnd(n, 1); return +r.getBoundingClientRect().left.toFixed(2) } } }
    const t = document.querySelector('.watch-title')
    return Array.from(t.children).map((e) => `${e.tagName}.${e.className} text starts at ${first(e)}, top ${Math.round(e.getBoundingClientRect().top)}`).join('; ')
  }))
  await c.close()
}

console.log('--- titles on drawn covers against the progress bar')
for (const [w, h, o] of [[390, 664, phone], [320, 568, phone], [844, 340, phone], [812, 325, phone], [667, 325, phone], [568, 280, phone], [768, 1024, phone], [1440, 900, {}], [1366, 625, {}], [1024, 700, {}]]) {
  const c = await b.context({ viewport: { width: w, height: h }, ...o, base: remote, mock: { movies: [...begun.filter((x) => x.kind === 'movie'), ...movies], shows, home } })
  const p = await c.newPage()
  await p.goto(remote)
  await library(p)
  const r = await p.evaluate(() => {
    const out = []
    for (const f of document.querySelectorAll('.film, .lead')) {
      const cover = f.querySelector('.cover')
      const bar = f.querySelector('.cover .progress, .cover .bar, .cover [role=progressbar], .cover progress')
      const name = cover && cover.querySelector('.name, .drawn-title, text, .words')
      if (!cover) continue
      out.push({ key: f.getAttribute('data-key'), cover: cover.innerHTML.slice(0, 0), bar: bar && bar.className, name: name && (name.className.baseVal ?? name.className) })
    }
    return { sample: document.querySelector('.now .shelf li:nth-child(2) .cover')?.outerHTML.slice(0, 1500), out: out.slice(0, 4) }
  })
  if (w === 390) console.log(JSON.stringify(r).slice(0, 2600))
  await c.close()
}
await b.close()
