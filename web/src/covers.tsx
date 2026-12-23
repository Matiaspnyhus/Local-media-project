// Covers. A film with a poster shows it. A film without one gets a cover
// of its own, drawn from its title: always the same one for the same
// title and year, so a home video becomes as easy to recognise as any other.
import { memo, useState } from 'react'

interface Tone {
  bg: string
  a: string
  b: string
  ink: string // at least 4.5:1 on bg
}
const TONES: Tone[] = [
  { bg: '#234236', a: '#3f6b55', b: '#d9a566', ink: '#f6efdd' }, // pine
  { bg: '#6d2745', a: '#93415f', b: '#e8b98f', ink: '#fbeee6' }, // mulberry
  { bg: '#e6d7b4', a: '#c98f4e', b: '#7b3b2a', ink: '#2c2118' }, // oat
  { bg: '#2f4a63', a: '#56788f', b: '#e5c87c', ink: '#f3f0e2' }, // slate
  { bg: '#9a4229', a: '#bf6540', b: '#f0cd8e', ink: '#fff3e2' }, // clay
  { bg: '#b9c7a4', a: '#7f9a72', b: '#3a5743', ink: '#1c2b22' }, // sage
  { bg: '#33293f', a: '#5b4a6b', b: '#d98f7a', ink: '#f4e9ee' }, // plum
  { bg: '#d9a43b', a: '#b57a22', b: '#6b2e2a', ink: '#2b1c10' }, // mustard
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
const wide = (s: string) => {
  const plain = s.normalize('NFD').replace(/[\u0300-\u036f]/g, '')
  let w = 0
  for (let i = 0; i < plain.length; i++) w += WIDTHS[plain.charCodeAt(i) - 32] || (plain.charCodeAt(i) < 0x2e80 ? 62 : 100)
  return w / 100
}

// fit breaks a title into lines and finds the largest size at which they
// fill a box without leaving it.
function fit(title: string, width: number, height: number): { size: number; lines: string[] } {
  const words = title.trim().split(/\s+/)
  for (const size of [46, 41, 37, 33, 29, 26, 23, 20.5, 18, 16, 14.5]) {
    const lines: string[] = []
    let ok = true
    for (const word of words) {
      const last = lines.length - 1
      if (last >= 0 && wide(lines[last] + ' ' + word) * size <= width) lines[last] += ' ' + word
      else lines.push(word)
      if (wide(word) * size > width) ok = false
    }
    if (ok && lines.length * size * 1.08 <= height) return { size, lines }
  }
  // One very long word, or a great many: small, cut to the box.
  const lines: string[] = []
  let rest = title.trim()
  while (rest && lines.length < 7) {
    let n = Math.min(rest.length, 40)
    while (n > 1 && wide(rest.slice(0, n)) * 14.5 > width) n--
    const space = n < rest.length ? rest.lastIndexOf(' ', n) : -1
    if (space > 0) n = space
    lines.push(rest.slice(0, n))
    rest = rest.slice(n).trim()
  }
  if (rest) lines[lines.length - 1] = lines[lines.length - 1].replace(/.$/, '…')
  return { size: 14.5, lines }
}

// The drawings, on a sheet of 200 by 300. Each leaves room for the title
// either above or below it.
const DRAWINGS: { title: 'above' | 'below'; draw: (t: Tone, r: number) => React.ReactNode }[] = [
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
    draw: (t, r) => (
      <>
        <circle cx={r % 2 ? 150 : 46} cy="186" r="17" fill={t.b} />
        <path d="M0 236C34 196 66 200 100 226s70 20 100-14v88H0z" fill={t.a} />
        <path d="M0 270c40-26 78-22 112-6s62 10 88-6v42H0z" fill={t.b} />
        <path d="M0 290c50-14 120-10 200-2v12H0z" fill={t.bg} />
      </>
    ),
  },
  {
    // a window
    title: 'below',
    draw: (t) => (
      <>
        <path d="M42 156V84a58 58 0 0 1 116 0v72z" fill={t.a} />
        <path d="M58 156V86a42 42 0 0 1 84 0v70z" fill={t.b} />
        <path d="M97 40h6v116h-6zM58 96h84v6H58z" fill={t.a} />
        <path d="M30 156h140v9H30z" fill={t.ink} opacity=".85" />
      </>
    ),
  },
  {
    // a row of books
    title: 'below',
    draw: (t) => (
      <>
        <path d="M18 60h24v96H18zM92 44h18v112H92z" fill={t.a} />
        <path d="M44 38h30v118H44zM112 66h26v90h-26z" fill={t.b} />
        <path d="M76 72h14v84H76z" fill={t.ink} opacity=".85" />
        <path d="M144 60l21-6 20 100h-22z" fill={t.a} />
        <path d="M44 56h30v5H44zM44 134h30v5H44z" fill={t.bg} />
        <path d="M0 156h200v8H0z" fill={t.b} />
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
]

const Drawn = memo(function Drawn({ title, year }: { title: string; year?: number }) {
  const h = hash(title + (year || ''))
  const t = TONES[h % TONES.length]
  const { title: where, draw } = DRAWINGS[(h >>> 8) % DRAWINGS.length]
  const { size, lines } = fit(title, 172, where === 'above' ? (year ? 118 : 138) : year ? 82 : 96)
  // Above the drawing the title hangs from the top; below, it stands on
  // the foot of the cover.
  const first = where === 'above' ? 18 + size * 0.86 : 274 - (year ? 20 : 0) - (lines.length - 1) * size * 1.08 - size * 0.12
  const last = first + (lines.length - 1) * size * 1.08
  return (
    <svg className="drawn" viewBox="0 0 200 300" preserveAspectRatio="xMidYMid slice" aria-hidden="true" focusable="false">
      <path d="M0 0h200v300H0z" fill={t.bg} />
      {draw(t, h >>> 16)}
      <g fill={t.ink}>
        <text className="drawn-title" x="15" fontSize={size}>
          {lines.map((l, i) => (
            <tspan key={i} x="15" y={first + i * size * 1.08}>
              {l}
            </tspan>
          ))}
        </text>
        {year ? (
          <text className="drawn-year" x="15.5" y={where === 'above' ? last + 24 : 274} fontSize="15">
            {year}
          </text>
        ) : null}
      </g>
    </svg>
  )
})

// Cover is one film's or show's cover. has says whether the PC has a
// poster for it; if that turns out not to be so, or the picture is broken,
// the drawn cover takes its place.
export function Cover({ id, title, year, has, eager }: { id: string; title: string; year?: number; has: boolean; eager?: boolean }) {
  const [broken, setBroken] = useState('')
  return (
    <span className="cover" aria-hidden="true">
      {has && broken !== id ? (
        <img src={`/api/items/${id}/poster`} alt="" loading={eager ? undefined : 'lazy'} onError={() => setBroken(id)} />
      ) : (
        <Drawn title={title} year={year} />
      )}
    </span>
  )
}
