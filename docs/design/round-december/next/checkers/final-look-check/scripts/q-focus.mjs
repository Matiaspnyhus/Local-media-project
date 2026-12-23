// By keyboard through every page: does each stop look different when the
// keyboard is on it, is it in view, and does anything else on the page move?
import { open, remote, film, show, episode, manyFilms, manyShows, library, wait, shots, phone, settle } from './h.mjs'
const b = await open()
const P = (it, ms = 1500000) => ({ ...it, positionMs: ms })
const shows = manyShows(8)
const long = "The Unlikely Correspondence of Margaret Thistlewood and the Clockmaker's Apprentice"
const movies = [film('Everyone at the Table Is Lying', { year: 2022, positionMs: 2800000 }), film(long, { year: 2012 }), film('VID_20190714_183002_edited_final_version', { year: 0 }), film('The Glass Orchard', { year: 2024, playable: 'no', reasons: ['x'] }), ...manyFilms(14)]
const eps = [1, 2, 3, 4, 5, 6].map((i) => episode(shows[1], 1, i, ['High Water', 'The Man from the Ministry', 'A Correction', 'Fog, Then More Fog', 'The Spare Bed', 'Low Water'][i - 1], { played: i < 4 }))
const home = { continue: [P(movies[0], 2800000), P(episode(shows[0], 1, 2, 'Exact Change')), P(film(long, { year: 2012 })), P(film('Kestrel Down', { year: 1979 }))], nextUp: [eps[3]] }
const seasons = { [shows[1].id]: [{ number: 1, title: 'Season 1', episodes: eps }] }
const play = { audio: [{ index: 0, label: 'English · Dolby Digital Plus (E-AC-3) 5.1', selected: true, language: 'en' }, { index: 1, label: 'Deutsch · AAC stereo', language: 'de' }] }
const TV = 'Mozilla/5.0 (SMART-TV; Linux; Tizen 7.0) AppleWebKit/537.36 (KHTML, like Gecko) Version/7.0 Chrome/94.0.4606.31 TV Safari/537.36'
const { createRequire } = await import('node:module')
const views = { pc: { viewport: { width: 1440, height: 900 } }, phone: { viewport: { width: 390, height: 664 }, isMobile: false, hasTouch: true }, side: { viewport: { width: 844, height: 340 }, hasTouch: true }, tv: { viewport: { width: 1920, height: 1080 }, userAgent: TV } }
const only = process.argv[2]
for (const [name, o] of Object.entries(views)) {
  if (only && only !== name) continue
  for (const scheme of name === 'tv' ? ['dark'] : ['light', 'dark']) {
    const c = await b.context({ ...o, base: remote, colorScheme: scheme, mock: { movies, shows, home, seasons, play } })
    const p = await c.newPage()
    const walk = async (what, prepare) => {
      await prepare()
      await settle(p)
      await p.evaluate(() => { document.activeElement?.blur(); scrollTo(0, 0) })
      const weak = [], moved = [], hidden = []
      let n = 0, first
      for (; n < 90; n++) {
        await p.keyboard.press('Tab')
        await wait(40)
        const m = await p.evaluate(() => {
          const e = document.activeElement
          if (!e || e === document.body) return null
          if (e.tagName === 'VIDEO') return { video: true }
          const key = e.getAttribute('data-key') || e.id || e.getAttribute('data-testid') || (e.textContent || '').trim().slice(0, 24)
          const r = (e.querySelector('.cover') || e).getBoundingClientRect()
          // what carries the frame: the thing itself, or something in or beside it
          const near = [e, ...e.querySelectorAll('*'), ...(e.parentElement ? e.parentElement.querySelectorAll(':scope > *') : [])]
          let ring = null
          for (const x of near) {
            const s = getComputedStyle(x)
            if (s.outlineStyle !== 'none' && parseFloat(s.outlineWidth) >= 2) { ring = { w: s.outlineWidth, c: s.outlineColor }; break }
          }
          const cx = Math.max(0, Math.min(r.right, innerWidth) - Math.max(r.left, 0)), cy = Math.max(0, Math.min(r.bottom, innerHeight) - Math.max(r.top, 0))
          return { key, ring, seen: r.width * r.height ? (cx * cy) / (r.width * r.height) : 0 }
        })
        if (!m) break
        if (m.video) continue
        if (first === m.key) break
        first = first || m.key
        if (!m.ring) weak.push(m.key)
        if (m.seen < 0.98) hidden.push(`${m.key} ${Math.round(m.seen * 100)} %`)
      }
      console.log(`${name} ${scheme} ${what}: ${n} stops; no frame: ${weak.join(', ') || 'none'}; not wholly in view: ${hidden.join(', ') || 'none'}`)
    }
    await walk('home', async () => { await p.goto(remote); await library(p) })
    await walk('settings', async () => { await p.goto(remote); await library(p); await p.click('#open-settings') })
    await walk('results', async () => { await p.goto(remote); await library(p); await p.fill('#search', 'the'); await wait(500) })
    await walk('show', async () => { await p.goto(remote + '/show/' + shows[1].id); await p.waitForSelector('.show-page') })
    await walk('player', async () => { await p.goto(remote + '/watch/' + movies[4].id); await p.waitForSelector('.screen') })
    // does the page move when a shortened name is shown whole?
    await p.goto(remote)
    await library(p)
    const jump = await p.evaluate(async (long) => {
      const out = []
      const tops = () => Array.from(document.querySelectorAll('main .film, .switch-bar, footer')).map((e) => e.getBoundingClientRect().top + scrollY)
      const films = Array.from(document.querySelectorAll('.film')).filter((f) => f.textContent.includes('The Unlikely') || f.textContent.includes('VID_'))
      for (const f of films) {
        document.activeElement?.blur()
        await new Promise((r) => setTimeout(r, 60))
        const before = tops(), h = document.documentElement.scrollHeight
        f.focus({ preventScroll: true })
        await new Promise((r) => setTimeout(r, 60))
        const after = tops()
        const d = after.map((v, i) => v - before[i])
        out.push(`${f.getAttribute('data-key').slice(0, 9)}: others move by up to ${Math.round(Math.max(...d.map(Math.abs)))}, page ${document.documentElement.scrollHeight - h}, name now "${f.querySelector('.title')?.innerText.replace(/\s+/g, ' ').slice(0, 90)}"`)
      }
      return out
    }, long)
    console.log(`${name} ${scheme} shortened names under the keyboard: ${jump.join(' | ')}`)
    await c.close()
  }
}
await b.close()
