// The app's own drawings: its mark, the shelf of films on the first
// screens, and the bare shelf of a library with nothing in it.
import { useLayoutEffect, type ReactNode } from 'react'
import { Band, DRAWINGS, TONES } from './covers'

// A film in its case, with the disc half out, standing on the shelf. The
// same drawing is the icon of the page (public/icon.svg, and as a picture
// for the iPhone's home screen public/apple-touch-icon.png).
export function Mark() {
  return (
    <svg className="mark" viewBox="0 0 48 48" aria-hidden="true">
      <circle className="mark-disc" cx="31" cy="25.5" r="12.5" />
      <circle className="mark-hole" cx="32" cy="25.5" r="3.2" />
      <rect className="mark-case" x="6" y="6" width="21" height="32" rx="1.5" />
      <path className="mark-play" d="M12.5 15.5v13l10-6.5z" />
      <rect className="mark-board" x="2" y="38" width="44" height="4.5" rx="1" />
    </svg>
  )
}

export function Name() {
  return (
    <span className="name">
      <Mark />
      <span>Local Media</span>
    </span>
  )
}

// One film standing on the board of a drawing, 124 down from its top.
// It has no title there, so its picture is drawn larger.
function Film({ x, drawing, tone }: { x: number; drawing: number; tone: number }) {
  const t = TONES[tone]
  const { title, draw } = DRAWINGS[drawing]
  return (
    <svg x={x} y="37" width="58" height="87" viewBox="0 0 200 300">
      <path d="M0 0h200v300H0z" fill={t.bg} />
      <g transform={title === 'above' ? 'translate(-40 -120) scale(1.4)' : 'translate(-30 28) scale(1.3)'}>{draw(t)}</g>
      <Band t={t} />
    </svg>
  )
}

const Board = () => <rect className="scene-board" y="124" width="380" height="6" />

function Disc({ x }: { x: number }) {
  return (
    <g>
      <circle cx={x} cy="106" r="18" fill="#d9a43b" />
      <circle cx={x} cy="106" r="11.5" fill="none" stroke="#b57a22" strokeWidth="1.5" />
      <circle className="scene-hole" cx={x} cy="106" r="4.5" />
    </g>
  )
}

// A lit screen between the films, about to begin.
export function Scene() {
  return (
    <svg className="scene" viewBox="0 24 380 106" aria-hidden="true">
      <Film x={14} drawing={0} tone={4} />
      <Film x={78} drawing={13} tone={3} />
      <path className="scene-stand" d="M189 108h28v10h14v6h-56v-6h14z" />
      <rect className="scene-frame" x="144" y="30" width="118" height="78" rx="4" />
      <rect x="149" y="35" width="108" height="68" rx="1.5" fill="#fbe9c4" />
      <path d="M192 52v34l28-17z" fill="#862d52" />
      <Film x={270} drawing={8} tone={8} />
      <Disc x={350} />
      <Board />
    </svg>
  )
}

// A shelf with room on it.
export function BareShelf() {
  return (
    <svg className="scene" viewBox="0 24 380 106" aria-hidden="true">
      <Film x={24} drawing={1} tone={1} />
      <Disc x={102} />
      <g className="scene-gap">
        <rect x="150" y="38" width="57" height="85" rx="2" />
        <rect x="222" y="38" width="57" height="85" rx="2" />
        <rect x="294" y="38" width="57" height="85" rx="2" />
      </g>
      <Board />
    </svg>
  )
}

// The frame around everything that comes before the library.
export function Entrance({ wide, children }: { wide?: boolean; children: ReactNode }) {
  // (Whoever was signed out while a film was open is not in that film any more.)
  useLayoutEffect(() => {
    document.title = 'Local Media'
  }, [])
  return (
    <main className={wide ? 'entrance wide' : 'entrance'}>
      <Scene />
      <div className="entrance-card">
        {children}
      </div>
    </main>
  )
}
