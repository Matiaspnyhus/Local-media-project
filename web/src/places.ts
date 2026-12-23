import { useLayoutEffect, type RefObject } from 'react'
import { remember, remembered } from './format'

// Every page the viewer goes through has a number of its own in the
// browser's history. With it go two things: how far down the page was, and
// which film or episode was opened from there. Coming back puts both right,
// so that the hunt through a long list does not start over.

export const visitNow = (): string => (window.history.state && window.history.state.visit) || 'first'

export const newVisit = (): string => Math.random().toString(36).slice(2, 10)

export function leavePlace(visit: string, opened: string) {
  remember('at.' + visit, `${Math.round(window.scrollY)} ${opened}`)
}

// useReturn acts once for each visit, when what the page shows has arrived.
// A page seen before is put back as it was; a new one starts at the top,
// with the keyboard on its heading if there is one to take it.
export function useReturn(visit: string, ready: boolean, heading?: RefObject<HTMLElement | null>) {
  useLayoutEffect(() => {
    if (!ready) return
    const was = remembered('at.' + visit)
    if (!was) {
      window.scrollTo(0, 0)
      heading?.current?.focus({ preventScroll: true })
      return
    }
    const cut = was.indexOf(' ')
    const key = was.slice(cut + 1)
    let el: HTMLElement | null = null
    if (key) {
      const id = key.slice(key.indexOf(':') + 1)
      el = document.querySelector<HTMLElement>(`[data-key="${key}"]`) || document.querySelector<HTMLElement>(`[data-key$=":${id}"]`)
    }
    if (el) el.focus({ preventScroll: true })
    else heading?.current?.focus({ preventScroll: true })
    window.scrollTo(0, Number(was.slice(0, cut)))
  }, [visit, ready])
}
