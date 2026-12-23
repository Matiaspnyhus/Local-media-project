// What the page keeps in mind between one screen and the next, so that
// coming back to the shelf is coming back to the same place on it: the
// lists, how far down the page was, which film was opened, what was
// searched for. Nothing here outlives the page, or the sign-in.
import { useLayoutEffect, type RefObject } from 'react'
import { type Home, type Item, type Show } from './api'

export type Tab = 'films' | 'shows'
interface Kept {
  home: Home | null
  movies: Item[] | null
  shows: Show[] | null
  query: string
  found: { q: string; items: Item[]; shows: Show[] } | null // what the PC had to say to that
  lists: Partial<Record<Tab, { id: string; below: number }>> // how far down each list was left (see pickTab)
  items: Map<string, Item> // every film and episode seen so far
  places: Record<string, { y: number; key: string }>
}
const nothing = (): Kept => ({ home: null, movies: null, shows: null, query: '', found: null, lists: {}, items: new Map(), places: {} })

export let kept = nothing()
export function forget() {
  kept = nothing()
}
export const meet = (items: Item[]) => items.forEach((it) => kept.items.set(it.id, it))

// renew takes the PC's newest answer, but keeps everything in it that is as
// it was: each film that has not changed, and the whole list if none has.
// What is drawn from them then stays as it is. Otherwise a thousand covers
// would be drawn again each time the page asks.
export function renew<T extends { id: string }>(old: T[] | null, now: T[]): T[] {
  if (!old) return now
  const known = new Map(old.map((x) => [x.id, x]))
  const list = now.map((x) => {
    const was = known.get(x.id)
    return was && JSON.stringify(was) === JSON.stringify(x) ? was : x
  })
  return list.length === old.length && list.every((x, i) => x === old[i]) ? old : list
}

let moved = false // a screen has been left for another since the page was loaded
export const moving = () => {
  moved = true
}

// leavePlace is called when something on this screen is opened. The key is
// the data-key of the button that was pressed.
export function leavePlace(key: string) {
  kept.places[window.location.pathname] = { y: window.scrollY, key }
}
// placeLeft is that key again, for whoever is about to draw the screen.
export const placeLeft = () => kept.places[window.location.pathname]?.key

// useArrive puts the keyboard, and the page, where they belong once a
// screen has something on it: back on the film that was opened from here,
// or at the screen's own heading. Without it both would be left at the
// very beginning, and a screen reader would say nothing at all.
export function useArrive(ready: boolean, heading: RefObject<HTMLElement | null>, title: string) {
  useLayoutEffect(() => {
    if (!ready || !moved) return
    const path = window.location.pathname
    const place = kept.places[path]
    delete kept.places[path]
    if (place) {
      window.scrollTo(0, place.y)
      const film = find(place.key)
      if (film) {
        film.focus({ preventScroll: true })
        film.scrollIntoView({ block: 'nearest' })
        return
      }
    } else window.scrollTo(0, 0)
    heading.current?.focus({ preventScroll: true })
  }, [ready, heading])
  useLayoutEffect(() => {
    document.title = title ? `${title} – Local Media` : 'Local Media'
  }, [title])
}

// slideTo moves a row that can be pushed sideways (the begun films on a
// phone) until one of the things on it stands where the row begins. The page
// itself stays where it is.
export function slideTo(film: Element) {
  const place = film.closest('li')
  const row = place?.parentElement
  if (!place || !row || row.scrollWidth <= row.clientWidth) return
  const begins = row.firstElementChild!.getBoundingClientRect().left + row.scrollLeft
  row.scrollLeft += place.getBoundingClientRect().left - begins
}

// The page is still while something above what is seen comes or goes: most
// browsers see to that themselves, but Safari only does from version 27.
const HOLDS = typeof CSS !== 'undefined' && CSS.supports('overflow-anchor', 'auto')

// redraw puts the PC's newest lists on the page (draw does it, at once) and
// keeps the reader's place there. A film that was watched a moment ago moves
// to the front of its row, or leaves it. The keyboard goes with it, the row
// slides to where it now stands, and nothing else moves.
export function redraw(draw: () => void, heading: RefObject<HTMLElement | null>) {
  const on = document.activeElement
  const key = on?.getAttribute('data-key')
  const at = (e: Element | null | undefined) => {
    const li = e?.closest('li')
    return li ? Array.prototype.indexOf.call(li.parentElement!.children, li) : -1
  }
  const place = at(on)
  // What is seen uppermost, of the things that stay on the page: a heading
  // over the begun films, or a film in the long list.
  let mark: Element | undefined
  if (!HOLDS && window.scrollY > 0) {
    mark = Array.from(document.querySelectorAll('.now h2')).find((e) => e.getBoundingClientRect().top >= 0)
    const films = document.querySelector('.switch-bar ~ ul')?.children
    if (!mark && films) mark = films[firstBelow(films, -1)]
  }
  const top = mark && mark.getBoundingClientRect().top

  draw()

  if (mark && mark.isConnected) window.scrollBy(0, mark.getBoundingClientRect().top - top!)
  if (!key) return
  let film = find(key)
  if (document.activeElement === document.body) {
    // Not where it was: then in another row, or the next episode of the
    // same show, or else whatever comes first now.
    const [, id] = key.split(':')
    film = film || find(`continue:${id}`) || find(`next:${id}`) || next(kept.items.get(id)?.showId) || document.querySelector<HTMLElement>('.now .film')
    ;(film || heading.current)?.focus({ preventScroll: true })
  } else if (at(film) === place) return
  if (film) slideTo(film)
}

function find(key: string): HTMLElement | null {
  const all = document.querySelectorAll<HTMLElement>('[data-key]')
  for (let i = 0; i < all.length; i++) if (all[i].getAttribute('data-key') === key) return all[i]
  return null
}

function next(showId?: string): HTMLElement | null {
  if (!showId || !kept.home) return null
  const same = (it: Item) => it.showId === showId
  const begun = kept.home.continue.find(same)
  const after = kept.home.nextUp.find(same)
  return begun ? find(`continue:${begun.id}`) : after ? find(`next:${after.id}`) : null
}

// Things in rows, from the top of the page to its end. firstBelow is the
// first of them that begins below a line across the window.
export function firstBelow(rows: HTMLCollection, line: number): number {
  let from = 0
  let to = rows.length
  while (from < to) {
    const middle = (from + to) >> 1
    if (rows[middle].getBoundingClientRect().top > line) to = middle
    else from = middle + 1
  }
  return from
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
