// Contrast of the letters (still, under the mouse, pressed), then of every
// button and link on every page; and three quick presses of "Try again".
import { open, local, remote, phone, manyFilms, manyShows, film, library, wait, shots } from './h.mjs'
const b = await open()
const base = { movies: manyFilms(1000), shows: manyShows(75), home: {} }
const parts = (c) => c.slice(c.indexOf('(') + 1, -1).split(',').map(Number)
const lum = (c) => {
  const v = parts(c).slice(0, 3).map((x) => x / 255).map((x) => (x <= 0.03928 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4))
  return 0.2126 * v[0] + 0.7152 * v[1] + 0.0722 * v[2]
}
const ratio = (a, d) => {
  const [x, y] = [lum(a), lum(d)].sort((m, n) => n - m)
  return +((x + 0.05) / (y + 0.05)).toFixed(2)
}
// the colour of the words and of what is behind them
const colours = (e) => {
  const clear = (c) => c.split(',').length === 4 && Number(c.split(',')[3].replace(')', '')) === 0
  const st = getComputedStyle(e)
  let q = e
  let bg = st.backgroundColor
  while (clear(bg) && q.parentElement) {
    q = q.parentElement
    bg = getComputedStyle(q).backgroundColor
  }
  if (clear(bg)) bg = getComputedStyle(document.documentElement).backgroundColor
  return [st.color, bg, e.textContent.trim().slice(0, 24)]
}
for (const scheme of ['light', 'dark'])
  for (const [w, h] of [[390, 844], [760, 900], [1100, 800], [1440, 900]]) {
    const c = await b.context({ viewport: { width: w, height: h }, mock: base, colorScheme: scheme })
    const p = await c.newPage()
    await p.goto(local)
    await library(p)
    await p.evaluate(() => window.scrollTo(0, 9000))
    await wait(250)
    const out = []
    let worst = 99
    const test = async (name, sel) => {
      const e = await p.$(sel)
      if (!e) return out.push(name + ' none')
      const v = []
      const add = async () => { const s = await e.evaluate(colours); v.push(ratio(s[0], s[1])) }
      await add()
      await e.hover()
      await wait(250)
      await add()
      await p.mouse.down()
      await wait(150)
      await add()
      await p.mouse.move(5, h - 5)
      await p.mouse.up()
      await wait(100)
      worst = Math.min(worst, ...v)
      out.push(`${name} ${v.join('/')}`)
    }
    if (w === 1440) {
      await test('marked letter in the row', '.letters .plates [aria-current]')
      await test('another letter', '.letters .plates button:nth-child(20)')
    } else {
      await test('A–Z', '.letters-opener button')
      await p.click('.letters-opener button')
      await p.waitForSelector('.sheet')
      await wait(150)
      await test('marked on the sheet', '.sheet .plates [aria-current]')
      await test('another on the sheet', '.sheet .plates button:nth-child(20)')
      await test('Close', '.sheet-head button')
    }
    console.log(`F20 ${scheme} ${w}: ${out.join('; ')} (still/mouse/pressed) ${worst < 4.5 ? '<<< TOO WEAK' : 'ok'}`)
    await c.close()
  }
for (const scheme of ['light', 'dark']) {
  const some = { ...base, movies: base.movies.slice(0, 60), home: { continue: [film('Tarn', { positionMs: 900000 })], nextUp: [] } }
  const c = await b.context({ viewport: { width: 1440, height: 900 }, mock: some, colorScheme: scheme })
  const p = await c.newPage()
  const low = []
  const pages = { home: '/', settings: '/', connect: '/', show: `/show/${base.shows[0].id}`, watch: `/watch/${base.movies[0].id}` }
  for (const name of Object.keys(pages)) {
    await p.goto(local + pages[name])
    await wait(700)
    if (name === 'settings' || name === 'connect') await p.click(`#open-${name}`)
    await wait(300)
    const list = await p.$$('button:visible, a:visible, summary:visible')
    for (const e of list.slice(0, 40)) {
      if (!(await e.isEnabled())) continue
      try {
        const s = await e.evaluate(colours)
        await e.hover({ timeout: 800 })
        await wait(180)
        const o = await e.evaluate(colours)
        const r = [ratio(s[0], s[1]), ratio(o[0], o[1])]
        if (Math.min(...r) < 4.5) low.push(`${name} "${s[2]}" ${r.join(' -> ')} ${o[0]} on ${o[1]}`)
      } catch {
        // covered by something else
      }
    }
  }
  console.log(`all buttons and links, ${scheme}: ${low.length ? '<<< ' + low.join('; ') : 'none below 4.5, still or under the mouse'}`)
  await c.close()
}
const c = await b.context({ viewport: { width: 390, height: 844 }, ...phone, base: remote })
const p = await c.newPage()
let n = 0
await c.route((u) => u.pathname === '/api/state', (r) => { n++; return r.abort('connectionrefused') })
await p.goto(remote)
await p.waitForSelector('.primary')
await wait(100)
n = 0
await p.evaluate(() => {
  const e = document.querySelector('.primary')
  e.click()
  setTimeout(() => e.click(), 60)
  setTimeout(() => e.click(), 300)
})
await wait(1300)
console.log(`F26 three presses within 0.3 s: asked ${n} time(s)`)
await c.close()
await b.close()
