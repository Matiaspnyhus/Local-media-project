// A made-up library of films and shows for e2e/look.mjs to photograph:
// invented names, pictures drawn here, and small video files that are as
// long as real films (a still picture, repeated without converting it
// again, so a film of two hours takes a second to make and a few megabytes).
//
// It is laid out the way a real library is: most films in a folder of their
// own with an .nfo file and a poster.jpg beside them, some with neither,
// one in an old format, and one that cannot be played.
import { spawn } from 'node:child_process'
import { createHash } from 'node:crypto'
import { existsSync, mkdirSync, mkdtempSync, readFileSync, renameSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

// art: which drawing, and its colours from the sky down to the foreground.
// type: how the title is set on the poster. No art means no poster.
// noPlot: no .nfo file either, so the name comes from the file alone.
export const films = [
  { title: 'The Last Ferry to Skarholm', year: 2016, mins: 112, art: ['sea', '#f3b27a', '#d9694f', '#7b3350', '#1d1f3a'], type: 'serif',
    plot: 'On the evening before the island is cut off for the winter, a ferry captain finds a passenger on board who is on no list, carrying a letter addressed to her.' },
  { title: 'Paper Harbour', year: 2021, mins: 98, art: ['umbrellas', '#f2e6d0', '#d8573c', '#2f6f73', '#e9b44c'], type: 'sans',
    plot: 'Two sisters inherit a failing stationery shop beside the docks and discover that their grandfather never threw away a single unsent letter.' },
  { title: 'Nine Winters', year: 2008, mins: 131, art: ['forest', '#dfe8ee', '#9fb7c6', '#4d6a7d', '#14222e'], type: 'thin',
    plot: 'A forester, a radio and a very long road. Told in nine chapters, one for each winter he said would be his last.' },
  { title: 'Tarn', year: 2023, mins: 87, art: ['hills', '#0f2e3d', '#1f5a66', '#4f9a8f', '#d7e3c1'], type: 'caps',
    plot: 'Something at the bottom of the lake is keeping time.' },
  { title: "The Unlikely Correspondence of Margaret Thistlewood and the Clockmaker's Apprentice", year: 2012, mins: 124, art: ['clock', '#23343f', '#b98b4e', '#efe0bd', '#7a3b2e'], type: 'serif',
    plot: 'A retired schoolteacher writes to complain about a clock. Forty-one letters later, neither she nor the apprentice who answers can remember who was in the wrong, and the clock has still not been mended.' },
  { title: 'Salt & Copper', year: 2018, mins: 105, art: ['road', '#f6d9a8', '#e08a4a', '#93412f', '#2a1a1f'], type: 'caps',
    plot: 'A mining town votes on whether to move eleven kilometres to the east. The man sent to count the votes used to live there.' },
  { title: 'A Small Orchestra for Large Rooms', year: 2014, mins: 94, art: ['circles', '#f4ead7', '#e4572e', '#17768a', '#f3a712'], type: 'sans',
    plot: 'Seven musicians, one van and a tour of town halls that were all booked by mistake.' },
  { title: 'Midnight Allotment', year: 2020, mins: 91, art: ['orchard', '#12203a', '#2b4a63', '#7fae7a', '#f2d479'], type: 'thin' },
  { title: 'Cartographers in the Rain', year: 2011, mins: 117, art: ['map', '#e9e2cf', '#7c8f6b', '#3a5a5e', '#b4513a'], type: 'serif',
    plot: 'Two rival map makers are sent to draw the same valley and refuse to agree on where the river is.' },
  { title: 'Velvet Static', year: 1987, mins: 101, art: ['static', '#1a1033', '#d43f8d', '#39c0c8', '#f7e04b'], type: 'caps',
    plot: 'A late-night radio host begins to receive calls from a station that closed down twenty years ago.' },
  { title: 'Slow Train, Blue Evening', year: 1994, mins: 108, art: ['train', '#1b2a52', '#36508a', '#8fb2d9', '#f3c677'], type: 'serif',
    plot: 'Strangers share a compartment for one night and agree never to say where they are really going.' },
  { title: 'Everyone at the Table Is Lying', year: 2022, mins: 119, art: ['table', '#6e1f28', '#f1e4d1', '#c98d3f', '#2b1416'], type: 'sans',
    plot: 'Eight guests, seven chairs. A dinner party where the only honest person is the one who was not invited.', main: true },
  { title: 'The Glass Orchard', year: 2024, mins: 138, art: ['orchard', '#f7e3da', '#e9a6a0', '#8c5a78', '#3b2c4a'], type: 'thin', hdr: true, endless: true,
    plot: 'In a greenhouse the size of a town, a gardener grows the last apple tree and a great many excuses.' },
  { title: 'Kestrel Down', year: 1979, mins: 96, old: true,
    plot: 'A pilot walks out of the hills three days after his own funeral.' },
  { title: 'Quarry Road', year: 2003, mins: 103, noPlot: true },
  { title: 'Moth Season', year: 2017, mins: 89, art: ['moth', '#262335', '#6b4e71', '#d8b08c', '#f4ecd8'], type: 'caps',
    plot: 'Every seventh summer the lights go out in the village, and nobody will tell the new doctor why.' },
  { title: 'Midsummer at the lake', mins: 14, noPlot: true, home: true },
  { title: "Grandad's boat", mins: 6, noPlot: true, home: true },
]

export const shows = [
  { title: 'The Tide Office', year: 2019, mins: 47, art: ['lighthouse', '#f0c9a0', '#cf7a5c', '#3d5a73', '#152434'], type: 'serif',
    plot: 'Four civil servants on a rock in the North Sea are paid to predict the tide. In the spring of 1962, for the first time, they get it wrong.',
    seasons: [
      ['High Water', 'The Man from the Ministry', 'A Correction', 'Fog, Then More Fog', 'The Spare Bed', 'Low Water'],
      ['Neap', 'What the Lamp Was For', 'An Inspection of the Stairs', 'Spring Tide'],
    ] },
  { title: 'Northbound', year: 2022, mins: 28, art: ['city', '#ffd9a0', '#ef7b5a', '#5b3b6d', '#1b1836'], type: 'caps',
    plot: 'A night bus, its driver, and whoever gets on.',
    seasons: [['Last Stop First', 'Exact Change', 'The Upper Deck', 'Replacement Service', 'Lost Property', 'Terminus']] },
  // Named by its files alone: no poster, no description, no episode titles.
  { title: 'Allotment Wars', mins: 23, seasons: [[null, null, null, null, null], [null, null, null]] },
]

const xml = (s) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;')

// The same numbers every time, so that two runs draw the same pictures.
function dice(seed) {
  let a = parseInt(createHash('sha1').update(seed).digest('hex').slice(0, 8), 16)
  return () => {
    a = (a + 0x6d2b79f5) | 0
    let t = Math.imul(a ^ (a >>> 15), 1 | a)
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

// draw returns an SVG of one of the drawings at any shape: upright for a
// poster, lying down for the film itself.
function draw([kind, a, b, c, d], seed, w, h) {
  const r = dice(seed)
  const m = Math.min(w, h)
  const out = []
  const put = (s) => out.push(s)
  const rect = (x, y, ww, hh, f, more = '') => put(`<rect x="${x}" y="${y}" width="${ww}" height="${hh}" fill="${f}" ${more}/>`)
  const disc = (x, y, rr, f, more = '') => put(`<circle cx="${x}" cy="${y}" r="${rr}" fill="${f}" ${more}/>`)
  const sky = (from, to) => {
    put(`<defs><linearGradient id="sky" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="${from}"/><stop offset="1" stop-color="${to}"/></linearGradient></defs>`)
    rect(0, 0, w, h, 'url(#sky)')
  }
  const ridge = (y, rough, f, more = '') => {
    let p = `M0 ${h} L0 ${y}`
    const n = 9
    let last = y
    for (let i = 1; i <= n; i++) {
      const next = y + (r() - 0.5) * rough
      const x = (w / n) * i
      p += ` C${x - w / n / 2} ${last} ${x - w / n / 2} ${next} ${x} ${next}`
      last = next
    }
    put(`<path d="${p} L${w} ${h}Z" fill="${f}" ${more}/>`)
  }
  switch (kind) {
    case 'hills':
      sky(a, b)
      disc(w * 0.68, h * 0.26, m * 0.13, d)
      ridge(h * 0.5, h * 0.2, c, 'opacity=".55"')
      ridge(h * 0.6, h * 0.16, c)
      ridge(h * 0.72, h * 0.14, b)
      ridge(h * 0.86, h * 0.1, a)
      break
    case 'sea':
      sky(a, b)
      disc(w * 0.5, h * 0.44, m * 0.2, '#ffe2b0')
      rect(0, h * 0.5, w, h * 0.5, c)
      for (let i = 0; i < 16; i++) {
        const ww = m * (0.36 - i * 0.012) * (0.6 + r() * 0.5)
        rect(w * 0.5 - ww / 2 + (r() - 0.5) * m * 0.05, h * (0.515 + i * 0.018), ww, h * 0.006, '#ffe2b0', 'opacity=".65" rx="2"')
      }
      put(`<g transform="translate(${w * 0.36} ${h * 0.5}) scale(${m / 500})" fill="${d}"><path d="M-70 0 L70 0 L54 24 L-56 24Z"/><rect x="-34" y="-22" width="66" height="22"/><rect x="-6" y="-44" width="14" height="24"/></g>`)
      ridge(h * 0.9, h * 0.05, d)
      break
    case 'forest':
      sky(a, b)
      for (let row = 0; row < 4; row++) {
        const y = h * (0.52 + row * 0.15)
        const size = h * (0.2 + row * 0.07)
        const f = [b, c, c, d][row]
        for (let x = -w * 0.05; x < w * 1.05; x += size * (0.22 + r() * 0.16)) {
          const t = size * (0.7 + r() * 0.5)
          put(`<path d="M${x} ${y - t} L${x + t * 0.17} ${y} L${x - t * 0.17} ${y}Z" fill="${f}" ${row === 1 ? 'opacity=".6"' : ''}/>`)
        }
        rect(0, y - 1, w, h, f, row === 1 ? 'opacity=".6"' : '')
      }
      break
    case 'road':
      sky(a, b)
      disc(w * 0.3, h * 0.3, m * 0.1, '#fff3d6')
      ridge(h * 0.52, h * 0.1, c)
      rect(0, h * 0.56, w, h * 0.44, d)
      put(`<path d="M${w * 0.49} ${h * 0.56} L${w * 0.51} ${h * 0.56} L${w * 0.5 + m * 0.42} ${h} L${w * 0.5 - m * 0.42} ${h}Z" fill="${c}"/>`)
      for (let i = 0; i < 6; i++) {
        const t = (i / 6) ** 2
        rect(w * 0.5 - m * 0.012 * t - 1, h * (0.58 + t * 0.42), m * 0.024 * t + 2, h * 0.07 * (t + 0.12), a)
      }
      break
    case 'city':
      sky(a, b)
      disc(w * 0.7, h * 0.36, m * 0.16, '#fff0cf', 'opacity=".9"')
      for (let row = 0; row < 3; row++)
        for (let x = 0; x < w; ) {
          const ww = m * (0.09 + r() * 0.12)
          const y = h * (0.42 + row * 0.13 + r() * 0.16)
          rect(x, y, ww + 1, h, [c, d, '#0f0d22'][row], row ? '' : 'opacity=".6"')
          if (row)
            for (let wy = y + m * 0.03; wy < h; wy += m * 0.045)
              for (let wx = x + m * 0.02; wx < x + ww - m * 0.02; wx += m * 0.035) if (r() > 0.68) rect(wx, wy, m * 0.013, m * 0.02, a, 'opacity=".85"')
          x += ww
        }
      break
    case 'lighthouse':
      sky(a, b)
      put(`<path d="M${w * 0.62} ${h * 0.335} L${-w * 0.1} ${h * 0.12} L${-w * 0.1} ${h * 0.42}Z" fill="#fff4d2" opacity=".45"/>`)
      rect(0, h * 0.72, w, h * 0.28, c)
      put(`<g transform="translate(${w * 0.62} ${h * 0.31}) scale(${h / 750})"><path d="M-22 40 L22 40 L38 330 L-38 330Z" fill="#f6ecdc"/><path d="M-27 100 L27 100 L31 160 L-31 160Z M-34 220 L34 220 L37 280 L-37 280Z" fill="#b5402f"/><rect x="-18" y="4" width="36" height="36" fill="#ffe59a"/><path d="M-26 4 L0 -26 L26 4Z" fill="${d}"/><rect x="-30" y="38" width="60" height="8" fill="${d}"/></g>`)
      put(`<path d="M${w * 0.62 - m * 0.34} ${h} C${w * 0.62 - m * 0.2} ${h * 0.7} ${w * 0.62 + m * 0.2} ${h * 0.7} ${w} ${h * 0.86} L${w} ${h}Z" fill="${d}"/>`)
      for (let i = 0; i < 14; i++) rect(r() * w * 0.6, h * (0.75 + r() * 0.22), m * (0.05 + r() * 0.12), 2, a, 'opacity=".5"')
      break
    case 'circles':
      rect(0, 0, w, h, a)
      for (let i = 0; i < 7; i++) {
        const x = w * (0.14 + r() * 0.72)
        const y = h * (0.12 + (i / 7) * 0.62)
        const rr = m * (0.1 + r() * 0.13)
        disc(x, y, rr, [b, c, d][i % 3], 'opacity=".92"')
        disc(x, y, rr * 0.55, a)
        disc(x, y, rr * 0.22, [c, d, b][i % 3])
      }
      break
    case 'umbrellas': {
      rect(0, 0, w, h, a)
      const s = m / 4
      for (let y = 0, row = 0; y < h * 0.74; y += s * 0.86, row++)
        for (let x = (row % 2) * s * 0.5 - s * 0.5; x < w + s; x += s) {
          const f = [b, c, d][Math.floor(r() * 3)]
          put(`<path d="M${x} ${y + s * 0.6} a${s * 0.44} ${s * 0.44} 0 0 1 ${s * 0.88} 0Z" fill="${f}"/><rect x="${x + s * 0.43}" y="${y + s * 0.6}" width="2" height="${s * 0.22}" fill="#4a3a35"/>`)
        }
      break
    }
    case 'clock':
      sky(a, '#141d24')
      for (const [x, y, rr] of [[0.5, 0.36, 0.33], [0.18, 0.74, 0.15], [0.84, 0.68, 0.19]]) {
        disc(w * x, h * y, m * rr, b)
        disc(w * x, h * y, m * rr * 0.88, c)
        for (let i = 0; i < 12; i++)
          put(`<rect x="${w * x - 2}" y="${h * y - m * rr * 0.82}" width="4" height="${m * rr * 0.13}" fill="${a}" transform="rotate(${i * 30} ${w * x} ${h * y})"/>`)
        const [p, q] = [r() * 360, r() * 360]
        put(`<g stroke-linecap="round" stroke="${d}" stroke-width="${m * rr * 0.05}"><path d="M${w * x} ${h * y} v${-m * rr * 0.66}" transform="rotate(${p} ${w * x} ${h * y})"/><path d="M${w * x} ${h * y} v${-m * rr * 0.42}" transform="rotate(${q} ${w * x} ${h * y})"/></g>`)
      }
      break
    case 'orchard': {
      sky(a, b)
      disc(w * 0.76, h * 0.17, m * 0.08, d, 'opacity=".9"')
      const rows = 4
      for (let row = 0; row < rows; row++) {
        const y = h * (0.42 + row * 0.15)
        const s = m * (0.09 + row * 0.035)
        ridge(y, h * 0.02, [c, c, d, a][row], `opacity="${0.35 + row * 0.2}"`)
        for (let x = s * (row % 2 ? 0.4 : 1); x < w; x += s * 2) {
          rect(x - s * 0.06, y - s * 0.6, s * 0.12, s * 0.8, a)
          disc(x, y - s * 0.9, s * 0.62, row % 2 ? c : d)
          for (let i = 0; i < 4; i++) disc(x + (r() - 0.5) * s * 0.8, y - s * (0.6 + r() * 0.6), s * 0.07, row % 2 ? d : b)
        }
      }
      break
    }
    case 'map':
      rect(0, 0, w, h, a)
      for (const [x, y, n] of [[0.32, 0.3, 11], [0.8, 0.62, 9]])
        for (let i = n; i > 0; i--)
          put(`<ellipse cx="${w * x + i * 4}" cy="${h * y - i * 3}" rx="${m * 0.055 * i}" ry="${m * 0.042 * i}" transform="rotate(${-20 + i * 3} ${w * x} ${h * y})" fill="${i % 3 ? 'none' : b}" fill-opacity=".18" stroke="${b}" stroke-width="${i % 4 ? 1.5 : 3}"/>`)
      put(`<path d="M${w * 0.1} 0 C${w * 0.7} ${h * 0.25} ${w * 0.1} ${h * 0.55} ${w * 0.55} ${h * 0.7} S${w * 0.7} ${h} ${w * 0.8} ${h}" fill="none" stroke="${c}" stroke-width="${m * 0.035}" stroke-linecap="round"/>`)
      put(`<path d="M${w * 0.12} ${h * 0.6} L${w * 0.4} ${h * 0.45} L${w * 0.62} ${h * 0.5} L${w * 0.86} ${h * 0.22}" fill="none" stroke="${d}" stroke-width="5" stroke-dasharray="14 12"/>`)
      disc(w * 0.86, h * 0.22, m * 0.022, d)
      break
    case 'static':
      rect(0, 0, w, h, a)
      for (let y = h * 0.08; y < h * 0.72; y += h * 0.017) {
        const mid = 1 - Math.abs(y / h - 0.4) * 2.4
        const ww = w * Math.max(0.05, mid) * (0.35 + r() * 0.6)
        rect(w * 0.5 - ww / 2 + (r() - 0.5) * w * 0.12, y, ww, h * 0.009, [b, c, d, b, c][Math.floor(r() * 5)])
      }
      break
    case 'train':
      sky(a, b)
      for (let i = 0; i < 40; i++) disc(r() * w, r() * h * 0.45, 1.6, '#fff', 'opacity=".7"')
      ridge(h * 0.5, h * 0.12, b)
      rect(0, h * 0.58, w, h * 0.2, '#0f1836')
      for (let x = m * 0.05; x < w; x += m * 0.2) rect(x, h * 0.615, m * 0.14, h * 0.07, d, 'rx="6"')
      rect(0, h * 0.72, w, 5, c)
      rect(0, h * 0.78, w, h * 0.22, '#0a1026')
      break
    case 'table': {
      rect(0, 0, w, h, a)
      const [x, y, rr] = [w * 0.5, h * 0.42, m * 0.36]
      for (let i = 0; i < 7; i++) {
        const t = (i / 8) * Math.PI * 2 - 1.2
        disc(x + Math.cos(t) * rr * 1.14, y + Math.sin(t) * rr * 1.14, m * 0.055, d)
      }
      disc(x, y, rr, b)
      for (let i = 0; i < 8; i++) {
        const t = (i / 8) * Math.PI * 2 - 1.2
        const [px, py] = [x + Math.cos(t) * rr * 0.72, y + Math.sin(t) * rr * 0.72]
        disc(px, py, rr * 0.17, '#fff')
        disc(px, py, rr * 0.11, i === 7 ? a : c, 'opacity=".85"')
      }
      disc(x, y, rr * 0.2, c)
      disc(x, y, rr * 0.08, d)
      break
    }
    case 'moth':
      sky(a, b)
      disc(w * 0.5, h * 0.36, m * 0.36, d, 'opacity=".14"')
      disc(w * 0.5, h * 0.36, m * 0.26, d, 'opacity=".2"')
      put(`<g transform="translate(${w * 0.5} ${h * 0.38}) scale(${m / 500})">${[1, -1].map((s) => `<g transform="scale(${s} 1)"><path d="M6 -20 C60 -120 170 -130 190 -90 C190 -20 90 30 6 20Z" fill="${c}"/><path d="M6 10 C70 20 130 60 110 120 C70 140 20 90 6 40Z" fill="${b}"/><circle cx="125" cy="-68" r="20" fill="${a}"/><circle cx="125" cy="-68" r="9" fill="${d}"/><path d="M4 -46 C20 -90 40 -100 52 -104" stroke="${d}" stroke-width="4" fill="none"/></g>`).join('')}<ellipse cx="0" cy="10" rx="13" ry="60" fill="${d}"/></g>`)
      for (let i = 0; i < 30; i++) disc(r() * w, r() * h, 1 + r() * 2.5, d, 'opacity=".5"')
      break
  }
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}" style="display:block">${out.join('')}<filter id="grain"><feTurbulence type="fractalNoise" baseFrequency=".9" numOctaves="2"/><feColorMatrix values="0 0 0 0 .5 0 0 0 0 .5 0 0 0 0 .5 0 0 0 .22 0"/></filter><rect width="${w}" height="${h}" filter="url(#grain)"/></svg>`
}

function posterPage(it) {
  const light = ['umbrellas', 'circles', 'map'].includes(it.art[0])
  const faces = {
    serif: `font-family:Georgia,'Liberation Serif',serif;font-weight:700;line-height:1.08`,
    sans: `font-family:Inter,'Segoe UI',Arial,sans-serif;font-weight:800;letter-spacing:-.02em;line-height:1.02`,
    thin: `font-family:Inter,'Segoe UI',Arial,sans-serif;font-weight:300;line-height:1.1`,
    caps: `font-family:Inter,'Segoe UI',Arial,sans-serif;font-weight:700;letter-spacing:.14em;text-transform:uppercase;line-height:1.15`,
  }
  const size = it.title.length > 60 ? 34 : it.title.length > 22 || /\w{9}/.test(it.title) ? 46 : it.title.length > 8 ? 60 : 92
  const shade = light ? it.art[1] : it.art[0] === 'forest' ? it.art[4] : '#0b0c14'
  return `<body style="margin:0;width:500px;height:750px;position:relative;overflow:hidden">${draw(it.art, it.title, 500, 750)}
    <div style="position:absolute;left:0;right:0;bottom:0;height:330px;background:linear-gradient(transparent,${shade} 72%);opacity:.92"></div>
    <div style="position:absolute;left:36px;right:36px;bottom:34px;color:${light ? '#22262b' : '#fbf6ea'}">
      <div style="${faces[it.type]};font-size:${size}px">${xml(it.title)}</div>
      <div style="margin-top:16px;width:54px;height:3px;background:currentColor;opacity:.7"></div></div></body>`
}

const run = (cmd, args) => new Promise((done, fail) => {
  const p = spawn(cmd, args, { stdio: ['ignore', 'ignore', 'pipe'] })
  let err = ''
  p.stderr.on('data', (d) => (err += d))
  p.on('error', fail)
  p.on('close', (code) => (code === 0 ? done() : fail(new Error(`${cmd} failed:\n${err.slice(-1500)}`))))
})

// makeLibrary returns the folder with the library in it, a folder "films"
// (the library) beside "work" (what it was made from). It is made once and
// used again by later runs: `parent` holds one for each version of this
// file. Nothing is ever deleted here.
export async function makeLibrary(browser, parent, ffmpeg) {
  const stamp = createHash('sha1').update(readFileSync(fileURLToPath(import.meta.url))).digest('hex').slice(0, 10)
  const done = join(parent, 'library-' + stamp)
  if (existsSync(done)) return join(done, 'films')
  mkdirSync(parent, { recursive: true })
  const dir = mkdtempSync(join(parent, 'making-'))
  const work = join(dir, 'work')
  mkdirSync(work)

  const page = await browser.newPage({ viewport: { width: 1280, height: 720 } })
  let turn = Promise.resolve() // one page draws everything, one picture after the other
  const photo = (...what) => (turn = turn.then(() => take(...what)))
  const take = async (html, w, h, path) => {
    await page.setViewportSize({ width: w, height: h })
    await page.setContent(html)
    await page.screenshot(path.endsWith('.jpg') ? { path, type: 'jpeg', quality: 88 } : { path })
  }
  const inFolder = (...p) => {
    const f = join(dir, 'films', ...p)
    mkdirSync(dirname(f), { recursive: true })
    return f
  }

  // Twenty seconds of a still picture and of quiet, repeated to four
  // minutes. The sound has few samples a second, because the number of
  // pieces it comes in is what takes the time. (Repeating twenty seconds to a whole film in one go is slow:
  // ffmpeg starts over at every repeat.)
  const clip = async (it, name) => {
    const still = join(work, name + '.png')
    const out = join(work, name + '.mkv')
    const [w, h] = it.main ? [1280, 720] : [640, 360]
    const art = it.art || ['hills', '#3b4350', '#6c7683', '#99a1a8', '#d5d3cb']
    await photo(`<body style="margin:0">${draw(art, it.title, w, h)}</body>`, w, h, still)
    const picture = it.old
      ? ['-c:v', 'mpeg4', '-q:v', '6', '-pix_fmt', 'yuv420p']
      : it.hdr
        ? ['-c:v', 'libx265', '-preset', 'ultrafast', '-crf', '30', '-pix_fmt', 'yuv420p10le', '-x265-params', 'log-level=error:keyint=100:colorprim=bt2020:transfer=smpte2084:colormatrix=bt2020nc',
          '-color_primaries', 'bt2020', '-color_trc', 'smpte2084', '-colorspace', 'bt2020nc']
        : ['-c:v', 'libx264', '-preset', 'veryfast', '-tune', 'stillimage', '-crf', it.main ? '26' : '30', '-bf', '0', '-pix_fmt', 'yuv420p']
    const sound = it.old ? ['-c:a', 'libmp3lame', '-b:a', '32k'] : it.main ? ['-c:a', 'eac3', '-b:a:0', '48k', '-ac:a:0', '6', '-b:a:1', '32k', '-ac:a:1', '1'] : ['-c:a', 'aac', '-b:a', '32k']
    await run(ffmpeg, ['-hide_banner', '-loglevel', 'error', '-y', '-loop', '1', '-framerate', '5', '-i', still, '-f', 'lavfi', '-i', `anullsrc=r=${it.main || it.old ? 48000 : 16000}:cl=stereo`,
      '-map', '0:v', '-map', '1:a', ...(it.main ? ['-map', '1:a'] : []), '-t', '20', '-g', '100', ...picture, ...sound, out])
    const longer = join(work, name + '-long.mkv')
    await run(ffmpeg, ['-hide_banner', '-loglevel', 'error', '-y', '-stream_loop', '11', '-i', out, '-map', '0', '-c', 'copy', longer])
    return longer
  }
  const lengthen = (from, mins, extra, to) =>
    run(ffmpeg, ['-hide_banner', '-loglevel', 'error', '-y', '-stream_loop', '-1', '-i', from, '-map', '0', '-c', 'copy', ...extra, '-t', String(Math.round(mins * 60)), to])
  const nfo = (root, it) => `<?xml version="1.0" encoding="UTF-8"?>\n<${root}>\n  <title>${xml(it.title)}</title>\n${it.year ? `  <year>${it.year}</year>\n` : ''}${it.plot ? `  <plot>${xml(it.plot)}</plot>\n` : ''}</${root}>\n`

  // Two at a time: the machine may be busy with other things.
  const makeFilm = async (f) => {
    const i = films.indexOf(f)
    const plain = f.title.replace(/[:?]/g, '')
    const name = f.year ? `${plain} (${f.year})` : plain
    const folder = f.home ? ['Home videos'] : ['Films', name]
    const ext = f.old ? '.avi' : f.main || f.hdr || i % 4 === 2 ? '.mkv' : '.mp4'
    // Made as if it were sent live, a film does not say how long it is. Such a
    // one can only be sent as it is, never repackaged or converted, so there
    // is a film here that cannot be played.
    const tags = f.endless ? ['-live', '1'] : f.main ? ['-metadata:s:a:0', 'language=eng', '-disposition:a:0', 'default', '-metadata:s:a:1', 'language=nor', '-disposition:a:1', '0'] : ext === '.mp4' ? ['-movflags', '+faststart'] : []
    await lengthen(await clip(f, 'film' + i), f.mins + (i % 7) / 7, tags, inFolder(...folder, name + ext))
    if (!f.noPlot) writeFileSync(inFolder(...folder, name + '.nfo'), nfo('movie', f))
    if (f.art) await photo(posterPage(f), 500, 750, inFolder(...folder, 'poster.jpg'))
    if (f.main) {
      const clock = (s) => `${String(Math.floor(s / 3600)).padStart(2, '0')}:${String(Math.floor(s / 60) % 60).padStart(2, '0')}:${String(s % 60).padStart(2, '0')},000`
      const lines = (say) => Array.from({ length: f.mins * 6 }, (_, n) => `${n + 1}\n${clock(n * 10)} --> ${clock(n * 10 + 9)}\n${say[n % say.length]}\n`).join('\n')
      writeFileSync(inFolder(...folder, name + '.en.srt'), lines(['I counted the chairs twice.\nThere were eight when we sat down.', 'Then one of us has not been asked to stay.']))
      writeFileSync(inFolder(...folder, name + '.no.srt'), lines(['Jeg telte stolene to ganger.', 'Da er det en av oss som ikke er bedt.']))
    }
  }
  const makeShow = async (s) => {
    const i = shows.indexOf(s)
    const from = await clip(s, 'show' + i)
    const home = ['Shows', s.title]
    if (s.plot) writeFileSync(inFolder(...home, 'tvshow.nfo'), nfo('tvshow', s))
    if (s.art) await photo(posterPage(s), 500, 750, inFolder(...home, 'poster.jpg'))
    for (const [n, titles] of s.seasons.entries())
      for (const [e, title] of titles.entries()) {
        const name = `${s.title} S${String(n + 1).padStart(2, '0')}E${String(e + 1).padStart(2, '0')}`
        const folder = [...home, `Season ${n + 1}`]
        await lengthen(from, s.mins + ((e * 5 + n * 3) % 7) * 0.4, [], inFolder(...folder, name + '.mkv'))
        if (title) writeFileSync(inFolder(...folder, name + '.nfo'), nfo('episodedetails', { title }))
      }
  }
  const queue = [...films.map((f) => () => makeFilm(f)), ...shows.map((sh) => () => makeShow(sh))]
  const worker = async () => {
    while (queue.length) await queue.shift()()
  }
  await Promise.all([worker(), worker()])
  await page.close()
  try {
    renameSync(dir, done)
  } catch (e) {
    if (!existsSync(done)) throw e // another run finished the same library first: use that one
  }
  return join(done, 'films')
}
