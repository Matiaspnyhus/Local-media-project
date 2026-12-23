// What the page has to tell about something that was just pressed, and where
// the keyboard goes when the button it was on is no longer there.
import { useCallback, useLayoutEffect, useRef, useState, type FocusEvent, type ReactNode } from 'react'

// useMessage is one message at a time, and the box it stands in. The box is
// on the page all the time, because a screen reader listens only to one it
// knows already; and the same words said twice are put there anew, or the
// second time would not be heard.
export function useMessage(): [msg: string, say: (words: string) => void, box: ReactNode] {
  const [msg, setMsg] = useState({ words: '', n: 0 })
  const say = useCallback((words: string) => setMsg((was) => ({ words, n: was.n + 1 })), [])
  return [
    msg.words,
    say,
    <div role="status" key="said">
      {msg.words && (
        <p className="say" key={msg.n}>
          {msg.words}
        </p>
      )}
    </div>,
  ]
}

// useHeld looks after the keyboard in a part of the page whose buttons come
// and go: pressing one may be what takes it away. The keyboard would then be
// on nothing at all. It goes to the heading of that part instead.
// (React tells of a button that loses the keyboard, but not of one that is
// taken off the page with it. So "inside" is still true then.)
export function useHeld() {
  const inside = useRef(false)
  const heading = useRef<HTMLHeadingElement>(null)
  useLayoutEffect(() => {
    if (inside.current && (!document.activeElement || document.activeElement === document.body)) heading.current?.focus({ preventScroll: true })
  })
  const part = {
    onFocus: () => {
      inside.current = true
    },
    onBlur: (e: FocusEvent) => {
      inside.current = !!e.relatedTarget && e.currentTarget.contains(e.relatedTarget)
    },
  }
  return { part, heading: { ref: heading, tabIndex: -1 } as const }
}
