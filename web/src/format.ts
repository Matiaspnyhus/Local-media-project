import type { Item } from './api'

export function formatTime(ms: number): string {
  const s = Math.floor(ms / 1000)
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const sec = s % 60
  return (h ? h + ':' + String(m).padStart(2, '0') : String(m)) + ':' + String(sec).padStart(2, '0')
}

// inWords says a length the way people do: "1 h 57 min".
export function inWords(ms: number): string {
  const min = Math.round(ms / 60000)
  if (min < 1) return 'under a minute'
  const h = Math.floor(min / 60)
  if (!h) return `${min} min`
  return min % 60 ? `${h} h ${min % 60} min` : `${h} h`
}

export function containerLabel(c: string): string {
  const names: Record<string, string> = { matroska: 'MKV', mpegts: 'TS', asf: 'WMV', mov: 'MOV' }
  return names[c] || c.toUpperCase()
}

export const NEEDS = 'Does not play on this device'

export const episodeNumber = (it: Item) => (it.episodeEnd ? `Episodes ${it.episode}–${it.episodeEnd}` : `Episode ${it.episode}`)

// An episode's own name, when it has one beyond its number.
export const episodeName = (it: Item) => (/^Episodes? \d/.test(it.title) ? '' : it.title)

export const partWatched = (it: Item) => !it.played && it.positionMs > 0

export const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`

// firstLetter is where a film stands in the alphabet, which the PC sorts
// without "The", "A" and "An". Anything but a letter goes under "#".
export function firstLetter(title: string): string {
  const c = title.trim().toLowerCase().replace(/^(the|an|a)\s+/, '').charAt(0)
  const plain = c.normalize('NFD').charAt(0).toUpperCase()
  return /[A-Z]/.test(plain) ? plain : c.toUpperCase() !== c ? c.toUpperCase() : '#'
}

export function remembered(key: string): string | null {
  try {
    return window.sessionStorage.getItem('lm.' + key)
  } catch {
    return null
  }
}
export function remember(key: string, value: string) {
  try {
    window.sessionStorage.setItem('lm.' + key, value)
  } catch {
    /* private mode: it is simply not remembered */
  }
}
