import type { Item } from './api'

// formatTime is a place in a film: "47:49", "1:19:43".
export function formatTime(ms: number): string {
  const s = Math.floor(ms / 1000)
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const sec = s % 60
  return (h ? h + ':' + String(m).padStart(2, '0') : String(m)) + ':' + String(sec).padStart(2, '0')
}

// formatLength is how long something takes: "1 h 59 min". It is worded
// differently from a place in a film so that the two are not mistaken for
// each other.
export function formatLength(ms: number): string {
  const min = Math.floor(ms / 60000)
  if (min < 1) return 'under a minute'
  const h = Math.floor(min / 60)
  return [h ? `${h} h` : '', min % 60 ? `${min % 60} min` : ''].filter(Boolean).join(' ')
}

export function containerLabel(c: string): string {
  const names: Record<string, string> = { matroska: 'MKV', mpegts: 'TS', asf: 'WMV', mov: 'MOV' }
  return names[c] || c.toUpperCase()
}

export const episodeNumber = (it: Item) =>
  it.episodeEnd ? `Episodes ${it.episode}–${it.episodeEnd}` : `Episode ${it.episode}`

// episodeTitle is the episode's own name, or '' when only its number is known.
export const episodeTitle = (it: Item) => (/^Episodes? \d/.test(it.title) ? '' : it.title)
