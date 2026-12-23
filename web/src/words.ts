// How films, episodes and lengths of time are put into words.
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

// facts puts together a line of small facts, leaving out what is not known.
// Where the line is too long for its place it breaks after a dot, never
// inside a fact: \u00a0 is a space that holds its two neighbours together.
export const facts = (...parts: (string | number | false | undefined | null)[]) =>
  parts
    .filter(Boolean)
    .map((p) => String(p).replace(/ /g, '\u00a0'))
    .join('\u00a0· ')

// timeLeft is how much of a started film is still to come, or nothing when
// its length is not known.
export const timeLeft = (it: Item) => (it.durationMs > it.positionMs ? `${formatLength(it.durationMs - it.positionMs)} left` : '')

// shorten finds where a long title can stop: after a whole word, never in
// the middle of one. A title that fits comes back whole, with nothing left.
export function shorten(title: string, most: number): [string, string] {
  if (title.length <= most) return [title, '']
  const at = title.lastIndexOf(' ', most)
  return at > 0 ? [title.slice(0, at), title.slice(at)] : [title, '']
}
