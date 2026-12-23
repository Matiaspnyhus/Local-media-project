// A wall of covers: a list that may be a thousand films long. Two things
// keep it light on a slow device. What is far from the screen has no
// pictures on it (see Cover), and of a long list the first films are there
// at once and the rest a moment later.
//
// The films are looked after in stretches of two dozen, so that a stretch
// coming near is one change to the page, and not twenty-four.
import { memo, startTransition, useEffect, useImperativeHandle, useMemo, useRef, useState, type ReactNode, type Ref } from 'react'
import { flushSync } from 'react-dom'
import { Near } from './covers'
import { placeLeft } from './memory'

const STRETCH = 24
const AT_ONCE = 3 // stretches that are there from the first moment
const EACH_TIME = 8 // and how many follow at a time
const NEAR = 1000 // from this many px beyond the screen a cover is drawn
const FAR = 4000 // and from this many it is an empty sheet again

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

export interface WallHandle {
  films: () => HTMLCollection | undefined // those that are there so far
  film: (index: number) => Element | undefined // any one, which is put there first if it is still to come
}

interface Props<T> {
  items: T[]
  className: string
  from: string // what the data-key of everything on this wall begins with
  draw: (item: T, index: number) => ReactNode // one <li>; stays the same function while nothing about it changes
  handle?: Ref<WallHandle>
}

export function Wall<T extends { id: string }>({ items, className, from, draw, handle }: Props<T>) {
  const list = useRef<HTMLUListElement>(null)
  const stretches = useMemo(() => {
    const all: { start: number; items: T[] }[] = []
    for (let start = 0; start < items.length; start += STRETCH) all.push({ start, items: items.slice(start, start + STRETCH) })
    return all
  }, [items])

  // Who comes back from a film finds it where it was: everything above it is
  // there at once, and enough below it.
  const [back] = useState(() => {
    const key = placeLeft()
    return key ? Math.max(0, Math.floor(items.findIndex((it) => `${from}:${it.id}` === key) / STRETCH)) : 0
  })
  const [there, setThere] = useState(back + AT_ONCE)
  useEffect(() => {
    if (there >= stretches.length) return
    const t = window.setTimeout(() => startTransition(() => setThere(there + EACH_TIME)), 0)
    return () => window.clearTimeout(t)
  }, [there, stretches.length])

  // Which stretches have their pictures: from the first to the last of
  // these. What is on the screen gets them at once. What is only near it gets
  // them a stretch at a time, one for each picture the screen shows, so that
  // the page keeps up with the hand that is moving it.
  const [near, setNear] = useState<[number, number]>([back - 1, back + 1])
  const now = useRef(near)
  useEffect(() => {
    let frame = 0
    const look = () => {
      frame = 0
      const films = list.current?.children
      if (!films?.length) return
      const tall = window.innerHeight
      // The row that begins above a line may reach across it: one more counts.
      const stretch = (line: number) => Math.floor(Math.max(0, firstBelow(films, line) - 1) / STRETCH)
      const seen = [stretch(0), stretch(tall)]
      const want = [stretch(-NEAR), stretch(tall + NEAR)]
      const may = [stretch(-FAR), stretch(tall + FAR)]
      let [first, last] = now.current
      if (last < seen[0] || first > seen[1]) [first, last] = seen
      first = Math.max(may[0], Math.min(first, seen[0]))
      last = Math.min(may[1], Math.max(last, seen[1]))
      if (first === now.current[0] && last === now.current[1]) {
        if (last < want[1]) last++
        else if (first > want[0]) first--
      }
      if (first > want[0] || last < want[1]) soon()
      if (first === now.current[0] && last === now.current[1]) return
      now.current = [first, last]
      flushSync(() => setNear([first, last]))
    }
    const soon = () => {
      if (!frame) frame = requestAnimationFrame(look)
    }
    soon()
    window.addEventListener('scroll', soon, { passive: true })
    window.addEventListener('resize', soon)
    const size = new ResizeObserver(soon)
    size.observe(document.body)
    return () => {
      cancelAnimationFrame(frame)
      window.removeEventListener('scroll', soon)
      window.removeEventListener('resize', soon)
      size.disconnect()
    }
  }, [])

  useImperativeHandle(
    handle,
    () => ({
      films: () => list.current?.children,
      film(index) {
        if (index >= (list.current?.children.length || 0)) flushSync(() => setThere(Infinity))
        return list.current?.children[index]
      },
    }),
    [],
  )

  return (
    <ul className={className} ref={list}>
      {stretches.slice(0, there).map((s, i) => (
        <Stretch key={i} start={s.start} items={s.items} draw={draw} near={i >= near[0] && i <= near[1]} />
      ))}
    </ul>
  )
}

const Stretch = memo(function Stretch<T>({ start, items, draw, near }: { start: number; items: T[]; draw: Props<T>['draw']; near: boolean }) {
  return <Near.Provider value={near}>{items.map((it, i) => draw(it, start + i))}</Near.Provider>
}) as <T>(props: { start: number; items: T[]; draw: Props<T>['draw']; near: boolean }) => ReactNode
