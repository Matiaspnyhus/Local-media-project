import { useEffect, useRef, useState, type ReactNode } from 'react'
import type { Item, Show } from './api'

// The pieces every screen is drawn with: the mark, small signs, posters
// and the covers that stand in for them.

// The mark: two people in front of a lit screen.
export function Mark({ className = '' }: { className?: string }) {
  return (
    <svg className={'mark ' + className} viewBox="0 0 32 32" aria-hidden="true" focusable="false">
      <path
        fill="currentColor"
        d="M3.5 5h25A1.5 1.5 0 0 1 30 6.5v17a1.5 1.5 0 0 1-1.5 1.5H26c-.3-2.1-1.7-3.6-3.5-4.2a3.4 3.4 0 1 0-4.1 0c-1.1.4-2 1-2.6 1.9-.7-1.2-1.8-2.2-3.2-2.7a4 4 0 1 0-4.8 0C5.7 20.3 4.3 22.3 4 25h-.5A1.5 1.5 0 0 1 2 23.5v-17A1.5 1.5 0 0 1 3.5 5z"
      />
    </svg>
  )
}

const signs = {
  play: <path d="M5 3l9 5-9 5z" fill="currentColor" />,
  tick: <path d="M3 8.5l3.3 3.3L13 5" />,
  attention: <path d="M8 2.5l6 11H2zM8 6.5v3.2M8 11.6v.1" />,
  search: <path d="M7 2.5a4.5 4.5 0 1 1 0 9 4.5 4.5 0 0 1 0-9zM10.4 10.4L14 14" />,
  folder: <path d="M2 4h4l1.5 1.5H14V13H2z" />,
  open: <path d="M6 3.5L10.5 8 6 12.5" />,
  up: <path d="M8 13V3.5M4 7.5l4-4 4 4" />,
}
export function Sign({ name }: { name: keyof typeof signs }) {
  return (
    <svg className="sign" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinejoin="round" strokeLinecap="round" aria-hidden="true" focusable="false">
      {signs[name]}
    </svg>
  )
}

// Where a film's or an episode's picture comes from. An episode is shown
// with its show's poster.
export interface Picture {
  id: string
  title: string
  year?: number
  has: boolean | undefined // undefined: not known yet
}
export function pictureOf(it: Item, shows: Show[] | null): Picture {
  if (it.kind !== 'episode' || !it.showId) return { id: it.id, title: it.title, year: it.year, has: it.poster }
  const show = shows?.find((s) => s.id === it.showId)
  return { id: it.showId, title: it.showTitle || it.title, year: show?.year, has: shows ? !!show?.poster : undefined }
}

const TONES = 7
// The same title always gets the same colour, on every device.
function toneOf(title: string): number {
  let n = 7
  for (let i = 0; i < title.length; i++) n = (n * 31 + title.charCodeAt(i)) >>> 0
  return n % TONES
}

// A long title is set smaller, and so is a long word: it must fit on one line.
function fitOf(title: string): string {
  const word = Math.max(...title.split(/[\s-]+/).map((w) => w.length))
  if (title.length > 44 || word > 12) return ' longest'
  return title.length > 20 || word > 8 ? ' longer' : ''
}

const failed = new Set<string>() // pictures that did not load, so they are not asked for again

// Art is a poster, or, for a film that has none, a cover of the app's own:
// the title on a dim lit screen, seen over the heads of two people.
export function Art({ of, size, children }: { of: Picture; size: 'tile' | 'mini' | 'large'; children?: ReactNode }) {
  const [broken, setBroken] = useState(failed.has(of.id))
  useEffect(() => setBroken(failed.has(of.id)), [of.id])
  return (
    <span className={`art art-${size}`}>
      {of.has && !broken ? (
        <img
          src={`/api/items/${of.id}/poster`}
          alt=""
          loading="lazy"
          onError={() => {
            failed.add(of.id)
            setBroken(true)
          }}
        />
      ) : of.has === undefined ? null : (
        <span className={`cover tone-${toneOf(of.title)}${fitOf(of.title)}`} aria-hidden="true">
          {size !== 'mini' && (
            <>
              <span className="cover-title">{of.title}</span>
              {of.year ? <span className="cover-year">{of.year}</span> : null}
            </>
          )}
        </span>
      )}
      {children}
    </span>
  )
}

// Light is what a poster throws on the wall beside it.
export function Light({ of }: { of: Picture }) {
  const [broken, setBroken] = useState(failed.has(of.id))
  return (
    <span className="light" aria-hidden="true">
      {of.has && !broken ? (
        <img src={`/api/items/${of.id}/poster`} alt="" onError={() => setBroken(true)} />
      ) : of.has === undefined ? null : (
        <span className={`tone-${toneOf(of.title)}`} />
      )}
    </span>
  )
}

export function Progress({ it }: { it: Item }) {
  if (!(it.positionMs > 0 && it.durationMs > 0) || it.played) return null
  return (
    <span className="progress" aria-hidden="true">
      <span style={{ width: Math.min(100, (it.positionMs / it.durationMs) * 100) + '%' }} />
    </span>
  )
}

// A message. The sign says what sort it is, so that colour is not the only cue.
export function Message({ kind = 'info', children, ...rest }: { kind?: 'info' | 'attention' | 'error'; children: ReactNode; role?: string; id?: string; 'data-testid'?: string }) {
  return (
    <div className={`message ${kind}`} {...rest}>
      {kind !== 'info' && <Sign name="attention" />}
      <div>{children}</div>
    </div>
  )
}

// Scene is the room with the lights down: setup, sign-in, and the moments
// when there is nothing else to show.
export function Scene({ children, tall }: { children: ReactNode; tall?: boolean }) {
  return (
    <main className={tall ? 'scene tall' : 'scene'}>
      <div className="scene-body">{children}</div>
    </main>
  )
}

export const Loading = () => (
  <Scene>
    <div className="waiting" role="status">
      <Mark className="big" />
      <p>Loading…</p>
    </div>
  </Scene>
)

// useScreen is called by every screen but the library: it starts at the
// top, takes the keyboard to its heading and names the browser tab.
export function useScreen(title: string) {
  const heading = useRef<HTMLHeadingElement | null>(null)
  useEffect(() => {
    window.scrollTo(0, 0)
    heading.current?.focus({ preventScroll: true })
  }, [])
  useEffect(() => {
    document.title = title ? `${title} – Local Media` : 'Local Media'
    return () => {
      document.title = 'Local Media'
    }
  }, [title])
  return heading
}

// useNarrow: a phone, or a window as narrow as one.
export function useNarrow(): boolean {
  const q = '(max-width: 719px)'
  const [narrow, setNarrow] = useState(() => window.matchMedia(q).matches)
  useEffect(() => {
    const m = window.matchMedia(q)
    const on = () => setNarrow(m.matches)
    m.addEventListener('change', on)
    return () => m.removeEventListener('change', on)
  }, [])
  return narrow
}
