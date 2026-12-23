import { useCallback, useEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from 'react'
import type { Item, Show } from './api'

export type Order = 'title' | 'year' | 'length'
export interface Group {
  key: string
  from: number // the place in the list of the first one
  count: number
}

// The server sorts titles without a leading The, A or An (sortTitle), so the
// letter a film stands under is found the same way.
function letter(title: string): string {
  const t = title.trim()
  const s = t.replace(/^(the|a|an) (?=.)/i, '')
  const c = s.charAt(0).toUpperCase()
  return c.toLowerCase() === c ? '#' : c
}
function lengthKey(ms: number): string {
  const m = ms / 60000
  if (!m) return '?'
  return m < 60 ? 'under 1 h' : m < 90 ? '1 h' : m < 120 ? '1½ h' : m < 150 ? '2 h' : '2½ h +'
}
const lengthOf = (x: Item | Show) => ('durationMs' in x ? x.durationMs : 0)

export function sorted<T extends Item | Show>(list: T[], order: Order): T[] {
  if (order === 'title') return list // as the server sent it
  const by = order === 'year' ? (x: T) => -(x.year || -9999) : (x: T) => lengthOf(x) || 1e12
  return list
    .map((x, i) => ({ x, i, n: by(x) }))
    .sort((a, b) => a.n - b.n || a.i - b.i)
    .map((e) => e.x)
}

export function groupsOf(list: (Item | Show)[], order: Order): Group[] {
  const out: Group[] = []
  list.forEach((x, i) => {
    const key = order === 'title' ? letter(x.title) : order === 'year' ? (x.year ? `${Math.floor(x.year / 10)}0s` : '?') : lengthKey(lengthOf(x))
    const last = out[out.length - 1]
    if (last && last.key === key) last.count++
    else out.push({ key, from: i, count: 1 })
  })
  return out
}

// Scale is the ruler above a long list: every letter (or decade, or length)
// that occurs, with a stroke as tall as there are films under it, and a
// needle at the place in view. Pressing or dragging along it goes there; for
// the keyboard it is one stop, moved with the arrow keys. The first card of
// each group carries the id "at-<n>".
export function Scale({ groups, label }: { groups: Group[]; label: string }) {
  const [now, setNow] = useState(0)
  const ruler = useRef<HTMLDivElement | null>(null)
  // After a jump the needle stays on what was picked, even where the page
  // is too short to bring it to the top, until the page is scrolled again.
  const held = useRef<{ i: number; y: number } | null>(null)

  const edge = () => {
    const bar = ruler.current?.closest('.toolbar') as HTMLElement | null
    return bar ? (parseFloat(getComputedStyle(bar).top) || 0) + bar.offsetHeight : 0
  }
  const look = useCallback(() => {
    if (held.current) {
      if (Math.abs(window.scrollY - held.current.y) < 3) return setNow(held.current.i)
      held.current = null
    }
    const top = edge() - 6
    let first = groups.length
    let left = Infinity
    for (let i = 0; i < groups.length; i++) {
      const r = document.getElementById('at-' + i)?.getBoundingClientRect()
      if (!r) return
      left = Math.min(left, r.left)
      if (r.top >= top) {
        // A group that starts further along the row: the row still begins
        // with the one before it.
        first = r.left > left + 4 ? i - 1 : i
        break
      }
    }
    setNow(Math.max(0, Math.min(groups.length - 1, first === groups.length ? first - 1 : first)))
  }, [groups])

  useEffect(() => {
    let frame = 0
    const later = () => {
      if (!frame)
        frame = requestAnimationFrame(() => {
          frame = 0
          look()
        })
    }
    look()
    window.addEventListener('scroll', later, { passive: true })
    window.addEventListener('resize', later)
    return () => {
      cancelAnimationFrame(frame)
      window.removeEventListener('scroll', later)
      window.removeEventListener('resize', later)
    }
  }, [look])

  // The sign on the first card of the group in view is lit too.
  useEffect(() => {
    const el = document.getElementById('at-' + now)
    el?.classList.add('lit')
    return () => el?.classList.remove('lit')
  }, [now, groups])

  const goTo = (i: number) => {
    const to = Math.max(0, Math.min(groups.length - 1, i))
    const el = document.getElementById('at-' + to)
    if (!el) return
    window.scrollTo(0, window.scrollY + el.getBoundingClientRect().top - edge() - 4)
    held.current = { i: to, y: window.scrollY }
    setNow(to)
  }
  const point = (e: PointerEvent<HTMLDivElement>) => {
    const r = e.currentTarget.getBoundingClientRect()
    const i = Math.floor(((e.clientX - r.left) / r.width) * groups.length)
    if (!held.current || held.current.i !== Math.max(0, Math.min(groups.length - 1, i))) goTo(i)
  }
  const key = (e: KeyboardEvent) => {
    const step: Record<string, number> = { ArrowRight: now + 1, ArrowDown: now + 1, ArrowLeft: now - 1, ArrowUp: now - 1, Home: 0, End: groups.length - 1 }
    if (!(e.key in step)) return
    e.preventDefault()
    goTo(step[e.key])
  }
  const most = Math.max(...groups.map((g) => g.count))
  const g = groups[Math.min(now, groups.length - 1)]
  return (
    <div
      ref={ruler}
      className="scale"
      role="slider"
      tabIndex={0}
      aria-label={label}
      aria-valuemin={1}
      aria-valuemax={groups.length}
      aria-valuenow={now + 1}
      aria-valuetext={`${g.key}: ${g.count}`}
      onKeyDown={key}
      onPointerDown={(e) => {
        if (e.button) return
        e.currentTarget.setPointerCapture(e.pointerId)
        point(e)
      }}
      onPointerMove={(e) => e.currentTarget.hasPointerCapture(e.pointerId) && point(e)}
    >
      {groups.map((x, i) => (
        <span key={i} className={i === now ? 'stop lit' : 'stop'}>
          <span>{x.key}</span>
          <i style={{ height: `${0.2 + 0.5 * (x.count / most)}rem` }} />
        </span>
      ))}
    </div>
  )
}
