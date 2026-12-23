// Covers. A film with a poster shows it. A film without one gets a cover
// of its own, drawn from its title: always the same one for the same
// title and year, so a home video becomes as easy to recognise as any other.
import { memo, useEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react'

export interface Tone {
  bg: string
  a: string
  b: string
  ink: string // at least 4.5:1 on bg
}
export const TONES: Tone[] = [
  { bg: '#234236', a: '#3f6b55', b: '#d9a566', ink: '#f6efdd' }, // pine
  { bg: '#6d2745', a: '#93415f', b: '#e8b98f', ink: '#fbeee6' }, // mulberry
  { bg: '#e6d7b4', a: '#c98f4e', b: '#7b3b2a', ink: '#2c2118' }, // oat
  { bg: '#2f4a63', a: '#56788f', b: '#e5c87c', ink: '#f3f0e2' }, // slate
  { bg: '#9a4229', a: '#bf6540', b: '#f0cd8e', ink: '#fff3e2' }, // clay
  { bg: '#b9c7a4', a: '#7f9a72', b: '#3a5743', ink: '#1c2b22' }, // sage
  { bg: '#33293f', a: '#5b4a6b', b: '#d98f7a', ink: '#f4e9ee' }, // plum
  { bg: '#d9a43b', a: '#b57a22', b: '#6b2e2a', ink: '#2b1c10' }, // mustard
  { bg: '#1c5458', a: '#3c7f80', b: '#f0b48a', ink: '#eef6ee' }, // lagoon
  { bg: '#e9bfa9', a: '#cf8a73', b: '#5a2740', ink: '#341826' }, // blush
  { bg: '#bcd0d4', a: '#7fa3ad', b: '#2c4a5e', ink: '#172a36' }, // morning
  { bg: '#585a2a', a: '#82833f', b: '#ecd08c', ink: '#f8f4df' }, // olive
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
export const wide = (s: string) => {
  const plain = s.normalize('NFD').replace(/[\u0300-\u036f]/g, '')
  let w = 0
  for (let i = 0; i < plain.length; i++) w += WIDTHS[plain.charCodeAt(i) - 32] || (plain.charCodeAt(i) < 0x2e80 ? 62 : 100)
  return w / 100
}

// A title is as large as its place asks for, unless a word in it would not
// fit there in one piece: then it is a little smaller. This says how wide
// the longest word is; how much room there is, styles.css knows.
export function tight(title: string): CSSProperties | undefined {
  const longest = Math.max(...title.split(/[\s-]+/).map(wide))
  return longest > 4.5 ? ({ '--longest': longest } as CSSProperties) : undefined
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
    // a lit screen
    title: 'below',
    draw: (t) => (
      <>
        <path d="M72 122l-18 44h8l18-44zM128 122l18 44h-8l-18-44z" fill={t.ink} opacity=".85" />
        <path d="M22 26h156v102H22z" fill={t.a} />
        <path d="M31 35h138v84H31z" fill={t.b} />
        <circle cx="136" cy="59" r="11" fill={t.bg} />
        <path d="M31 119V98c22-18 38-22 58-6s46 10 80-10v37z" fill={t.bg} />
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
    // a kite
    title: 'below',
    draw: (t) => (
      <>
        <path d="M112 14l46 54-68 76-34-90z" fill={t.a} />
        <path d="M112 14l46 54-50 5zM108 73l-18 71-34-90z" fill={t.b} />
        <path d="M90 144c-14 22-34-4-50 20" fill="none" stroke={t.ink} strokeWidth="3" />
        <path d="M66 142l10 14-15 3zM46 148l8 14-14 0z" fill={t.b} />
      </>
    ),
  },
  {
    // an umbrella
    title: 'below',
    draw: (t) => (
      <>
        <path d="M97 24h6v114a19 19 0 0 1-38 0h6a13 13 0 0 0 26 0z" fill={t.ink} opacity=".85" />
        <path d="M22 98c2-38 34-64 78-64s76 26 78 64c-10-10-28-10-39 0-10-10-28-10-39 0-11-10-29-10-39 0-11-10-29-10-39 0z" fill={t.a} />
        <path d="M61 98c2-34 16-56 39-64 23 8 37 30 39 64-10-10-28-10-39 0-11-10-29-10-39 0z" fill={t.b} />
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
        <g fill={t.bg}>
          <circle cx="100" cy="60" r="16" />
          <circle cx="134" cy="85" r="16" />
          <circle cx="121" cy="125" r="16" />
          <circle cx="79" cy="125" r="16" />
          <circle cx="66" cy="85" r="16" />
        </g>
        <circle cx="100" cy="96" r="7" fill={t.b} />
      </>
    ),
  },
]

// The drawing, the colours, which of the two lighter colours is the main
// one, and which way round it all is are chosen apart from each other.
// That makes some 800 covers, so two films side by side seldom look alike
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

const Drawn = memo(function Drawn({ title, year }: { title: string; year?: number }) {
  const { t, mirrored, title: where, draw } = choose(title, year)
  const { size, lines } = fit(title, 172, where === 'above' ? (year ? 118 : 138) : year ? 82 : 96)
  // Above the drawing the title hangs from the top; below, it stands on
  // the foot of the cover.
  const first = where === 'above' ? 18 + size * 0.86 : 274 - (year ? 20 : 0) - (lines.length - 1) * size * 1.08 - size * 0.12
  const last = first + (lines.length - 1) * size * 1.08
  return (
    <svg className="drawn" viewBox="0 0 200 300" preserveAspectRatio="xMidYMid slice" aria-hidden="true" focusable="false">
      <path d="M0 0h200v300H0z" fill={t.bg} />
      <g transform={mirrored}>{draw(t)}</g>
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

// A drawing is some fifteen shapes. In a library of a thousand films only
// the covers near the screen are drawn; the others wait, in their colour,
// until they come closer.
const waiting = new Map<Element, () => void>()
const nearby = new IntersectionObserver(
  (seen) =>
    seen.forEach((e) => {
      if (e.isIntersecting) waiting.get(e.target)?.()
    }),
  { rootMargin: '1000px 0px' },
)

function DrawnWhenNear({ title, year }: { title: string; year?: number }) {
  const [near, setNear] = useState(false)
  const place = useRef<HTMLSpanElement>(null)
  useEffect(() => {
    const el = place.current
    if (!el) return
    waiting.set(el, () => setNear(true))
    nearby.observe(el)
    return () => {
      waiting.delete(el)
      nearby.unobserve(el)
    }
  }, [near])
  return near ? <Drawn title={title} year={year} /> : <span ref={place} className="drawn" style={{ background: choose(title, year).t.bg }} />
}

// Cover is one film's or show's cover. has says whether the PC has a
// poster for it; if that turns out not to be so, or the picture is broken,
// the drawn cover takes its place. An eager one is there from the first
// moment; the others when they come near the screen.
export function Cover({
  id,
  title,
  year,
  has,
  eager,
  children,
}: {
  id: string
  title: string
  year?: number
  has: boolean
  eager?: boolean
  children?: ReactNode
}) {
  const [broken, setBroken] = useState('')
  const Drawing = eager ? Drawn : DrawnWhenNear
  return (
    <span className="cover" aria-hidden="true">
      {has && broken !== id ? (
        <img src={`/api/items/${id}/poster`} alt="" loading={eager ? undefined : 'lazy'} onError={() => setBroken(id)} />
      ) : (
        <Drawing title={title} year={year} />
      )}
      {children}
    </span>
  )
}
