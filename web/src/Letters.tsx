// Letters to jump to in a long collection. They are one stop of the
// keyboard; the arrow keys go from one letter to the next.
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactNode, type RefObject } from 'react'
import { createPortal } from 'react-dom'
import { firstBelow } from './memory'
import { type WallHandle } from './Wall'

export const LETTERS_FROM = 40 // in a smaller collection everything is close by

const SIGNS = '#'
const OTHERS = '…'

// letterOf is where a title stands on the shelf, by the PC's own order
// (sortTitle in internal/library/library.go): The, A and An at its beginning
// do not count, figures and signs come before A, and a letter that English
// does not have, like É or Ø, comes after Z and not beside E or O. What is
// written in none of the alphabets of Europe has one place, the last.
export function letterOf(title: string): string {
  const name = title.trim().toLowerCase().replace(/^(the|a|an) (?=.)/, '')
  const first = name.codePointAt(0) || 0
  return first < 97 ? SIGNS : first < 0x590 ? String.fromCodePoint(first).toUpperCase() : OTHERS
}

export interface Start {
  letter: string
  index: number // of the first film that begins with it
}
export function letterStarts(items: { title: string }[]): Start[] {
  const seen = new Set<string>()
  const all: Start[] = []
  items.forEach((it, index) => {
    const letter = letterOf(it.title)
    if (!seen.has(letter)) all.push({ letter, index })
    seen.add(letter)
  })
  return all
}

// Letters is all of them in a row, where the window is wide enough for
// that. Elsewhere it is one button, which brings them up from the lower
// edge of the screen, large enough for a thumb and within its reach.
export function Letters({ starts, wall, row }: { starts: Start[]; wall: RefObject<WallHandle | null>; row: boolean }) {
  const frame = useRef<HTMLDivElement>(null)
  const opener = useRef<HTMLButtonElement>(null)
  const [open, setOpen] = useState(false)
  const [here, jump] = useHere(starts, wall, frame)
  const plates = (
    <Plates
      starts={starts}
      here={here}
      onPick={(i) => {
        setOpen(false)
        jump(i)
      }}
    />
  )
  return (
    <div className={row ? 'letters' : 'letters-opener'} ref={frame}>
      {row ? (
        plates
      ) : (
        <button ref={opener} aria-label="A–Z: jump to a letter" aria-haspopup="dialog" aria-expanded={open} onClick={() => setOpen(true)}>
          A–Z
        </button>
      )}
      {!row && open && (
        <Sheet
          onClose={() => {
            setOpen(false)
            opener.current?.focus({ preventScroll: true })
          }}
        >
          {plates}
        </Sheet>
      )}
    </div>
  )
}

// useHere follows which letter the uppermost row of films has come to (none
// before the first row has reached the bar), and leads to another one: the
// first film of that letter, with the page and the keyboard on it.
function useHere(starts: Start[], wall: RefObject<WallHandle | null>, bar: RefObject<HTMLElement | null>): [number, (i: number) => void] {
  const [here, setHere] = useState(-1)
  const jumped = useRef(-1)
  useEffect(() => {
    const look = () => {
      // The letter that was asked for is the right one until the page is
      // moved, even if its first film stands in the middle of a row.
      if (window.scrollY === jumped.current) return
      jumped.current = -1
      const films = wall.current?.films()
      if (!films || !bar.current) return
      const under = bar.current.getBoundingClientRect().bottom
      const last = firstBelow(films, under) && firstBelow(films, under + 40) - 1
      const first = last ? firstBelow(films, films[last].getBoundingClientRect().top - 1) : -1
      setHere(starts.filter((s) => s.index <= first).length - 1)
    }
    look()
    window.addEventListener('scroll', look, { passive: true })
    return () => window.removeEventListener('scroll', look)
  }, [starts, wall, bar])
  const jump = useCallback(
    (i: number) => {
      const film = wall.current?.film(starts[i].index)?.querySelector('button')
      if (!film) return
      film.focus({ preventScroll: true })
      film.scrollIntoView({ block: 'start' })
      jumped.current = window.scrollY
      setHere(i)
      // Going back from there with Shift and Tab leads to the same letter again
      // (or the button A–Z), and not through the hundreds of films in between.
      const back = (e: globalThis.KeyboardEvent) => {
        if (e.key !== 'Tab' || !e.shiftKey) return
        e.preventDefault()
        const plates = bar.current?.querySelectorAll('button')
        plates?.[plates.length > 1 ? i : 0].focus({ preventScroll: true })
      }
      film.addEventListener('keydown', back)
      film.addEventListener('blur', () => film.removeEventListener('keydown', back), { once: true })
    },
    [starts, wall, bar],
  )
  return [here, jump]
}

const NAMES: Record<string, string> = { [SIGNS]: 'Numbers and signs', [OTHERS]: 'Other alphabets' }

function Plates({ starts, here, onPick }: { starts: Start[]; here: number; onPick: (i: number) => void }) {
  const group = useRef<HTMLDivElement>(null)
  // The one that Tab leads to: where the page is, or the last one used.
  const [stop, setStop] = useState(Math.max(0, here))
  useEffect(() => {
    if (!group.current?.contains(document.activeElement)) setStop(Math.max(0, here))
  }, [here])

  const move = (e: KeyboardEvent) => {
    const all = Array.from(group.current?.children || []) as HTMLElement[]
    const at = all.indexOf(document.activeElement as HTMLElement)
    if (at < 0 || e.ctrlKey || e.altKey || e.metaKey) return
    const to =
      e.key === 'ArrowRight' ? at + 1
      : e.key === 'ArrowLeft' ? at - 1
      : e.key === 'Home' ? 0
      : e.key === 'End' ? all.length - 1
      : e.key === 'ArrowDown' ? inNextRow(all, at, 1)
      : e.key === 'ArrowUp' ? inNextRow(all, at, -1)
      : -1
    if (!all[to]) return
    e.preventDefault()
    all[to].focus()
  }
  return (
    <div className="plates" role="toolbar" aria-label="Jump to a letter" ref={group} onKeyDown={move}>
      {starts.map((s, i) => (
        <button
          key={s.letter}
          tabIndex={i === stop ? 0 : -1}
          aria-label={NAMES[s.letter]}
          aria-current={i === here || undefined}
          onFocus={() => setStop(i)}
          onClick={() => onPick(i)}
        >
          {s.letter}
        </button>
      ))}
    </div>
  )
}

// inNextRow finds the letter above or below another, when they stand in
// more than one row.
function inNextRow(all: HTMLElement[], at: number, way: 1 | -1): number {
  const from = all[at].getBoundingClientRect()
  let best = -1
  let least = Infinity
  all.forEach((el, i) => {
    const r = el.getBoundingClientRect()
    const rows = (r.top - from.top) * way
    const far = rows * 100 + Math.abs(r.left - from.left)
    if (rows > from.height / 2 && far < least) {
      best = i
      least = far
    }
  })
  return best
}

// Sheet lies over the page at its lower edge until something on it is
// chosen, or it is put away again: with Close, with Escape, or by touching
// the page above it.
function Sheet({ onClose, children }: { onClose: () => void; children: ReactNode }) {
  const sheet = useRef<HTMLDivElement>(null)
  const close = useRef<HTMLButtonElement>(null)
  const plate = () => sheet.current?.querySelector<HTMLElement>('.plates [tabindex="0"]')
  useEffect(() => plate()?.focus({ preventScroll: true }), [])
  // The page behind it stays where it is, or whoever puts the sheet away
  // again would have lost their place. (Its scroll bar goes for that time,
  // and leaves its room behind.)
  useLayoutEffect(() => {
    const page = document.documentElement
    const bar = window.innerWidth - page.clientWidth
    page.style.overflow = 'hidden'
    if (bar > 0) page.style.paddingRight = `${bar}px`
    return () => {
      page.style.overflow = ''
      page.style.paddingRight = ''
    }
  }, [])
  const keys = (e: KeyboardEvent) => {
    if (e.key === 'Escape') {
      e.preventDefault() // it is not for a drawer behind the sheet as well
      onClose()
    }
    if (e.key !== 'Tab') return
    // The keyboard stays on the sheet, which has two stops.
    e.preventDefault()
    ;(document.activeElement === close.current ? plate() : close.current)?.focus()
  }
  return createPortal(
    <>
      <div className="behind" onClick={onClose} />
      <div className="sheet" role="dialog" aria-modal="true" aria-labelledby="sheet-title" tabIndex={-1} ref={sheet} onKeyDown={keys}>
        <div className="sheet-head">
          <h2 id="sheet-title">Jump to a letter</h2>
          <button ref={close} onClick={onClose}>
            Close
          </button>
        </div>
        {children}
      </div>
    </>,
    document.body,
  )
}
