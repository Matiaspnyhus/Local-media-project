// Imitated Windows contrast theme (forced colours), and reduced motion.
import { open, local, remote, film, show, episode, manyFilms, manyShows, library, wait, shots, phone, settle, sideways } from './h.mjs'
const b = await open()
const P = (it, ms = 1500000) => ({ ...it, positionMs: ms })
const shows = manyShows(8)
const movies = [film('Everyone at the Table Is Lying', { year: 2022, positionMs: 2800000 }), film('Nine Winters', { year: 2008, played: true }), film('The Glass Orchard', { year: 2024, playable: 'no', reasons: ['Its picture is 10-bit HEVC (H.265), which this browser cannot play.'] }), ...manyFilms(60)]
const eps = [1, 2, 3, 4, 5, 6].map((i) => episode(shows[1], 1, i, ['High Water', 'The Man from the Ministry', 'A Correction', 'Fog, Then More Fog', 'The Spare Bed', 'Low Water'][i - 1], { played: i < 4, positionMs: i === 4 ? 900000 : 0 }))
const home = { continue: [P(movies[0], 2800000), P(episode(shows[0], 1, 2, 'Exact Change')), P(film('Kestrel Down', { year: 1979 }))], nextUp: [eps[3]] }
const seasons = { [shows[1].id]: [{ number: 1, title: 'Season 1', episodes: eps }] }
const play = { audio: [{ index: 0, label: 'English · Dolby Digital Plus (E-AC-3) 5.1', selected: true, language: 'en' }, { index: 1, label: 'Deutsch · AAC stereo', language: 'de' }] }
for (const [name, o] of Object.entries({ pc: { viewport: { width: 1440, height: 900 } }, phone: { viewport: { width: 390, height: 844 }, ...phone } })) {
  for (const scheme of name === 'pc' ? ['light', 'dark'] : ['dark']) {
    const c = await b.context({ ...o, base: remote, colorScheme: scheme, forcedColors: 'active', mock: { movies, shows, home, seasons, play } })
    const p = await c.newPage()
    const shot = (n) => p.screenshot({ path: `${shots}/forced-${name}-${scheme}-${n}.png` })
    await p.goto(remote)
    await library(p)
    await p.evaluate(() => document.querySelector('.switch-bar ~ ul .film').focus())
    await p.keyboard.press('Tab')
    await wait(200)
    await shot('home')
    if (name === 'phone') { await p.click('.letters-opener button'); await wait(300); await shot('letters'); await p.keyboard.press('Escape') }
    await p.evaluate(() => scrollTo(0, 0))
    await p.click('#open-settings')
    await wait(400)
    await shot('settings')
    await p.goto(remote + '/show/' + shows[1].id)
    await wait(500)
    await shot('show')
    await p.goto(remote + '/watch/' + movies[2].id)
    await wait(700)
    await shot('player')
    await c.close()
  }
}
// reduced motion: is anything still moving?
for (const rm of ['reduce', 'no-preference']) {
  const c = await b.context({ viewport: { width: 1440, height: 900 }, base: remote, reducedMotion: rm, mock: { movies, shows, home, seasons, play } })
  const p = await c.newPage()
  await p.goto(remote)
  await library(p)
  const m = await p.evaluate(() => {
    const out = []
    for (const e of document.querySelectorAll('*')) for (const ps of [undefined, '::before', '::after']) {
      const s = getComputedStyle(e, ps)
      if ((s.transitionDuration || '0s').split(',').some((x) => parseFloat(x) > 0.02)) out.push('transition ' + (e.className.baseVal ?? e.className))
      if (s.animationName !== 'none' && parseFloat(s.animationDuration) > 0.02) out.push('animation ' + s.animationName)
    }
    return { behaviour: getComputedStyle(document.documentElement).scrollBehavior, moving: [...new Set(out)].slice(0, 10), running: document.getAnimations().length }
  })
  console.log('motion', rm, JSON.stringify(m))
  await c.close()
}
await b.close()
