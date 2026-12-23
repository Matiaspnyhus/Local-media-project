// On every page and at several sizes: is everything that can be pressed at
// least 44 dots high and wide (measured by what is really hit when pressing
// around its middle), and does nothing stick out sideways?
import { open, local, remote, film, show, episode, manyFilms, manyShows, library, wait, sideways, phone, settle } from './h.mjs'
const b = await open()
const P = (it, ms = 1500000) => ({ ...it, positionMs: ms })
const shows = manyShows(8)
const movies = [...manyFilms(120)]
const home = { continue: [P(film('Everyone at the Table Is Lying', { year: 2022 })), P(episode(shows[0], 1, 2, 'Exact Change')), P(film('Kestrel Down', { year: 1979 }))], nextUp: [episode(shows[1], 1, 4, 'Fog, Then More Fog')] }
const play = { audio: [{ index: 0, label: 'English · Dolby Digital Plus (E-AC-3) 5.1', selected: true, language: 'en' }, { index: 1, label: 'Deutsch · AAC stereo', language: 'de' }], subtitles: [{ index: 0, label: 'English · separate file', language: 'en', url: '/none.vtt' }] }
const measure = () => {
  const out = []
  const all = document.querySelectorAll('a[href], button, summary, input, select, textarea, [tabindex="0"], [role="button"]')
  for (const e of all) {
    let box = e
    if (e.matches('input[type=checkbox], input[type=radio]')) box = e.closest('label') || e
    const st = getComputedStyle(e)
    if (st.visibility === 'hidden' || st.display === 'none' || e.closest('video')) continue
    e.scrollIntoView({ block: 'center', inline: 'nearest' })
    const r = box.getBoundingClientRect()
    if (r.width < 2 || r.height < 2 || e.closest('.visually-hidden')) continue
    const cx = Math.min(Math.max(r.left + r.width / 2, 1), innerWidth - 1), cy = r.top + r.height / 2
    const mine = (x, y) => { const t = document.elementFromPoint(x, y); return t && (t === e || e.contains(t) || box.contains(t) || (t.closest('a, button, summary, label') === e)) }
    let up = 0, down = 0, left = 0, right = 0
    while (up < 40 && mine(cx, cy - up - 1)) up++
    while (down < 40 && mine(cx, cy + down + 1)) down++
    while (left < 40 && mine(cx - left - 1, cy)) left++
    while (right < 40 && mine(cx + right + 1, cy)) right++
    const h = up + down + 1, w = left + right + 1
    if (h < 43.5 || w < 43.5) out.push(`${(e.id && '#' + e.id) || e.getAttribute('data-testid') || e.className || e.tagName} "${(e.getAttribute('aria-label') || e.textContent || e.placeholder || '').trim().slice(0, 28)}" hit ${w}x${h}, box ${Math.round(r.width)}x${Math.round(r.height)}`)
  }
  return { n: all.length, out }
}
const sizes = { '390x664': { viewport: { width: 390, height: 664 }, ...phone }, '320x568': { viewport: { width: 320, height: 568 }, ...phone }, '375x553': { viewport: { width: 375, height: 553 }, ...phone }, '844x340': { viewport: { width: 844, height: 340 }, ...phone }, '812x325': { viewport: { width: 812, height: 325 }, ...phone }, '768x1024': { viewport: { width: 768, height: 1024 }, ...phone }, '1440x900': { viewport: { width: 1440, height: 900 } } }
for (const [name, o] of Object.entries(sizes)) {
  const c = await b.context({ ...o, base: remote, mock: { movies, shows, home, play } })
  const p = await c.newPage()
  const say = async (what) => { const m = await p.evaluate(measure); const s = await sideways(p); if (m.out.length || s) console.log(`${name} ${what}: sideways ${s}; too small: ${m.out.join(' | ') || 'none'}`); else console.log(`${name} ${what}: ${m.n} controls, all at least 44x44, sideways 0`) }
  await p.goto(remote)
  await library(p)
  await say('home')
  if (await p.$('.letters-opener button')) { const op = await p.$('.letters-opener button'); if (await op.isVisible()) { await op.click(); await wait(250); await say('letters'); await p.keyboard.press('Escape'); await wait(150) } }
  await p.evaluate(() => scrollTo(0, 0))
  await p.click('#open-settings')
  await wait(300)
  await say('settings')
  await p.keyboard.press('Escape')
  await p.goto(remote)
  await library(p)
  await p.fill('#search', 'amber')
  await wait(600)
  await say('results')
  await p.fill('#search', 'zzzz')
  await wait(600)
  await say('nothing found')
  await p.goto(remote + '/show/' + shows[1].id)
  await wait(500)
  await say('show page ' + (await p.evaluate(() => (document.querySelector('.show-page') ? '(open)' : location.pathname + ' NOT OPEN'))))
  await c.close()
}
// entrance pages of the real program
for (const [name, o] of Object.entries(sizes)) {
  const c = await b.context({ ...o, base: remote, guest: true })
  const p = await c.newPage()
  await p.goto(remote)
  await p.waitForSelector('input')
  await settle(p)
  const m = await p.evaluate(measure)
  console.log(`${name} sign-in: sideways ${await sideways(p)}; too small: ${m.out.join(' | ') || 'none'}`)
  await c.close()
}
await b.close()
