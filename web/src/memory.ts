import type { Home, Item, Show } from './api'

// What the library page last showed, kept while the page is open. Coming
// back from a film then finds the same place in the list, the same search
// and the same film under the keyboard, at once, while fresh lists are on
// their way.
interface Memory {
  home: Home | null
  movies: Item[] | null
  shows: Show[] | null
  query: string
  found: { items: Item[]; shows: Show[] } | null
  scroll: number
  opened: string // which button was pressed to leave the library
}

const blank = (): Memory => ({ home: null, movies: null, shows: null, query: '', found: null, scroll: 0, opened: '' })

export let memory = blank()

// Another person may sign in next: nothing of this one's is kept.
export const forget = () => {
  memory = blank()
}

// knownItem finds a film or episode among the lists already fetched.
export function knownItem(id: string): Item | undefined {
  const { home, movies, found } = memory
  for (const list of [movies, home?.continue, home?.nextUp, found?.items]) {
    const it = list?.find((x) => x.id === id)
    if (it) return it
  }
  return undefined
}

export function sessionStorageGet(key: string): string | null {
  try {
    return window.sessionStorage.getItem('lm.' + key)
  } catch {
    return null
  }
}
export function sessionStorageSet(key: string, value: string) {
  try {
    window.sessionStorage.setItem('lm.' + key, value)
  } catch {
    /* private mode: the tab is simply not remembered */
  }
}
