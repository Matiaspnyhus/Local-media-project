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

export const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`

// facts puts together a line of small facts, leaving out what is not known.
export const facts = (...parts: (string | number | false | undefined | null)[]) => parts.filter(Boolean).join(' · ')
