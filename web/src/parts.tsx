import { useState, type ReactNode } from 'react'
import type { Item, Show } from './api'

// The small pieces every page is made of: the mark, the signs, a poster or
// the cover drawn in its place, the scale that shows how far a film was
// watched, and the words for lengths and numbers.

// Mark is the app's sign: the strokes of a scale, shortening into the shape
// of a play button. One stroke is lit, like the needle of an instrument.
export function Mark() {
  return (
    <svg className="mark" viewBox="0 0 26 28" aria-hidden="true" focusable="false">
      <path className="mark-lit" d="M0 0h3.4v28H0z" />
      <path d="M5.6 3.3H9v21.4H5.6zM11.2 6.6h3.4v14.8h-3.4zM16.8 9.9h3.4v8.2h-3.4zM22.4 12.6h3.4v2.8h-3.4z" />
    </svg>
  )
}

const drawings = {
  search: 'M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14zM16 16l5 5',
  close: 'M6 6l12 12M18 6L6 18',
  check: 'M4.5 12.5l5 5 10-11',
  warn: 'M12 3.5L2.5 20h19zM12 10v4.5M12 17v.4',
  info: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 11v5.5M12 7.5v.4',
  folder: 'M3 6.5h6.5l2 2.5H21v10H3z',
  up: 'M12 20V5M5.5 11.5L12 5l6.5 6.5',
  open: 'M9 5l7 7-7 7',
  covers: 'M4 4h6.5v7H4zM13.5 4H20v7h-6.5zM4 14h6.5v6H4zM13.5 14H20v6h-6.5z',
  list: 'M4 6h16M4 12h16M4 18h16',
}
export function Sign({ of }: { of: keyof typeof drawings }) {
  return (
    <svg className="sign" viewBox="0 0 24 24" aria-hidden="true" focusable="false">
      <path d={drawings[of]} />
    </svg>
  )
}
export function PlaySign() {
  return (
    <svg className="sign solid" viewBox="0 0 24 24" aria-hidden="true" focusable="false">
      <path d="M7 4.5v15l12-7.5z" />
    </svg>
  )
}

// Say is a message in one of three kinds: news, something that wants
// attention, and something that went wrong. The sign and the words tell
// them apart, not the colour alone.
export function Say({ kind, role, id, children }: { kind: 'info' | 'warn' | 'bad'; role?: 'alert' | 'status'; id?: string; children: ReactNode }) {
  return (
    <div className={'say ' + kind} role={role} data-testid={id}>
      <Sign of={kind === 'info' ? 'info' : 'warn'} />
      <div>{children}</div>
    </div>
  )
}

// --- posters and covers ---------------------------------------------------

export function hash(s: string): number {
  let h = 7
  for (let i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) >>> 0
  return h
}

// How wide a word is set in bold, in parts of the type size: an estimate on
// the generous side, because the typeface differs from device to device.
function widthOf(s: string): number {
  let w = 0
  for (const c of s) w += /[mwMW@—]/.test(c) ? 0.92 : /[iljtfrI.,:;'!|()\- ]/.test(c) ? 0.38 : /[A-Z&]/.test(c) ? 0.72 : 0.61
  return w
}

// setTitle breaks a title into lines for a cover 100 wide and 150 high, in
// the largest of a few sizes that fits.
function setTitle(title: string): { size: number; lines: string[] } {
  const words = title.split(/\s+/).filter(Boolean)
  const sizes = [19, 16, 13.5, 11.5, 9.5]
  for (const size of sizes) {
    const room = 84 / size
    const lines: string[] = []
    let line = ''
    for (const w of words) {
      if (line && widthOf(line + ' ' + w) > room) {
        lines.push(line)
        line = w
      } else line = line ? line + ' ' + w : w
    }
    if (line) lines.push(line)
    const fits = lines.every((l) => widthOf(l) <= room) && lines.length * size * 1.14 <= 96
    if (fits) return { size, lines }
    if (size === sizes[sizes.length - 1]) {
      const most = Math.floor(96 / (size * 1.14))
      const chars = Math.floor(room / 0.65)
      const cut = lines.slice(0, most).map((l) => (widthOf(l) > room ? l.slice(0, chars) + '…' : l))
      if (lines.length > most) cut[most - 1] = cut[most - 1].slice(0, chars) + '…'
      return { size, lines: cut }
    }
  }
  return { size: 12, lines: [title] }
}

const TONES = 8

// Cover is what a film without a poster looks like: its title, set large on
// a quiet colour that always stays the same for that title, above the scale
// that is the app's own sign. It is drawn, so it is as sharp at the size of
// a thumbnail as on a TV.
function Cover({ title, year }: { title: string; year?: number }) {
  const { size, lines } = setTitle(title)
  const h = hash(title)
  const needle = 3 + (h % 17)
  const ticks = []
  for (let i = 0; i <= 20; i++) ticks.push(`M${8 + i * 4.2} 142v${i % 5 === 0 ? -9 : -5}`)
  return (
    <svg className={'cover tone' + ((h >>> 4) % TONES)} viewBox="0 0 100 150" preserveAspectRatio="xMidYMid slice" focusable="false">
      <rect className="ground" width="100" height="150" />
      <text className="cover-title" fontSize={size}>
        {lines.map((l, i) => (
          <tspan key={i} x="8" y={11 + size * 0.76 + i * size * 1.14}>
            {l}
          </tspan>
        ))}
      </text>
      {!!year && (
        <text className="cover-year" x="8" y="121" fontSize="9">
          {year}
        </text>
      )}
      <path className="ticks" d={ticks.join('')} />
      <path className="needle" d={`M${8 + needle * 4.2} 142v-15`} />
    </svg>
  )
}

// Poster is a 2:3 picture, or the cover when there is none or it does not
// arrive. The title always stands beside it in words, so it is not read out.
export function Poster({ id, has, title, year }: { id: string; has: boolean; title: string; year?: number }) {
  const [failed, setFailed] = useState(false)
  return (
    <span className="poster" aria-hidden="true">
      {has && !failed ? (
        <img src={`/api/items/${id}/poster`} alt="" loading="lazy" onError={() => setFailed(true)} />
      ) : (
        <Cover title={title} year={year} />
      )}
    </span>
  )
}

// --- how far something was watched ----------------------------------------

// Track shows how far a film was watched, against a scale with a mark for
// every half hour. "Stopped at" always says the same in words beside it.
export function Track({ it }: { it: Item }) {
  if (it.positionMs <= 0 || it.durationMs <= 0 || it.played) return null
  const at = Math.min(100, (it.positionMs / it.durationMs) * 100)
  const half = (30 * 60000 * 100) / it.durationMs
  const marks = []
  for (let x = half; x < 99; x += half) marks.push(x)
  return (
    <span className="track" aria-hidden="true">
      <span className="track-done" style={{ width: at + '%' }} />
      {marks.slice(0, 12).map((x) => (
        <i key={x} style={{ left: x + '%' }} />
      ))}
    </span>
  )
}

// Tally shows a show's episodes as strokes, the watched ones lit.
export function Tally({ of }: { of: boolean[] }) {
  if (of.length < 2 || of.length > 60) return null
  return (
    <span className="tally" aria-hidden="true">
      {of.map((seen, i) => (
        <i key={i} className={seen ? 'lit' : ''} />
      ))}
    </span>
  )
}
export const tallyOf = (sh: Show) => Array.from({ length: sh.episodes }, (_, i) => i < sh.watched)

// --- words ----------------------------------------------------------------

export function formatTime(ms: number): string {
  const s = Math.floor(ms / 1000)
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const sec = s % 60
  return (h ? h + ':' + String(m).padStart(2, '0') : String(m)) + ':' + String(sec).padStart(2, '0')
}

// lengthInWords is how long a film lasts, the way a person says it.
export function lengthInWords(ms: number): string {
  if (ms <= 0) return ''
  const all = Math.max(1, Math.round(ms / 60000))
  const h = Math.floor(all / 60)
  const m = all % 60
  return [h ? `${h} h` : '', m ? `${m} min` : ''].filter(Boolean).join(' ')
}

export function containerLabel(c: string): string {
  const names: Record<string, string> = { matroska: 'MKV', mpegts: 'TS', asf: 'WMV', mov: 'MOV' }
  return names[c] || c.toUpperCase()
}

export const NEEDS = 'Does not play on this device'

export const episodeNumber = (it: Item) => (it.episodeEnd ? `Episodes ${it.episode}–${it.episodeEnd}` : `Episode ${it.episode}`)
// A file that says nothing about its episode is called after its number.
export const untitled = (it: Item) => /^Episodes? \d/.test(it.title)
export const episodesInWords = (n: number) => `${n} ${n === 1 ? 'episode' : 'episodes'}`

// Name is what a film or an episode is called in a list. An episode's show
// stands on a line of its own; in the text the two are one phrase, "Show ·
// Season 1 · Episode 2", which is also how it is read out.
export function Name({ it, query }: { it: Item; query?: string }) {
  if (it.kind !== 'episode') return <Hit text={it.title} query={query} />
  return (
    <>
      <Hit text={it.showTitle || ''} query={query} />
      <span className="sep"> · </span>
      <span className="which">
        Season {it.season} · {episodeNumber(it)}
      </span>
    </>
  )
}

// Hit underlines the beginnings of words that were searched for.
export function Hit({ text, query }: { text: string; query?: string }) {
  const words = (query || '').trim().split(/\s+/).filter(Boolean)
  if (!words.length) return <>{text}</>
  const safe = words.map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|')
  const out: ReactNode[] = []
  let from = 0
  text.replace(new RegExp(`(^|[\\s\\-'"(])(${safe})`, 'gi'), (all: string, lead: string, word: string, at: number) => {
    const start = at + lead.length
    if (start < from) return all
    out.push(text.slice(from, start), <mark key={start}>{word}</mark>)
    from = start + word.length
    return all
  })
  out.push(text.slice(from))
  return <>{out}</>
}

// --- remembering ----------------------------------------------------------

type Kept = 'sessionStorage' | 'localStorage'
export function recall(where: Kept, key: string): string | null {
  try {
    return window[where].getItem('lm.' + key)
  } catch {
    return null
  }
}
export function keep(where: Kept, key: string, value: string) {
  try {
    window[where].setItem('lm.' + key, value)
  } catch {
    /* private mode: it is simply not remembered */
  }
}
