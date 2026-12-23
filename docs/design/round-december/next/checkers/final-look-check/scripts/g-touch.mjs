// Search on a phone; what a finger sees; the colour of the phone's own bar;
// "Try again".
import { open, local, remote, phone, film, show, episode, manyFilms, manyShows, library, wait, sideways, shots, playwright } from './h.mjs'
const b = await open()
const movies = [film('Kestrel Down', { year: 1979, positionMs: 700000, durationMs: 5760000 }), ...manyFilms(60)], shows = [show('Kestrel Street'), ...manyShows(5)]
const P = (it, ms = 1500000) => ({ ...it, positionMs: ms })
const m = { movies, shows, home: { continue: [P(movies[3]), P(movies[9]), P(movies[14])], nextUp: [episode(shows[0], 1, 4, 'Fog, Then More Fog')] } }
{
  const c = await b.context({ viewport: { width: 390, height: 664 }, ...phone, base: remote, mock: m })
  const p = await c.newPage()
  await p.addInitScript(() => { window.heard = []; new MutationObserver((l) => { for (const x of l) for (const n of x.addedNodes) { const box = (n.nodeType === 1 ? n : n.parentElement)?.closest('[role=status],[role=alert],[aria-live]'); if (box && n.textContent.trim()) window.heard.push(`${box.getAttribute('role')}: ${n.textContent.trim()}`) } }).observe(document, { childList: true, subtree: true, characterData: true }) })
  await p.goto(remote); await library(p)
  await p.tap('#search'); await p.type('#search', 'kestrel', { delay: 40 }); await p.waitForSelector('.slip'); await wait(100)
  const r = await p.evaluate(() => Array.from(document.querySelectorAll('.slip'), (e) => { const q = e.getBoundingClientRect(); return `${Math.round(q.top)}-${Math.round(q.bottom)}` }))
  console.log(`search: keyboard on ${await p.evaluate(() => document.activeElement.id)}; results at ${r.slice(0, 4)} (411 px are free above the keyboard)`)
  await wait(1200); console.log('  heard:', JSON.stringify(await p.evaluate(() => window.heard)))
  await p.keyboard.press('Enter'); await wait(60); console.log(`  after Enter: keyboard on ${await p.evaluate(() => document.activeElement.id || document.activeElement.tagName)} (away = the phone's keyboard goes)`)
  await p.tap('#search'); await p.fill('#search', 'zzz'); await wait(1300); console.log('  heard then:', JSON.stringify((await p.evaluate(() => window.heard)).slice(-2)))
  await p.fill('#search', 'kestrel'); await wait(1300); await p.fill('#search', 'kestre'); await wait(1300); console.log('  the same answer twice:', JSON.stringify((await p.evaluate(() => window.heard)).slice(-2)))
  await p.fill('#search', ''); await wait(400)
  await c.close()
  const d = await b.context({ viewport: { width: 1440, height: 900 }, mock: m }); const q = await d.newPage(); await q.goto(local); await library(q)
  await q.click('#search'); await q.keyboard.type('kestrel'); await q.waitForSelector('.slip'); await q.keyboard.press('Enter'); await wait(50); console.log(`  PC with a mouse, Enter: keyboard stays on ${await q.evaluate(() => document.activeElement.id)}`); await d.close()
}
// F25: one long word
for (const [w, h] of [[320, 568], [375, 667], [390, 664], [844, 340], [1440, 900]]) {
  const word = 'Donaudampfschifffahrtsgesellschaft'.slice(0, 32), long = 'Donaudampfschifffahrtselektrizitätenhauptbetriebswerkbau'.slice(0, 50)
  const s = show('Kestrel Street'); const seasons = { [s.id]: [{ number: 1, title: 'Season 1', episodes: [episode(s, 1, 1, long), episode(s, 1, 2, 'Short'), episode(s, 1, 3, 'x'.repeat(120))] }] }
  const c = await b.context({ viewport: { width: w, height: h }, ...(w < 900 ? phone : {}), base: w < 900 ? remote : local, mock: { movies: [film(long.slice(0, 44)), film('W'.repeat(60)), ...movies], shows: [s, show('M'.repeat(50))], home: { continue: [P(film('W'.repeat(60)))], nextUp: [episode(s, 1, 1, long)] }, seasons } })
  const p = await c.newPage(); await p.goto(c.base); await library(p); const home = await sideways(p)
  const over = await p.evaluate(() => Array.from(document.querySelectorAll('.title, .own, .which, .facts, h1, h2, h3')).filter((e) => e.scrollWidth > e.clientWidth + 1 && e.clientWidth > 1 && getComputedStyle(e).display !== 'inline').map((e) => `${e.className || e.tagName} "${e.textContent.slice(0, 18)}" ${e.scrollWidth}>${e.clientWidth}`).slice(0, 4))
  await p.fill('#search', word); await wait(500); const none = await sideways(p); await p.screenshot({ path: `${shots}/word-none-${w}.png` })
  await p.fill('#search', 'wwww'); await wait(500); const res = await sideways(p)
  await p.goto(`${c.base}/show/${s.id}`); await p.waitForSelector('.show-page'); await wait(200); const sh = await sideways(p); await p.screenshot({ path: `${shots}/word-show-${w}.png` })
  console.log(`one long word, ${w}x${h}: sideways home ${home}, nothing found ${none}, results ${res}, show ${sh}; overflowing: ${over.join('; ') || 'nothing'}`)
  await c.close()
}
// F8: pressed
{
  const c = await b.context({ viewport: { width: 390, height: 844 }, ...phone, base: remote, mock: m })
  const p = await c.newPage(); await p.goto(remote); await library(p)
  const cdp = await c.newCDPSession(p)
  const press = async (name, sel) => {
    await p.evaluate((s) => document.querySelector(s).scrollIntoView({ block: 'center' }), sel); await wait(120)
    const box = await p.locator(sel).first().boundingBox(); const x = box.x + Math.min(box.width / 2, 180), y = box.y + box.height / 2
    const clip = { x: Math.max(0, box.x - 4), y: Math.max(0, box.y - 4), width: Math.min(390 - Math.max(0, box.x - 4), box.width + 8), height: box.height + 8 }
    const a = await p.screenshot({ clip })
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y }] }); await wait(250)
    const d = await p.screenshot({ clip, path: `${shots}/pressed-${name.replace(/\W+/g, '-')}.png` })
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchCancel', touchPoints: [] }); await wait(150)
    const active = await p.evaluate(async ([u, v]) => { const load = async (s) => { const i = new Image(); i.src = 'data:image/png;base64,' + s; await i.decode(); const k = document.createElement('canvas'); k.width = i.width; k.height = i.height; const g = k.getContext('2d'); g.drawImage(i, 0, 0); return g.getImageData(0, 0, k.width, k.height).data }; const A = await load(u), B = await load(v); let n = 0, sum = 0; for (let i = 0; i < A.length; i += 4) { const q = Math.abs(A[i] - B[i]) + Math.abs(A[i + 1] - B[i + 1]) + Math.abs(A[i + 2] - B[i + 2]); if (q > 12) n++; sum += q } return [Math.round((n * 400) / A.length), (sum / (A.length / 4) / 3).toFixed(1)] }, [a.toString('base64'), d.toString('base64')]).catch((e) => String(e).slice(0, 80))
    console.log(`  pressed "${name}": ${active[0]} % of it changes, by ${active[1]} of 255 on average ${active[0] < 5 ? '<<< NOTHING SEEN' : ''}`)
  }
  console.log('under a finger:')
  await press('Carry on', '.lead .film'); await press('a begun film', '.now li:nth-child(2) .film'); await press('Settings', '#open-settings'); await press('a cover', '.switch-bar ~ ul li:nth-child(4) .film'); await press('Shows', '.switch button:nth-child(2)'); await press('A to Z', '.letters-opener button')
  await press('Export support bundle', '.foot a.button')
  await p.fill('#search', 'kestrel'); await p.waitForSelector('.slip'); await press('a search result', '.slip')
  await p.goto(`${remote}/show/${shows[0].id}`); await p.waitForSelector('.show-page'); await wait(200)
  await press('Play Season 1 Episode 1', '[data-key="play-next"]'); await press('an episode', '[data-key^="episode:"]'); await press('Back', '.back, .show-page button')
  await c.close()
}
await b.close()
