// The film page with letters twice as large, with a real film of the test
// library, so that the picture really loads.
import { open, remote, wait, sideways, phone, settle, shots, rect } from './h.mjs'
const b = await open()
for (const [w, h, o] of [[390, 664, phone], [844, 340, phone], [1440, 900, {}], [320, 568, phone], [1366, 625, {}]]) {
  for (const f of [16, 24, 32]) {
    const c = await b.context({ viewport: { width: w, height: h }, ...o, base: remote, init: f === 16 ? undefined : `document.addEventListener('DOMContentLoaded', () => { const s = document.createElement('style'); s.textContent = 'html{font-size:${f}px !important}'; document.head.appendChild(s) })` })
    const p = await c.newPage()
    const list = await (await c.request.get(remote + '/api/movies')).json()
    const it = list.items.find((x) => /Unlikely/.test(x.title)) || list.items[0]
    await p.goto(remote + '/watch/' + it.id)
    await p.waitForSelector('.screen')
    await wait(1200)
    await settle(p)
    const s = await rect(p, '.screen'), b2 = await rect(p, '.watch-bar')
    console.log(`${w}x${h}, letters ${f}, "${it.title.slice(0, 30)}": bar ends ${b2 && b2.bottom}, picture ${s.y}-${s.bottom} (${s.w}x${s.h}) of ${h}: ${s.bottom <= h ? 'whole' : 'CUT ' + Math.round(s.bottom - h)}, sideways ${await sideways(p)}, page has ${await p.evaluate(() => Array.from(document.querySelector('main').children).map((e) => e.className || e.tagName).join(' / '))}`)
    if (f !== 16) await p.screenshot({ path: `${shots}/large-film-${w}x${h}-${f}.png` })
    await c.close()
  }
}
await b.close()
