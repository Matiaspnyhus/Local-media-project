// The colour that a cover throws on the wall of a show's page: dark, grey,
// pale and strongly coloured posters, and drawn covers of each tone.
import { open, local, remote, phone, show, manyShows, wait, shots } from './h.mjs'
import { deflateSync } from 'node:zlib'
import { writeFileSync } from 'node:fs'
const crcTable = Array.from({ length: 256 }, (_, n) => { let c = n; for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1; return c >>> 0 })
const crc = (buf) => { let c = 0xffffffff; for (const x of buf) c = crcTable[(c ^ x) & 255] ^ (c >>> 8); return (c ^ 0xffffffff) >>> 0 }
const chunk = (type, data) => { const len = Buffer.alloc(4); len.writeUInt32BE(data.length); const body = Buffer.concat([Buffer.from(type), data]); const k = Buffer.alloc(4); k.writeUInt32BE(crc(body)); return Buffer.concat([len, body, k]) }
// a poster of two colours, the upper and the lower half, softly joined
function png(top, low) {
  const w = 60, h = 90, raw = Buffer.alloc((w * 3 + 1) * h)
  for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) { const k = Math.min(1, Math.max(0, (y - 30) / 30)); for (let i = 0; i < 3; i++) raw[y * (w * 3 + 1) + 1 + x * 3 + i] = Math.round(top[i] * (1 - k) + low[i] * k) }
  const head = Buffer.alloc(13); head.writeUInt32BE(w, 0); head.writeUInt32BE(h, 4); head[8] = 8; head[9] = 2
  return Buffer.concat([Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]), chunk('IHDR', head), chunk('IDAT', deflateSync(raw)), chunk('IEND', Buffer.alloc(0))])
}
const posters = { black: [[12, 12, 14], [22, 22, 26]], 'black and orange': [[14, 14, 18], [170, 80, 20]], navy: [[14, 22, 48], [28, 40, 74]], 'dark green': [[16, 38, 28], [28, 58, 42]], 'dark red': [[60, 12, 16], [90, 24, 24]], plum: [[42, 28, 56], [60, 40, 80]], grey: [[90, 90, 92], [120, 120, 122]], white: [[240, 240, 238], [250, 250, 250]], sand: [[210, 180, 130], [180, 140, 90]], red: [[200, 30, 30], [230, 60, 40]] }
const b = await open()
const shows = [...Object.keys(posters).map((k) => show('Poster ' + k, { poster: true })), ...manyShows(75)]
const out = []
for (const scheme of ['light', 'dark'])
  for (const [size, o] of Object.entries({ pc: { viewport: { width: 1440, height: 900 }, base: local }, phone: { viewport: { width: 390, height: 844 }, ...phone, deviceScaleFactor: 1, base: remote } })) {
    const c = await b.context({ ...o, mock: { movies: [], shows, home: {} }, colorScheme: scheme })
    await c.route((u) => /poster$/.test(u.pathname), (r) => { const id = new URL(r.request().url()).pathname.split('/')[3]; const s = shows.find((x) => x.id === id); return r.fulfill({ contentType: 'image/png', body: png(...posters[s.title.slice(7)]) }) })
    const p = await c.newPage()
    const tones = new Map()
    for (const s of shows) {
      if (!s.poster && tones.size >= 12) break
      await p.goto(`${c.base}/show/${s.id}`)
      await p.waitForSelector('.show-page')
      await wait(s.poster ? 250 : 60)
      const tone = await p.evaluate(() => getComputedStyle(document.querySelector('.show-cover > .cover')).backgroundColor)
      if (!s.poster) { if (tones.has(tone)) continue; tones.set(tone, s.title); await wait(120) }
      const at = await p.evaluate(() => { const r = document.querySelector('.show-cover > .cover').getBoundingClientRect(); return [r.left, r.top, r.right, r.bottom] })
      const file = `${shots}/wash-${size}-${scheme}-${(s.poster ? s.title.slice(7) : 'drawn' + tones.size).replaceAll(' ', '-')}.png`
      await p.screenshot({ path: file })
      out.push({ size, scheme, name: s.poster ? s.title : 'drawn ' + tone, at, file })
    }
    await c.close()
  }
writeFileSync(`${shots}/wash.json`, JSON.stringify(out))
await b.close()
