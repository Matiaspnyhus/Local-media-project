// Covers. A film with a poster shows it. A film without one gets a cover
// of its own, drawn from its title: always the same one for the same
// title and year, so a home video becomes as easy to recognise as any other.
import { createContext, memo, useContext, useEffect, useState, type CSSProperties, type ReactNode } from 'react'
import { pieces } from './words'

export interface Tone {
  bg: string
  a: string
  b: string
  ink: string // at least 4.5:1 on bg
  band: string // along the upper edge, a darker shade of bg
  said: string // the words on that, at least 4.5:1
}
const dark = (bg: string, a: string, b: string, ink: string, band: string): Tone => ({ bg, a, b, ink, band, said: ink })
const pale = (bg: string, a: string, b: string, ink: string, band = b): Tone => ({ bg, a, b, ink, band, said: bg })
export const TONES: Tone[] = [
  dark('#234236', '#3f6b55', '#d9a566', '#f6efdd', '#172c24'), // pine
  dark('#6d2745', '#93415f', '#e8b98f', '#fbeee6', '#481a2e'), // mulberry
  pale('#e6d7b4', '#c98f4e', '#7b3b2a', '#2c2118'), // oat
  dark('#2f4a63', '#56788f', '#e5c87c', '#f3f0e2', '#1f3141'), // slate
  dark('#9a4229', '#bf6540', '#f0cd8e', '#fff3e2', '#662c1b'), // clay
  pale('#b9c7a4', '#7f9a72', '#3a5743', '#1c2b22', '#33503c'), // sage
  dark('#33293f', '#5b4a6b', '#d98f7a', '#f4e9ee', '#221b2a'), // plum
  pale('#d9a43b', '#b57a22', '#6b2e2a', '#2b1c10'), // mustard
  dark('#1c5458', '#3c7f80', '#f0b48a', '#eef6ee', '#12373a'), // lagoon
  pale('#e9bfa9', '#cf8a73', '#5a2740', '#341826'), // blush
  pale('#bcd0d4', '#7fa3ad', '#2c4a5e', '#172a36'), // morning
  dark('#585a2a', '#82833f', '#ecd08c', '#f8f4df', '#3a3b1c'), // olive
]

function hash(s: string): number {
  let h = 2166136261
  for (let i = 0; i < s.length; i++) h = Math.imul(h ^ s.charCodeAt(i), 16777619)
  h ^= h >>> 15
  h = Math.imul(h, 2246822519)
  return (h ^ (h >>> 13)) >>> 0
}

// How wide each letter of the covers' typeface is, in hundredths of its
// size, from the space to the tilde. With these a title is fitted without
// asking the browser, and without waiting for the typeface to arrive.
const WIDTHS =
  '22 33 42 62 54 98 74 25 41 41 45 59 23 31 23 50 53 46 51 51 55 52 54 49 56 53 28 28 59 59 59 45 92 65 63 55 66 56 53 59 72 36 34 68 54 84 69 65 59 65 64 47 59 69 63 96 62 59 55 37 50 37 59 37 18 52 57 45 57 51 33 51 60 31 30 59 31 89 60 53 57 56 45 44 36 61 52 78 52 52 46 39 32 39 59'
    .split(' ')
    .map(Number)
const SPACE = WIDTHS[0]
const hundredths = (s: string) => {
  const plain = /^[ -~]*$/.test(s) ? s : s.normalize('NFD').replace(/[\u0300-\u036f]/g, '')
  let w = 0
  for (let i = 0; i < plain.length; i++) w += WIDTHS[plain.charCodeAt(i) - 32] || (plain.charCodeAt(i) < 0x2e80 ? 62 : 100)
  return w
}
const wide = (s: string) => hundredths(s) / 100

// In Chinese and Japanese the next line may begin with any sign.
const EASTERN = /[\u2e80-\ud7ff\uf900-\uffdc]|[^\u2e80-\ud7ff\uf900-\uffdc]+/g

// A title is as large as its place asks for, unless a word in it would not
// fit there in one piece: then it is a little smaller. This says how wide
// the longest word is; how much room there is, styles.css knows.
export function tight(title: string): CSSProperties | undefined {
  const longest = Math.max(...title.split(/[\s-]+/).flatMap((word) => (word.match(EASTERN) || []).flatMap(pieces).map(wide)), 0)
  return longest > 4.5 ? ({ '--longest': longest } as CSSProperties) : undefined
}

// fit breaks a title into lines and finds the largest size at which they
// fill a box without leaving it.
const LINE = 1.08
const LEAST = 14.5
function fit(title: string, width: number, height: number): { size: number; lines: string[] } {
  const words = title
    .trim()
    .split(/\s+/)
    .flatMap((word) => (word.match(EASTERN) || []).flatMap(pieces).map((text, i) => ({ text, w: hundredths(text), space: i ? 0 : SPACE })))
  const longest = Math.max(...words.map((word) => word.w)) / 100
  // lay writes the words into lines of one size.
  const lay = (size: number) => {
    const lines: string[] = []
    let line = 0 // how wide the last one is so far
    for (const { text, w, space } of words) {
      const longer = line + space + w
      if (lines.length && (longer / 100) * size <= width) {
        lines[lines.length - 1] += (space ? ' ' : '') + text
        line = longer
      } else {
        lines.push(text)
        line = w
      }
    }
    return lines
  }
  for (const size of [46, 41, 37, 33, 29, 26, 23, 20.5, 18, 16, LEAST]) {
    if (longest * size > width) continue
    const lines = lay(size)
    if (lines.length * size * LINE <= height) return { size, lines }
  }
  // One very long word, or a great many words: as much as the box takes.
  const most = Math.max(1, Math.floor(height / (LEAST * LINE)))
  if (longest * LEAST <= width) {
    const lines = lay(LEAST).slice(0, most)
    let last = lines[most - 1].split(' ')
    while (last.length > 1 && wide(last.join(' ') + '…') * LEAST > width) last = last.slice(0, -1)
    lines[most - 1] = last.join(' ').replace(/[\s,;:–—-]+$/, '') + '…'
    return { size: LEAST, lines }
  }
  const lines: string[] = []
  let rest = title.trim()
  while (rest && lines.length < most) {
    let n = Math.min(rest.length, 40)
    while (n > 1 && wide(rest.slice(0, n)) * LEAST > width) n--
    const space = n < rest.length ? rest.lastIndexOf(' ', n) : -1
    if (space > 0) n = space
    lines.push(rest.slice(0, n))
    rest = rest.slice(n).trim()
  }
  if (rest) lines[lines.length - 1] = lines[lines.length - 1].replace(/.$/, '…')
  return { size: LEAST, lines }
}

// The drawings, on a sheet of 200 by 300. Each leaves room for the title
// either above or below it.
export const DRAWINGS: { title: 'above' | 'below'; draw: (t: Tone) => ReactNode }[] = [
  {
    // the sun going into the sea
    title: 'above',
    draw: (t) => (
      <>
        <circle cx="100" cy="236" r="62" fill={t.b} />
        <path d="M0 236h200v64H0z" fill={t.a} />
        <path d="M44 246h112v5H44zM58 259h84v5H58zM72 272h56v5H72zM86 285h28v5H86z" fill={t.b} />
      </>
    ),
  },
  {
    // hills
    title: 'above',
    draw: (t) => (
      <>
        <circle cx="150" cy="186" r="17" fill={t.b} />
        <path d="M0 236C34 196 66 200 100 226s70 20 100-14v88H0z" fill={t.a} />
        <path d="M0 270c40-26 78-22 112-6s62 10 88-6v42H0z" fill={t.b} />
        <path d="M0 290c50-14 120-10 200-2v12H0z" fill={t.bg} />
      </>
    ),
  },
  {
    // a clapperboard
    title: 'below',
    draw: (t) => (
      <>
        <path d="M26 82h148v84H26z" fill={t.a} />
        <path d="M26 82h148v19H26z" fill={t.b} />
        <path d="M58 82h22l-12 19H46zM102 82h22l-12 19H90zM146 82h22l-12 19h-22z" fill={t.bg} />
        <g transform="rotate(-13 26 78)">
          <path d="M26 57h148v21H26z" fill={t.b} />
          <path d="M46 57h22l12 21H58zM90 57h22l12 21h-22zM134 57h22l12 21h-22z" fill={t.bg} />
        </g>
        <path d="M42 116h50v6H42zM42 134h50v6H42zM42 150h32v5H42zM108 116h50v39h-50z" fill={t.bg} />
      </>
    ),
  },
  {
    // the lit screen, from the back rows
    title: 'below',
    draw: (t) => (
      <>
        <path d="M12 14h10v104H12zM178 14h10v104h-10z" fill={t.a} />
        <path d="M30 22h140v86H30z" fill={t.b} />
        <path d="M22 150v-16a13 13 0 0 1 26 0v16zM54 150v-16a13 13 0 0 1 26 0v16zM86 150v-16a13 13 0 0 1 26 0v16zM118 150v-16a13 13 0 0 1 26 0v16zM150 150v-16a13 13 0 0 1 26 0v16z" fill={t.a} />
        <path d="M0 168v-18a14 14 0 0 1 28 0v18zM34 168v-18a15 15 0 0 1 30 0v18zM70 168v-18a15 15 0 0 1 30 0v18zM106 168v-18a15 15 0 0 1 30 0v18zM142 168v-18a15 15 0 0 1 30 0v18zM178 168v-18a14 14 0 0 1 22-11v29z" fill={t.a} stroke={t.bg} strokeWidth="4" />
        <path d="M0 164h200v8H0z" fill={t.bg} />
      </>
    ),
  },
  {
    // leaves
    title: 'above',
    draw: (t) => (
      <>
        <path d="M100 300c-4-60-40-92-84-98 2 50 30 88 84 98z" fill={t.a} />
        <path d="M100 300c4-74 34-120 82-132 6 64-22 118-82 132z" fill={t.b} />
        <path d="M100 300c14-44 34-80 62-104M100 300c-14-34-34-58-60-76" fill="none" stroke={t.bg} strokeWidth="4" />
      </>
    ),
  },
  {
    // waves
    title: 'above',
    draw: (t) => (
      <>
        {[196, 222, 248, 274].map((y, i) => (
          <path key={y} transform={`translate(${i % 2 ? -25 : 0} ${y})`} d="M0 26a25 25 0 0 1 50 0a25 25 0 0 1 50 0a25 25 0 0 1 50 0a25 25 0 0 1 50 0a25 25 0 0 1 50 0v40H0z" fill={i % 2 ? t.b : t.a} stroke={t.bg} strokeWidth="4" />
        ))}
      </>
    ),
  },
  {
    // a lamp and its light
    title: 'below',
    draw: (t) => (
      <>
        <path d="M97 0h6v44h-6z" fill={t.ink} opacity=".85" />
        <path d="M66 82L14 166h172l-52-84z" fill={t.a} />
        <path d="M100 38c26 0 40 20 40 44H60c0-24 14-44 40-44z" fill={t.b} />
        <circle cx="100" cy="84" r="11" fill={t.ink} />
      </>
    ),
  },
  {
    // a road to the horizon
    title: 'above',
    draw: (t) => (
      <>
        <circle cx="152" cy="206" r="28" fill={t.b} />
        <path d="M0 206h200v94H0z" fill={t.a} />
        <path d="M90 206h20l66 94H24z" fill={t.bg} />
        <path d="M98 216h4l1.5 14h-7zM95.5 240h9l2 20h-13zM92 272h16l3 28H89z" fill={t.b} />
      </>
    ),
  },
  {
    // a town in the evening
    title: 'above',
    draw: (t) => (
      <>
        <path d="M0 216h36v-28h34v42h20v-58h38v40h22v-24h28v36h22v76H0z" fill={t.a} />
        <path d="M44 200h7v9h-7zM55 200h7v9h-7zM44 218h7v9h-7zM98 184h7v9h-7zM112 184h7v9h-7zM98 204h7v9h-7zM112 226h7v9h-7zM156 200h7v9h-7zM10 232h7v9h-7zM19 252h7v9h-7zM55 252h7v9h-7zM156 246h7v9h-7zM182 240h7v9h-7zM76 246h7v9h-7zM112 256h7v9h-7z" fill={t.b} />
        <path d="M0 282h200v18H0z" fill={t.b} />
      </>
    ),
  },
  {
    // a boat
    title: 'above',
    draw: (t) => (
      <>
        <path d="M96 168v78H38z" fill={t.b} />
        <path d="M105 184v62h46z" fill={t.a} />
        <path d="M30 254h140l-18 24H50z" fill={t.b} />
        <path d="M0 272h200v28H0z" fill={t.a} />
      </>
    ),
  },
  {
    // mountains
    title: 'above',
    draw: (t) => (
      <>
        <circle cx="160" cy="190" r="15" fill={t.b} />
        <path d="M-12 300L66 180l84 120z" fill={t.a} />
        <path d="M84 300l58-82 70 82z" fill={t.a} stroke={t.bg} strokeWidth="4" />
        <path d="M66 180l24 34-13 7-11-9-12 10-11-8zM142 218l17 20-10 5-8-6-8 7-7-5z" fill={t.b} />
      </>
    ),
  },
  {
    // fir trees
    title: 'above',
    draw: (t) => (
      <>
        <path d="M46 196l-22 40h10l-18 34h12l-20 34h76l-20-34h12l-18-34h10zM158 188l-22 42h10l-18 36h12l-20 38h76l-20-38h12l-18-36h10z" fill={t.a} />
        <path d="M102 176l-24 44h11l-20 38h13l-24 44h88l-24-44h13l-20-38h11z" fill={t.b} stroke={t.bg} strokeWidth="4" />
      </>
    ),
  },
  {
    // the moon
    title: 'below',
    draw: (t) => (
      <>
        <circle cx="100" cy="92" r="58" fill={t.b} />
        <circle cx="126" cy="78" r="50" fill={t.bg} />
        <path d="M136 52l5 14 14 5-14 5-5 14-5-14-14-5 14-5zM166 104l3 8 8 3-8 3-3 8-3-8-8-3 8-3z" fill={t.a} />
      </>
    ),
  },
  {
    // a balloon
    title: 'below',
    draw: (t) => (
      <>
        <path d="M100 18c36 0 60 25 60 55 0 27-27 45-43 63H83C67 118 40 100 40 73c0-30 24-55 60-55z" fill={t.a} />
        <path d="M100 18c17 0 25 25 25 55 0 27-10 45-16 63H91c-6-18-16-36-16-63 0-30 8-55 25-55z" fill={t.b} />
        <path d="M84 136h3l4 14h-3zM113 136h3l-4 14h-3zM87 150h26v18H87z" fill={t.ink} opacity=".85" />
      </>
    ),
  },
  {
    // a stage before the film begins
    title: 'below',
    draw: (t) => (
      <>
        <path d="M0 14h80c0 58-22 96-58 118v36H0zM200 14h-80c0 58 22 96 58 118v36h22z" fill={t.a} />
        <path d="M24 14h7c0 50-9 86-24 112H0v-6c15-24 24-58 24-106zM52 14h7c0 48-14 82-38 106l-5-4c22-24 36-56 36-102zM176 14h-7c0 50 9 86 24 112h7v-6c-15-24-24-58-24-106zM148 14h-7c0 48 14 82 38 106l5-4c-22-24-36-56-36-102z" fill={t.bg} opacity=".45" />
        <path d="M0 0h200v18a20 16 0 0 1-40 0a20 16 0 0 1-40 0a20 16 0 0 1-40 0a20 16 0 0 1-40 0a20 16 0 0 1-40 0z" fill={t.b} />
        <path d="M0 160h200v8H0z" fill={t.b} />
      </>
    ),
  },
  {
    // two tickets
    title: 'below',
    draw: (t) => (
      <>
        <g transform="rotate(12 100 96)">
          <path d="M24 62h152v21a13 13 0 0 0 0 26v21H24v-21a13 13 0 0 0 0-26z" fill={t.a} />
        </g>
        <g transform="rotate(-9 100 92)">
          <path d="M20 54h160v23a15 15 0 0 0 0 30v23H20v-23a15 15 0 0 0 0-30z" fill={t.b} stroke={t.bg} strokeWidth="4" />
          <path d="M136 62v62" fill="none" stroke={t.bg} strokeWidth="4" strokeDasharray="7 6.7" />
          <path d="M80 67l7.3 16.6 18 1.7-13.6 12 4 17.7L80 105.8l-15.7 9.2 4-17.7-13.6-12 18-1.7z" fill={t.bg} />
        </g>
      </>
    ),
  },
  {
    // a projector
    title: 'below',
    draw: (t) => (
      <>
        <path d="M134 116l66-40v92l-66-34z" fill={t.b} />
        <circle cx="54" cy="58" r="33" fill={t.a} />
        <circle cx="106" cy="68" r="23" fill={t.a} />
        <path d="M47 41a7 7 0 0 1 14 0a7 7 0 0 1-14 0zM47 75a7 7 0 0 1 14 0a7 7 0 0 1-14 0zM30 58a7 7 0 0 1 14 0a7 7 0 0 1-14 0zM64 58a7 7 0 0 1 14 0a7 7 0 0 1-14 0zM101 56a5 5 0 0 1 10 0a5 5 0 0 1-10 0zM101 80a5 5 0 0 1 10 0a5 5 0 0 1-10 0zM89 68a5 5 0 0 1 10 0a5 5 0 0 1-10 0zM113 68a5 5 0 0 1 10 0a5 5 0 0 1-10 0z" fill={t.bg} />
        <path d="M36 98h84v52H36z" fill={t.a} />
        <path d="M46 108h26v32H46z" fill={t.bg} />
        <path d="M120 113h14v24h-14zM48 150h11l-9 18H38zM97 150h11l10 18h-12z" fill={t.ink} opacity=".85" />
      </>
    ),
  },
  {
    // a film reel
    title: 'below',
    draw: (t) => (
      <>
        <path d="M100 152h100v14H100z" fill={t.b} />
        <circle cx="100" cy="96" r="70" fill={t.b} />
        <circle cx="100" cy="96" r="61" fill={t.a} />
        <path d="M84 60a16 16 0 0 1 32 0a16 16 0 0 1-32 0zM118 85a16 16 0 0 1 32 0a16 16 0 0 1-32 0zM105 125a16 16 0 0 1 32 0a16 16 0 0 1-32 0zM63 125a16 16 0 0 1 32 0a16 16 0 0 1-32 0zM50 85a16 16 0 0 1 32 0a16 16 0 0 1-32 0z" fill={t.bg} />
        <circle cx="100" cy="96" r="7" fill={t.b} />
      </>
    ),
  },
  {
    // popcorn
    title: 'below',
    draw: (t) => (
      <>
        <path d="M50 82a17 17 0 0 1 8-32a20 20 0 0 1 34-16a19 19 0 0 1 34 7a18 18 0 0 1 22 22a15 15 0 0 1 4 23z" fill={t.b} />
        <path d="M66 62a10 10 0 0 1 17-4M92 50a11 11 0 0 1 19 2M112 74a10 10 0 0 1 17-6M80 76a9 9 0 0 1 15-3" fill="none" stroke={t.bg} strokeWidth="4" strokeLinecap="round" />
        <path d="M44 82h112l-14 86H58z" fill={t.a} />
        <path d="M63 82h15l6 86H70zM92.5 82h15l-2 86h-11zM122 82h15l-7 86h-14z" fill={t.bg} />
      </>
    ),
  },
  {
    // a strip of film
    title: 'below',
    draw: (t) => (
      <g transform="rotate(-15 100 92)">
        <path d="M-30 44h260v96H-30z" fill={t.a} />
        <path d="M-14 62h64v60h-64zM68 62h64v60H68zM150 62h64v60h-64z" fill={t.b} />
        <path d="M-22 48h10v8h-10zM0 48h10v8H0zM22 48h10v8H22zM44 48h10v8H44zM66 48h10v8H66zM88 48h10v8H88zM110 48h10v8h-10zM132 48h10v8h-10zM154 48h10v8h-10zM176 48h10v8h-10zM198 48h10v8h-10zM-22 128h10v8h-10zM0 128h10v8H0zM22 128h10v8H22zM44 128h10v8H44zM66 128h10v8H66zM88 128h10v8H88zM110 128h10v8h-10zM132 128h10v8h-10zM154 128h10v8h-10zM176 128h10v8h-10zM198 128h10v8h-10z" fill={t.bg} />
        <path d="M83 122a17 17 0 0 1 34 0z" fill={t.bg} />
      </g>
    ),
  },
  {
    // the lights on an opening night
    title: 'above',
    draw: (t) => (
      <>
        <path d="M46 282L118 166h54L62 288z" fill={t.a} />
        <path d="M154 282L82 166H28l110 122z" fill={t.b} />
        <path d="M97 200l27-34h-9L82 166h-9z" fill={t.bg} opacity=".25" />
        <path d="M34 274l26 17-6 9H26zM166 274l-26 17 6 9h28z" fill={t.ink} opacity=".85" />
      </>
    ),
  },
  {
    // the director's chair
    title: 'above',
    draw: (t) => (
      <>
        <path d="M46 176h9v70h-9zM145 176h9v70h-9z" fill={t.a} />
        <path d="M42 182h116v30H42z" fill={t.b} />
        <path d="M34 224h34v7H34zM132 224h34v7h-34z" fill={t.a} />
        <path d="M40 242h120v13H40z" fill={t.b} />
        <path d="M44 255h13l99 45h-22zM156 255h-13l-99 45h22z" fill={t.a} />
      </>
    ),
  },
]

// The drawing, the colours, which of the two lighter colours is the main
// one, and which way round it all is are chosen apart from each other.
// That makes some 1000 covers, so two films side by side seldom look alike
// although nothing but its own title and year decides about a film's cover.
function choose(title: string, year?: number) {
  const h = hash(title + (year || ''))
  const tone = TONES[h % TONES.length]
  return {
    t: (h >>> 27) % 2 ? { ...tone, a: tone.b, b: tone.a } : tone,
    mirrored: (h >>> 28) % 2 ? 'matrix(-1 0 0 1 200 0)' : undefined,
    ...DRAWINGS[(h >>> 8) % DRAWINGS.length],
  }
}

// Band is what makes a film's case of a cover, and not a book's: along the
// upper edge, with the sign for playing. (brand.tsx draws it without words.)
export const Band = ({ t }: { t: Tone }) => (
  <>
    <path d="M0 0h200v25H0z" fill={t.band} />
    <path d="M15 6.5v12l10.5-6z" fill={t.said} />
  </>
)

// Drawing is what is on a drawn cover: the band, some three shapes and the
// title. The colour behind them is the cover's own background.
function Drawing({ c, title, year, show }: { c: ReturnType<typeof choose>; title: string; year?: number; show?: boolean }) {
  const { t, mirrored, title: where, draw } = c
  const { size, lines } = fit(title, 172, where === 'above' ? 120 : 88)
  // Above the drawing the title hangs from the band; below, it stands on
  // the foot of the cover.
  const first = where === 'above' ? 37 + size * 0.86 : 280 - (lines.length - 1) * size * LINE - size * 0.12
  const shapes = mirrored ? <g transform={mirrored}>{draw(t)}</g> : draw(t)
  return (
    <>
      {where === 'above' ? shapes : <g transform="translate(0 21)">{shapes}</g>}
      <Band t={t} />
      <text className="drawn-kind" fill={t.said} x="32" y="17.6">
        {show ? 'SHOW' : 'FILM'}
        {year ? ` · ${year}` : ''}
      </text>
      <g className="drawn-title" fill={t.ink} fontSize={size}>
        {lines.map((l, i) => (
          <text key={i} x="15" y={first + i * size * LINE}>
            {l}
          </text>
        ))}
      </g>
    </>
  )
}

// Whether a cover is near enough to the screen to be drawn, or its poster
// fetched. Wall.tsx says so for a long collection; anywhere else it is.
export const Near = createContext(true)

// Cover is one film's or show's cover. has says whether the PC has a
// poster for it; if that turns out not to be so, or the picture is broken,
// the drawn cover takes its place.
//
// It is one sheet, always there and always of the same shape, and what is on
// it comes when it is near the screen: the shapes of a drawing go into it,
// a poster is its background. Neither makes the browser measure the page
// again. In a library of a thousand films that would be most of the work of
// scrolling.
export const Cover = memo(function Cover({ id, title, year, has, show }: { id: string; title: string; year?: number; has: boolean; show?: boolean }) {
  const near = useContext(Near)
  const [broken, setBroken] = useState('')
  const poster = has && broken !== id ? `/api/items/${id}/poster` : ''
  const drawn = poster ? undefined : choose(title, year)
  return (
    <svg {...sheet} style={drawn ? { background: drawn.t.bg } : near ? { backgroundImage: `url(${poster})` } : undefined}>
      {near && (drawn ? <Drawing c={drawn} title={title} year={year} show={show} /> : <Try src={poster} onBroken={() => setBroken(id)} />)}
    </svg>
  )
})
const sheet = { className: 'cover', viewBox: '0 0 200 300', 'aria-hidden': true, focusable: false } as const

// The cover of something that is not known yet.
export const blankCover = <svg {...sheet} />

// Nobody is told when a background cannot be shown. So the same picture is
// asked for once more, which costs nothing: the browser has it by then.
function Try({ src, onBroken }: { src: string; onBroken: () => void }) {
  useEffect(() => {
    const picture = new Image()
    picture.onerror = onBroken
    picture.src = src
    return () => {
      picture.onerror = null
    }
    // (onBroken does the same thing for as long as the picture is the same.)
  }, [src])
  return null
}
