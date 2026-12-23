// Draws cmd/localmedia/icon.ico, the picture Windows shows beside the clock,
// in the Start menu and on the installer, from the app's mark (the same film
// case, disc and board as web/public/icon.svg).
//
//   node packaging/draw-icon.mjs [out.ico] [folder for a look at each size]
//
// The small sizes are drawn on their own pixel grid instead of being shrunk:
// the icon beside the clock is 16 pixels wide on most PCs, where a shrunk
// drawing turns to mud. The program hands Windows the 32 pixel one, which is
// then halved, so that one is the 16 pixel drawing doubled, edge for edge.
import { writeFileSync, mkdirSync } from 'node:fs'
import { createRequire } from 'node:module'
import { execSync } from 'node:child_process'
import { join, dirname } from 'node:path'
import { fileURLToPath } from 'node:url'

const require = createRequire(import.meta.url)
let playwright
try {
  playwright = require('playwright')
} catch {
  playwright = require(join(execSync('npm root -g').toString().trim(), 'playwright'))
}
const here = dirname(fileURLToPath(import.meta.url))
const out = process.argv[2] || join(here, '..', 'cmd', 'localmedia', 'icon.ico')
const look = process.argv[3]

const night = '#234236', disc = '#d9a43b', box = '#f0a9b8', play = '#33101f', board = '#c98f4e'
const svg = (view, inner) => `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${view} ${view}">${inner}</svg>`
// Sixteen squares a side: every straight edge lies on a whole square.
const small = svg(16, `<rect width="16" height="16" rx="3" fill="${night}"/>
  <circle cx="10" cy="7.5" r="3.5" fill="${disc}"/><circle cx="10.5" cy="7.5" r="1" fill="${night}"/>
  <rect x="3" y="2" width="6" height="10" rx=".5" fill="${box}"/><path fill="${play}" d="M5 5v4.4l3-2.2z"/>
  <rect x="1" y="12" width="14" height="2" fill="${board}"/>`)
const middle = svg(24, `<rect width="24" height="24" rx="4.5" fill="${night}"/>
  <circle cx="15" cy="12" r="5.5" fill="${disc}"/><circle cx="15.5" cy="12" r="1.5" fill="${night}"/>
  <rect x="4" y="4" width="9" height="14" rx=".7" fill="${box}"/><path fill="${play}" d="M7 8v6l4.4-3z"/>
  <rect x="2" y="18" width="20" height="2" fill="${board}"/>`)
const large = svg(180, `<rect width="180" height="180" rx="34" fill="${night}"/>
  <circle cx="112" cy="94" r="38" fill="${disc}"/><circle cx="115" cy="94" r="9.5" fill="${night}"/>
  <rect x="35" y="34" width="64" height="98" rx="4" fill="${box}"/><path fill="${play}" d="M55 62v42l33-21z"/>
  <path fill="${board}" d="M20 132h140v13H20z"/>`)
const sizes = [[16, small], [20, middle], [24, middle], [32, small], [40, large], [48, large], [64, large], [128, large], [256, large]]

const browser = await playwright.chromium.launch()
const page = await browser.newPage()
const drawn = await page.evaluate(async (list) => {
  const done = []
  for (const [size, svg] of list) {
    const img = new Image(size, size)
    img.src = 'data:image/svg+xml,' + encodeURIComponent(svg)
    await img.decode()
    const c = document.createElement('canvas')
    c.width = c.height = size
    const g = c.getContext('2d')
    g.drawImage(img, 0, 0, size, size)
    done.push({ size, png: c.toDataURL('image/png').split(',')[1], pixels: Array.from(g.getImageData(0, 0, size, size).data) })
  }
  return done
}, sizes)
await browser.close()

// Windows reads the largest picture as a PNG and expects the smaller ones as
// plain pixels: rows from the bottom up, blue first, then one bit a pixel
// for programs that know no half-transparency.
const plain = ({ size, pixels }) => {
  const maskRow = Math.ceil(size / 32) * 4
  const b = Buffer.alloc(40 + size * size * 4 + maskRow * size)
  b.writeUInt32LE(40, 0)
  b.writeInt32LE(size, 4)
  b.writeInt32LE(size * 2, 8)
  b.writeUInt16LE(1, 12)
  b.writeUInt16LE(32, 14)
  b.writeUInt32LE(size * size * 4 + maskRow * size, 20)
  for (let y = 0; y < size; y++)
    for (let x = 0; x < size; x++) {
      const from = ((size - 1 - y) * size + x) * 4
      const to = 40 + (y * size + x) * 4
      b[to] = pixels[from + 2]
      b[to + 1] = pixels[from + 1]
      b[to + 2] = pixels[from]
      b[to + 3] = pixels[from + 3]
      if (pixels[from + 3] < 128) b[40 + size * size * 4 + y * maskRow + (x >> 3)] |= 0x80 >> (x & 7)
    }
  return b
}
const parts = drawn.map((d) => (d.size === 256 ? Buffer.from(d.png, 'base64') : plain(d)))
const head = Buffer.alloc(6 + 16 * parts.length)
head.writeUInt16LE(1, 2)
head.writeUInt16LE(parts.length, 4)
let at = head.length
parts.forEach((p, i) => {
  const e = 6 + 16 * i
  head[e] = head[e + 1] = drawn[i].size % 256
  head.writeUInt16LE(1, e + 4)
  head.writeUInt16LE(32, e + 6)
  head.writeUInt32LE(p.length, e + 8)
  head.writeUInt32LE(at, e + 12)
  at += p.length
})
writeFileSync(out, Buffer.concat([head, ...parts]))
if (look) {
  mkdirSync(look, { recursive: true })
  for (const d of drawn) writeFileSync(join(look, `${d.size}.png`), Buffer.from(d.png, 'base64'))
}
console.log(`${out}: ${drawn.map((d) => d.size).join(', ')} pixels, ${at} bytes`)
