// What the page keeps in mind between one screen and the next, so that
// coming back to the shelf is coming back to the same place on it: the
// lists, how far down the page was, which film was opened, what was
// searched for. Nothing here outlives the page, or the sign-in.
import { useLayoutEffect, type RefObject } from 'react'
import { type Home, type Item, type Show } from './api'

interface Kept {
  home: Home | null
  movies: Item[] | null
  shows: Show[] | null
  query: string
  items: Map<string, Item> // every film and episode seen so far
  places: Record<string, { y: number; key: string }>
}
const nothing = (): Kept => ({ home: null, movies: null, shows: null, query: '', items: new Map(), places: {} })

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
      const all = document.querySelectorAll<HTMLElement>('[data-key]')
      for (let i = 0; i < all.length; i++)
        if (all[i].getAttribute('data-key') === place.key) {
          all[i].focus({ preventScroll: true })
          all[i].scrollIntoView({ block: 'nearest' })
          return
        }
    } else window.scrollTo(0, 0)
    heading.current?.focus({ preventScroll: true })
  }, [ready, heading])
  useLayoutEffect(() => {
    document.title = title ? `${title} – Local Media` : 'Local Media'
  }, [title])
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
