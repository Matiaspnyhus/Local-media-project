// The first screen of a phone on its side, with an invented library: how many
// films are begun, how long the first one's name is, which phone, and with or
// without the strips beside the camera (env(safe-area-inset-*), set through
// the browser's own emulation).
import { open, remote, phone, film, show, episode, manyFilms, settle, shots } from './h.mjs'
const b = await open()
console.log('browser', b.browser.version())
const sh = [show('The Tide Office'), show('Northbound'), show('Allotment Wars', { overview: undefined })]
const begun = (first) => [
  first,
  episode(sh[1], 1, 2, 'Exact Change', { positionMs: 900000 }),
  film('Kestrel Down', { year: 1979, positionMs: 700000, durationMs: 5760000 }),
  film('The Last Ferry to Skarholm', { year: 2016, positionMs: 60000, durationMs: 6720000 }),
  film('Salt & Copper', { year: 2018, positionMs: 1200000, durationMs: 6300000 }),
  film('Moth Season', { year: 2017, positionMs: 1200000, durationMs: 5340000 }),
]
const firsts = {
  short: film('Tarn', { year: 2023, positionMs: 1200000, durationMs: 5220000 }),
  usual: film('Everyone at the Table Is Lying', { year: 2022, positionMs: 2869000, durationMs: 7174000 }),
  long: film("The Unlikely Correspondence of Margaret Thistlewood and the Clockmaker's Apprentice", { year: 2012, positionMs: 4783000, durationMs: 7500000 }),
  episode: episode(sh[0], 1, 4, 'Fog, Then More Fog', { positionMs: 900000 }),
}
const next = [episode(sh[0], 2, 1, 'Neap'), episode(sh[2], 1, 2)]
// name, width, height, strip at the sides, strip at the foot
const phones = [
  ['SE 1 Safari', 568, 280, 0, 0], ['SE 2/3, 8 Safari', 667, 325, 0, 0], ['8 Plus Safari', 736, 364, 0, 0], ['X/XS/11 Pro Safari', 812, 325, 44, 21], ['12/13 mini Safari', 812, 325, 50, 21],
  ['12/13/14 Safari', 844, 340, 47, 21], ['12/13/14 app', 844, 390, 47, 21], ['14/15 Pro Safari', 852, 343, 59, 21], ['14/15 Pro app', 852, 393, 59, 21], ['16/17 Pro Safari', 874, 352, 62, 20], ['16/17 Pro app', 874, 402, 62, 20],
  ['XR/11 Safari', 896, 364, 48, 21], ['14 Plus Safari', 926, 378, 47, 21], ['15 Pro Max Safari', 932, 380, 59, 21], ['16 Pro Max Safari', 956, 390, 62, 20],
  ['Android 640', 640, 304, 0, 0], ['Android 740', 740, 304, 0, 0], ['Android 780', 780, 304, 0, 0], ['Android 800', 800, 304, 0, 0], ['Android 851', 851, 337, 0, 0], ['Android 915', 915, 356, 0, 0], ['Android 915 whole', 915, 412, 0, 0],
]
const only = process.argv[2]
const films = manyFilms(30)
const m = { movies: films, shows: sh, home: {} }
let bad = 0, all = 0
for (const [name, width, height, side, foot] of phones) {
  if (only && !name.includes(only)) continue
  const c = await b.context({ base: remote, viewport: { width, height }, ...phone, mock: m })
  const p = await c.newPage()
  const cdp = await c.newCDPSession(p)
  await cdp.send('Emulation.setSafeAreaInsetsOverride', { insets: { left: side, right: side, bottom: foot, top: 0 } }).catch((e) => console.log('no insets:', e.message))
  for (const kind of Object.keys(firsts))
    for (const n of [1, 2, 3, 4, 5, 6])
      for (const nn of [0, 2]) {
        m.home = { continue: begun(firsts[kind]).slice(0, n), nextUp: next.slice(0, nn) }
        await p.goto(remote)
        await p.waitForSelector('.go')
        await p.evaluate(() => document.fonts.ready)
        const r = await p.evaluate(() => {
          const box = (e) => e.getBoundingClientRect()
          const lead = document.querySelector('.lead')
          const go = box(lead.querySelector('.go'))
          const words = box(lead.querySelector('.lead-words')), cover = box(lead.querySelector('.cover'))
          // is a word of a name broken inside?
          const broken = []
          for (const t of document.querySelectorAll('.now .title, .now .own')) {
            const w = document.createTreeWalker(t, NodeFilter.SHOW_TEXT)
            for (let node = w.nextNode(); node; node = w.nextNode()) {
              if (node.parentElement.closest('.rest, .visually-hidden')) continue
              for (const hit of node.data.matchAll(/[\p{L}\p{N}']+/gu)) {
                const range = document.createRange()
                range.setStart(node, hit.index); range.setEnd(node, hit.index + hit[0].length)
                const tops = new Set(Array.from(range.getClientRects(), (q) => Math.round(q.top)))
                if (tops.size > 1) broken.push(hit[0])
              }
            }
          }
          const cut = Array.from(document.querySelectorAll('.now .facts')).filter((e) => e.scrollWidth > e.clientWidth + 1).map((e) => `${e.textContent.replace(/\u00a0/g, ' ')} (${e.scrollWidth - e.clientWidth} px)`)
          const boards = Array.from(document.querySelectorAll('.now section:first-child .caption'), (e) => Math.round(box(e).top))
          return { go: Math.round(go.bottom), above: words.bottom <= cover.top + 1, broken, cut, boards, side: document.documentElement.scrollWidth - document.documentElement.clientWidth, side2: go.left }
        })
        all++
        const step = r.boards.length > 1 && Math.abs(r.boards[0] - r.boards[1]) > 2 ? `lead's board ${r.boards[0] - r.boards[1]} px lower` : ''
        const wrong = [r.go > height && `CARRY ON ends ${r.go} of ${height}`, r.above && 'words above the cover', r.broken.length && `broken: ${r.broken}`, r.cut.length && `cut off: ${r.cut.join('; ')}`, step, r.side > 0 && `sideways ${r.side}`].filter(Boolean)
        if (wrong.length) { bad++; console.log(`${name} ${width}x${height} (${side}) first=${kind} begun=${n} next=${nn}: ${wrong.join(' | ')}`) }
      }
  await c.close()
}
console.log(`${bad} of ${all} cases have something wrong`)
await b.close()
