import { open, local, remote, phone, film, show, episode, manyFilms, manyShows, library, wait, sideways, shots, PORT } from './h.mjs'
const b = await open()
const movies = manyFilms(1000), shows = manyShows(75)
const P = (it, ms = 1500000) => ({ ...it, positionMs: ms })
const base = { movies, shows, home: { continue: [P(movies[3])], nextUp: [] } }
// F9
for (const scheme of ['light', 'dark']) {
  const c = await b.context({ viewport: { width: 390, height: 844 }, ...phone, base: remote, mock: base, colorScheme: scheme }); const p = await c.newPage(); await p.goto(remote); await library(p)
  const tags = () => p.evaluate(() => Array.from(document.querySelectorAll('meta[name=theme-color]')).map((t) => `${t.content}${matchMedia(t.media).matches ? '*' : ''}`).join(' ') + ' wall ' + getComputedStyle(document.body).backgroundColor)
  const a = await tags(); await p.evaluate(() => document.querySelector('[data-key^="continue:"]').click()); await p.waitForSelector('.watch'); await wait(200); const w = await tags(); await p.goBack(); await library(p); const z = await tags()
  console.log(`F9 ${scheme}: shelf ${a} | film ${w} | back ${z}`)
  await p.goto(`${remote}/watch/${movies[3].id}`); await p.waitForSelector('.watch'); await wait(200); console.log(`     film page opened directly: ${await tags()}`)
  await c.close()
}
// F10, F26
{
  const c = await b.context({ viewport: { width: 390, height: 844 }, ...phone, base: remote, mock: base }); const p = await c.newPage()
  let asked = 0, mode = 'down'
  await c.route((u) => u.pathname === '/api/state', async (r) => { asked++; if (mode === 'down') return r.abort('connectionrefused'); if (mode === 'slow') { await wait(2500); return r.abort('timedout') } if (mode === '500') return r.fulfill({ status: 500, json: { error: 'The library file could not be opened.' } }); return r.continue() })
  await p.addInitScript(() => { window.heard = []; new MutationObserver((l) => { for (const x of l) for (const n of x.addedNodes) { const box = (n.nodeType === 1 ? n : n.parentElement)?.closest('[role=alert]'); if (box && n.textContent.trim()) window.heard.push(n.textContent.trim().slice(0, 40)) } }).observe(document, { childList: true, subtree: true }) })
  await p.goto(remote); await p.waitForSelector('.primary'); await wait(200)
  console.log(`F10 opened: asked ${asked} times, heard ${JSON.stringify(await p.evaluate(() => window.heard))}`)
  for (const how of ['press', 'press twice', 'slow']) {
    const n = asked; if (how === 'slow') mode = 'slow'
    await p.evaluate(() => { document.querySelector('.primary').focus(); window.heard = [] }); await p.tap('.primary'); if (how === 'press twice') { await wait(100); await p.tap('.primary') }
    const says = []; for (let i = 0; i < (how === 'slow' ? 34 : 9); i++) { says.push(await p.textContent('.primary')); await wait(100) }
    await wait(500)
    console.log(`  ${how}: asked ${asked - n} time(s); button says ${[...new Set(says)].join(' -> ')} (Trying… for about ${says.filter((s) => s === 'Trying…').length / 10} s); heard anew ${JSON.stringify(await p.evaluate(() => window.heard))}; keyboard on ${await p.evaluate(() => document.activeElement.textContent.slice(0, 12))}`)
  }
  mode = '500'; await p.tap('.primary'); await wait(1000); console.log(`  PC in trouble: "${await p.textContent('h1')}" / "${await p.textContent('.say')}"`)
  mode = 'up'; await p.tap('.primary'); await library(p); console.log(`  PC back: library shown, keyboard on ${await p.evaluate(() => document.activeElement.tagName)}`)
  await c.close()
}
// F20
const lum = (c) => { const v = c.match(/[\d.]+/g).slice(0, 3).map((x) => { x /= 255; return x <= .03928 ? x / 12.92 : ((x + .055) / 1.055) ** 2.4 }); return .2126 * v[0] + .7152 * v[1] + .0722 * v[2] }
const ratio = (a, d) => { const [x, y] = [lum(a), lum(d)].sort((m, n) => n - m); return ((x + .05) / (y + .05)).toFixed(2) }
for (const scheme of ['light', 'dark']) for (const w of [390, 760, 1100, 1440]) {
  const c = await b.context({ viewport: { width: w, height: 900 }, mock: base, colorScheme: scheme }); const p = await c.newPage(); await p.goto(local); await library(p)
  const col = (sel) => p.evaluate((s) => { const e = document.querySelector(s); const st = getComputedStyle(e); let q = e, bg = st.backgroundColor; while (/rgba\(.*, 0\)|transparent/.test(bg) && q.parentElement) { q = q.parentElement; bg = getComputedStyle(q).backgroundColor } return [st.color, bg] }, sel)
  const out = []
  for (const sel of ['.letters-opener button', '.plates [aria-current]', '.plates button:nth-child(5)', '.plates li:nth-child(5) button']) {
    if (!(await p.$(sel)) || !(await p.locator(sel).first().isVisible())) continue
    const still = await col(sel); await p.hover(sel); await wait(250); const over = await col(sel); await p.mouse.down(); await wait(200); const down = await col(sel); await p.mouse.move(3, 3); await p.mouse.up(); await wait(100)
    out.push(`${sel} ${ratio(...still)} / mouse ${ratio(...over)} / pressed ${ratio(...down)}`)
  }
  const opener = await p.$('.letters-opener button')
  if (opener && (await opener.isVisible())) { await opener.click(); await p.waitForSelector('.sheet'); for (const sel of ['.sheet [aria-current]', '.sheet li:nth-child(6) button', '.sheet li:nth-child(9) button']) if (await p.$(sel)) { const still = await col(sel); await p.hover(sel); await wait(200); out.push(`${sel} ${ratio(...still)} / mouse ${ratio(...(await col(sel)))}`) } }
  console.log(`F20 ${scheme} ${w}: ${out.join('; ')}`)
  await c.close()
}
// F14, F15
for (const scheme of ['light', 'dark']) for (const [name, mk] of Object.entries({ 'nothing begun': { movies, shows, home: {} }, 'one film': { movies: movies.slice(0, 1), shows: [], home: {} }, empty: { movies: [], shows: [], home: {} } })) for (const [w, h] of [[1440, 900], [390, 844]]) {
  const c = await b.context({ viewport: { width: w, height: h }, ...(w < 700 ? phone : {}), base: w < 700 ? remote : local, mock: mk, colorScheme: scheme }); const p = await c.newPage(); await p.goto(c.base); await p.waitForSelector('.foot'); await wait(400)
  const foot = await p.evaluate(() => { const f = document.querySelector('.foot').getBoundingClientRect(); return [Math.round(f.top + scrollY), Math.round(f.bottom + scrollY), document.documentElement.scrollHeight] })
  await p.screenshot({ path: `${shots}/plain-${name.replace(' ', '-')}-${w}-${scheme}.png` })
  let none = ''
  if (name === 'one film') { await p.fill('#search', 'zzz'); await p.waitForSelector('.bare'); await wait(300); none = ', nothing found: ' + (await p.evaluate(() => { const f = document.querySelector('.foot').getBoundingClientRect(); return [Math.round(f.top + scrollY), Math.round(f.bottom + scrollY), document.documentElement.scrollHeight] })) }
  console.log(`F15 ${scheme} ${name} ${w}x${h}: foot from ${foot[0]} to ${foot[1]}, page ${foot[2]}${none}`)
  await c.close()
}
await b.close()
