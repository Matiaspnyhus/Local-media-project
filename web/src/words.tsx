// How films, episodes and lengths of time are put into words.
import { Fragment, type ReactNode } from 'react'
import { type Item } from './api'

export const NEEDS = 'Does not play on this device'

// formatTime is a place in a film, as a player's clock shows it: 1:19:43.
export function formatTime(ms: number): string {
  const s = Math.floor(ms / 1000)
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const sec = s % 60
  return (h ? h + ':' + String(m).padStart(2, '0') : String(m)) + ':' + String(sec).padStart(2, '0')
}

// formatLength is how long something lasts, as a person would say it.
export function formatLength(ms: number): string {
  const min = Math.round(ms / 60000)
  if (min < 1) return 'under a minute'
  const h = Math.floor(min / 60)
  const m = min % 60
  return h ? `${h} h${m ? ` ${m} min` : ''}` : `${m} min`
}

export function containerLabel(c: string): string {
  const names: Record<string, string> = { matroska: 'MKV', mpegts: 'TS', asf: 'WMV', mov: 'MOV' }
  return names[c] || c.toUpperCase()
}

export function episodeNumber(it: Item): string {
  return it.episodeEnd ? `Episodes ${it.episode}–${it.episodeEnd}` : `Episode ${it.episode}`
}

// The PC calls an episode "Episode 4" when nobody has told it a better name.
export const hasOwnTitle = (it: Item) => !/^Episodes? \d/.test(it.title)

// fullName is a film's name as the PC writes it above the player (Display in
// routes_library.go), for as long as the PC has not answered yet.
export function fullName(it: Item): string {
  if (it.kind !== 'episode') return it.year ? `${it.title} (${it.year})` : it.title
  return `${it.showTitle} · S${it.season} E${it.episode}${hasOwnTitle(it) ? ` · ${it.title}` : ''}`
}

export const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`

// facts puts together a line of small facts, leaving out what is not known,
// for something that has the class facts. Where the line is too long for its
// place it goes on below, never inside a fact (\u00a0 is a space that holds
// its two neighbours together), and a dot that would then stand at the
// beginning or the end of a line is not seen (styles.css). Read out, copied
// or searched for, it is one line with all its dots.
export const facts = (...parts: ReactNode[]): ReactNode =>
  parts.filter(Boolean).map((p, i) => {
    const fact = typeof p === 'string' ? p.replace(/ /g, '\u00a0') : p
    return i ? (
      <span className="fact" key={i}>
        {' · '}
        {fact}
      </span>
    ) : (
      <Fragment key={i}>{fact}</Fragment>
    )
  })

// timeLeft is how much of a started film is still to come, or nothing when
// its length is not known.
export const timeLeft = (it: Item) => (it.durationMs > it.positionMs ? `${formatLength(it.durationMs - it.positionMs)} left` : '')

// A word as long as this is the name of a file, or one of those that some
// languages make by joining several.
const WORDY = /\S{14}/
// Where such a word may go on in the next line although a browser sees no
// place for it: after a sign, before a capital letter, and between letters
// and figures. Christmas2019AtGrandmasHouse is then five words and not one.
const SEAMS = /([-_.,+&/)\]])(?=\S)|(\p{Ll})(?=\p{Lu})|(\p{L})(?=\p{Nd})|(\p{Nd})(?=\p{L})/gu
export const pieces = (word: string): string[] => (WORDY.test(word) ? word.replace(SEAMS, '$1$2$3$4\n').split('\n') : [word])

// shorten finds where a long title can stop: after a whole word, and before
// a comma or a dash that would then stand in front of the dots. In the name
// of a file it is after one of the words in it, and only where there is
// nothing but one long word, the word stops. most is how many letters there
// is room for; a few more are let through, rather than leave out one or two.
// A title that fits comes back whole, with nothing left.
export function shorten(title: string, most: number): [string, string] {
  const least = most / 2
  most = Math.floor(most * 1.1)
  if (title.length <= most) return [title, '']
  const last = (parts: string[]) => {
    let at = 0
    for (const part of parts) {
      if (at + part.length > most) break
      at += part.length
    }
    return at
  }
  let at = last(title.split(/(?=[\s-])/))
  if (at < least) at = last(title.split(/(?=\s)/).flatMap(pieces))
  if (at < least) {
    at = most
    while (at > 1 && /[\u0300-\u036f\u200d\ufe0f\udc00-\udfff]/.test(title[at])) at-- // not between a letter and its accent
  }
  const start = title.slice(0, at).replace(/[\s,;:_–—-]+$/, '')
  return start ? [start, title.slice(start.length)] : [title, '']
}

// seams is a title, or a part of one, with those places marked for the
// browser. Most titles have none, and come back as they are.
export function seams(title: string, from = 0, to = title.length): ReactNode {
  if (!WORDY.test(title)) return title.slice(from, to)
  let at = 0
  return title.split(/(?=\s)/).flatMap(pieces).map((piece) => {
    const start = at
    at += piece.length
    if (at <= from || start >= to) return null
    return (
      <Fragment key={start}>
        {title.slice(Math.max(start, from), Math.min(at, to))}
        {at <= to && at < title.length && !/[-\s]/.test(title[at - 1] + title[at]) && <wbr />}
      </Fragment>
    )
  })
}

// whole keeps the name of a format in one piece, E-AC-3 or DTS-HD: at its
// hyphens a browser would go on in the next line.
export const whole = (text: string): ReactNode =>
  text.split(/\b((?:[A-Z]+-)+[A-Z\d]+|\d+-bit)\b/).map((part, i) => (i % 2 ? <span className="whole" key={i}>{part}</span> : part))
