import { open, remote, phone, film, show, episode, manyFilms, manyShows, library, wait, shots } from './h.mjs'
import { writeFileSync } from 'node:fs'
const b = await open()
const movies = manyFilms(60), shows = [show('Kestrel Street'), ...manyShows(5)]
const P = (it, ms = 1500000) => ({ ...it, positionMs: ms })
const m = { movies, shows, home: { continue: [P(movies[3]), P(movies[9]), P(movies[14])], nextUp: [episode(shows[0], 1, 4, 'Fog, Then More Fog')] } }
for (const dark of [false, true]) {
  const c = await b.context({ viewport: { width: 390, height: 844 }, ...phone, base: remote, mock: m, colorScheme: dark ? 'dark' : 'light', reducedMotion: 'reduce' })
  const p = await c.newPage(); await p.goto(remote); await library(p)
  console.log(dark ? 'EVENING' : 'DAY')
  const pics = []
  const cdp = await c.newCDPSession(p)
  const shot = async (clip) => Buffer.from((await cdp.send('Page.captureScreenshot', { format: 'png' })).data, 'base64')
  const press = async (name, sel) => {
    await p.evaluate((s) => document.querySelector(s).scrollIntoView({ block: 'center' }), sel); await wait(150)
    const box = await p.evaluate((s) => { const r = document.querySelector(s).getBoundingClientRect(); return { x: r.x, y: r.y, w: r.width, h: r.height } }, sel)
    const x = box.x + Math.min(box.w / 2, 60), y = box.y + box.h / 2
    const a = await shot()
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y }] }); await wait(300)
    const active = await p.evaluate((s) => document.querySelector(s).matches(':active'), sel)
    let d = await shot(), how = 'finger'
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchCancel', touchPoints: [] }); await wait(100)
    if (!active) { await p.mouse.move(x, y); await p.mouse.down(); await wait(200); how = 'mouse button, ' + (await p.evaluate((s) => document.querySelector(s).matches(':active'), sel)); d = await shot(); await p.mouse.move(2, 2); await p.mouse.up() }
    pics.push({ name, how, box, a, d })
  }
  await press('Carry on', '.lead .film'); await press('a begun film', '.now li:nth-child(2) .film'); await press('Settings', '#open-settings'); await press('a cover', '.switch-bar ~ ul li:nth-child(4) .film'); await press('Shows', '.switch button:nth-child(2)'); await press('A to Z', '.letters-opener button'); await press('Export support bundle', '.foot a.button')
  await p.fill('#search', 'kestrel'); await p.waitForSelector('.slip'); await press('a search result', '.slip')
  await p.goto(`${remote}/show/${shows[0].id}`); await p.waitForSelector('.show-page'); await wait(200)
  await press('Play', '[data-key="play-next"]'); await press('an episode', '[data-key^="episode:"]'); await press('Back', '.show-page button')
  await p.goto(`${remote}/watch/${movies[3].id}`); await p.waitForSelector('.watch'); await wait(400); await press('Back in the player', '.watch-bar button')
  pics.forEach((q, i) => { writeFileSync(`${shots}/pressed-${dark ? 'dark' : 'light'}-${i}-a.png`, q.a); writeFileSync(`${shots}/pressed-${dark ? 'dark' : 'light'}-${i}-b.png`, q.d) })
  writeFileSync(`${shots}/pressed-${dark ? 'dark' : 'light'}.json`, JSON.stringify(pics.map(({ name, how, box }) => ({ name, how, box }))))
  await c.close()
}
await b.close()
