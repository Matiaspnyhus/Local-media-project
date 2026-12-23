// A television: is the page the same at every way of counting its dots, are
// the names of the first row in view, what is seen while going down.
import { open, local, film, show, episode, manyFilms, manyShows, library, wait, shots, sideways } from './h.mjs'
const TV = 'Mozilla/5.0 (SMART-TV; Linux; Tizen 7.0) AppleWebKit/537.36 (KHTML, like Gecko) Version/7.0 Chrome/94.0.4606.31 TV Safari/537.36'
const b = await open()
const P = (it, ms = 1500000) => ({ ...it, positionMs: ms })
const shows = manyShows(8)
const movies = manyFilms(120)
const homes = {
  'several begun and next up': { continue: [P(film('Everyone at the Table Is Lying', { year: 2022 })), P(episode(shows[0], 1, 2, 'Exact Change')), P(film("The Unlikely Correspondence of Margaret Thistlewood and the Clockmaker's Apprentice", { year: 2012 })), P(film('Kestrel Down', { year: 1979 }))], nextUp: [episode(shows[1], 1, 4, 'Fog, Then More Fog'), episode(shows[2], 1, 2, 'The Spare Bed')] },
  'eight begun, four next': { continue: movies.slice(3, 11).map((f) => P(f)), nextUp: [0, 1, 2, 3].map((i) => episode(shows[i], 1, i + 2, 'Something Happens Here')) },
  'one begun': { continue: [P(film('Tarn', { year: 2023 }))], nextUp: [] },
  'nothing begun': { continue: [], nextUp: [] },
}
const sizes = { '1920x1080': { viewport: { width: 1920, height: 1080 } }, '960x540 dpr 2': { viewport: { width: 960, height: 540 }, deviceScaleFactor: 2 }, '1280x720 dpr 1.5': { viewport: { width: 1280, height: 720 }, deviceScaleFactor: 1.5 }, '3840x2160': { viewport: { width: 3840, height: 2160 } }, '960x490 (with a toolbar)': { viewport: { width: 960, height: 490 }, deviceScaleFactor: 2 }, '1920x950 (with a toolbar)': { viewport: { width: 1920, height: 950 } } }
for (const [size, o] of Object.entries(sizes)) {
  for (const [name, home] of Object.entries(homes)) {
    const c = await b.context({ ...o, userAgent: TV, mock: { movies, shows, home } })
    const p = await c.newPage()
    await p.goto(local)
    await library(p)
    const r = await p.evaluate(() => {
      const k = 1080 / innerHeight, w = 1920 / innerWidth
      const y = (v) => Math.round(v * w)
      const list = document.querySelector('.switch-bar ~ ul')
      const first = list.children[0], cover = first.querySelector('.cover').getBoundingClientRect(), title = first.querySelector('.title').getBoundingClientRect()
      const s = document.querySelector('#search'), ctx = document.createElement('canvas').getContext('2d')
      const st = getComputedStyle(s)
      ctx.font = `${st.fontWeight} ${st.fontSize} ${st.fontFamily}`
      const hint = ctx.measureText(s.placeholder).width, room = s.clientWidth - parseFloat(st.paddingLeft) - parseFloat(st.paddingRight)
      const smallest = Math.min(...Array.from(document.querySelectorAll('main *')).filter((e) => e.children.length === 0 && e.textContent.trim() && !e.closest('svg, .visually-hidden, .rest') && e.getBoundingClientRect().top < innerHeight && e.getBoundingClientRect().width > 1).map((e) => parseFloat(getComputedStyle(e).fontSize)))
      const go = document.querySelector('.go')
      return { root: getComputedStyle(document.documentElement).fontSize, cover: [y(cover.top), y(cover.bottom)], title: [y(title.top), y(title.bottom)], hint: `${Math.round(hint)} of ${Math.round(room)}`, cut: hint > room, smallest: +(smallest * w).toFixed(1), low: Math.round(innerHeight * w), narrow: matchMedia('(max-width: 719px), (max-width: 960px) and (max-height: 500px) and (orientation: landscape)').matches, go: go && y(go.getBoundingClientRect().bottom), row: Array.from(list.children).findIndex((e) => e.getBoundingClientRect().top > cover.top + 5) }
    })
    console.log(`${size}, ${name}: root ${r.root}, first row covers ${r.cover[0]}-${r.cover[1]}, names from ${r.title[0]} (as on 1920 dots; window ends ${r.low}; clear until ${Math.round(r.low * 0.95)}) ${r.title[1] <= r.low * 0.95 ? 'names seen' : '<<< NAMES NOT CLEARLY SEEN'}, search hint ${r.hint}${r.cut ? ' <<< CUT' : ''}, smallest letters ${r.smallest}, ${r.row} in a row${r.narrow ? ' <<< TREATED AS A PHONE' : ''}, sideways ${await sideways(p)}`)
    if (name.startsWith('several')) await p.screenshot({ path: `${shots}/tv-${size.split(' ')[0]}.png` })
    if (name.startsWith('several') && (size === '1920x1080' || size.startsWith('960x540'))) {
      // going down with the keyboard: what is at the upper edge
      await p.evaluate(() => document.querySelector('.switch-bar ~ ul .film').focus())
      await wait(300)
      await p.screenshot({ path: `${shots}/tv-down1-${size.split(' ')[0]}.png` })
      await p.evaluate(() => document.querySelectorAll('.switch-bar ~ ul .film')[10].focus())
      await wait(300)
      await p.screenshot({ path: `${shots}/tv-down2-${size.split(' ')[0]}.png` })
    }
    await c.close()
  }
}
await b.close()
