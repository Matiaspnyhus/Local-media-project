// Awkward names: how large they are written below the board and on a drawn
// cover, whether a word is broken where nobody would break it, and whether a
// drawn title leaves its half of the sheet.
import { open, local, remote, phone, film, show, episode, manyFilms, library, wait, shots, sideways } from './h.mjs'
const TV = 'Mozilla/5.0 (SMART-TV; Linux; Tizen 7.0) AppleWebKit/537.36 (KHTML, like Gecko) Version/7.0 Chrome/94.0.4606.31 TV Safari/537.36'
const names = [
  'Christmas2019AtGrandmasHouse', 'LenaThirdBirthdayParty2019', 'VID20190713153022', 'Counterrevolutionaries', 'Donaudampfschifffahrtsgesellschaftskapitän',
  'となりの台所の幽霊', 'Straße der verlorenen Donaudampfschifffahrtsgesellschaftskapitäne', 'IMG_20230814_193045', 'GOPR0042-GX010042', 'Rock_n_Roll.Summer.2004.part2',
  'Tilly & the Well-Tempered, Semi-Detached, Slightly-Haunted House on Tallow Street (Extended Edition)', 'Kestrel Down', 'M', 'É', '2012', '…', 'x'.repeat(120), 'W'.repeat(18), 'iiiiiiiiiiiiiiiiiiiiiiiiiiiiiiiiiiiiii',
  "The Unlikely Correspondence of Margaret Thistlewood and the Clockmaker's Apprentice", 'Приключения неуловимого смотрителя маяка', 'רחוב השעונים', 'الشارع الطويل', '🎂🎂🎂 Birthday', 'Zürichsee', 'A  double   space', 'Well-Tempered-Semi-Detached-Slightly-Haunted', '10-Year-Old Misunderstandings', 'Everyone at the Table Is Lying',
]
const b = await open()
const movies = names.map((n, i) => film(n, { year: i % 4 ? 1950 + i : undefined }))
const shows = names.map((n, i) => show(n, { year: i % 5 ? 1960 + i : undefined }))
const P = (it, ms = 1500000) => ({ ...it, positionMs: ms })
const sizes = { pc: { viewport: { width: 1440, height: 900 }, base: local }, phone: { viewport: { width: 390, height: 844 }, ...phone, base: remote }, small: { viewport: { width: 320, height: 568 }, ...phone, base: remote }, tv: { viewport: { width: 1920, height: 1080 }, userAgent: TV, base: local } }
const only = process.argv[2]
for (const [size, o] of Object.entries(sizes)) {
  if (only && only !== size) continue
  const c = await b.context({ ...o, mock: { movies, shows, home: { continue: [P(movies[4]), P(movies[0]), P(movies[10])], nextUp: [episode(shows[4], 1, 2, names[0])] } } })
  const p = await c.newPage()
  p.on('pageerror', (e) => console.log('SCRIPT ERROR', e.message))
  await p.goto(c.base)
  await library(p)
  await p.evaluate(async () => { for (let y = 0; y < document.documentElement.scrollHeight; y += 500) { window.scrollTo(0, y); await new Promise((r) => setTimeout(r, 40)) } })
  await wait(300)
  const list = await p.evaluate(() => {
    const out = []
    for (const e of document.querySelectorAll('.switch-bar ~ ul .film')) {
      const t = e.querySelector('.title'), cover = e.querySelector('.cover')
      const texts = Array.from(cover.querySelectorAll('.drawn-title, .drawn-title tspan')).filter((x) => x.getBBox)
      const main = cover.querySelector('.drawn-title')
      const k = cover.getBoundingClientRect().width / 200
      const box = main && main.getBBox()
      const kind = cover.querySelector('.drawn-kind')
      const kb = kind && kind.getBBox()
      // a word broken inside, although there is no seam there
      const broken = []
      const w = document.createTreeWalker(t, NodeFilter.SHOW_TEXT)
      let lines = new Set()
      for (let n = w.nextNode(); n; n = w.nextNode()) {
        if (n.parentElement.closest('.rest')) continue
        for (let i = 0; i < n.data.length; i++) {
          const r = document.createRange()
          r.setStart(n, i)
          r.setEnd(n, i + 1)
          const q = r.getBoundingClientRect()
          if (q.width) lines.add(Math.round(q.top))
        }
      }
      out.push({
        name: (e.querySelector('.title').textContent || '').slice(0, 24), px: +parseFloat(getComputedStyle(t).fontSize).toFixed(1), lines: lines.size, over: t.scrollWidth > t.clientWidth + 1,
        drawn: main ? +(parseFloat(getComputedStyle(main).fontSize) * k).toFixed(1) : null, tspans: cover.querySelectorAll('.drawn-title tspan').length,
        box: box && [box.x, box.y, box.x + box.width, box.y + box.height].map((v) => Math.round(v)), kind: kind && kind.textContent, kindPx: kind && +(parseFloat(getComputedStyle(kind).fontSize) * k).toFixed(1), kb: kb && [kb.x, kb.x + kb.width].map((v) => Math.round(v)),
      })
    }
    return out
  })
  console.log(`== ${size}, sideways ${await sideways(p)}`)
  for (const r of list) {
    const wrong = [r.px < 11 && 'SMALL', r.over && 'OVERFLOWS', r.box && (r.box[2] > 193 || r.box[0] < 5) && 'TITLE LEAVES THE SHEET', r.box && r.box[3] > 300 && 'TITLE BELOW THE SHEET', r.drawn && r.drawn < 7.5 && 'DRAWN SMALL', r.kb && r.kb[1] > 196 && 'KIND TOO WIDE'].filter(Boolean)
    console.log(`  ${String(r.name).padEnd(25)} below ${r.px} px, ${r.lines} lines; drawn ${r.drawn} px at ${r.box}, "${r.kind}" ${r.kindPx} px ${wrong.join(', ')}`)
  }
  await p.evaluate(() => window.scrollTo(0, 0))
  await p.screenshot({ path: `${shots}/names-${size}.png`, fullPage: size !== 'small' })
  await c.close()
}
await b.close()
