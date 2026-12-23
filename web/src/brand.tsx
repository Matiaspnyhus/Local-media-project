// The app's own drawings: its mark, the shelf on the first screens, and
// the bare shelf of a library with nothing in it.
import { type ReactNode } from 'react'

// Two books upright and one leaning on them. The same drawing is the
// app's icon (public/icon.svg and apple-touch-icon.png).
export function Mark() {
  return (
    <svg className="mark" viewBox="0 0 48 48" aria-hidden="true">
      <rect className="mark-a" x="7" y="9" width="9" height="28" rx="1.5" />
      <rect className="mark-b" x="17.5" y="14" width="8" height="23" rx="1.5" />
      <path className="mark-c" d="M27.6 15.6l7.2-2.5a1.4 1.4 0 0 1 1.8.9l6.6 20.4a1.4 1.4 0 0 1-.9 1.7l-3 1h-3.6a1.4 1.4 0 0 1-1.3-1L26.8 17.3a1.4 1.4 0 0 1 .8-1.7z" />
      <rect className="mark-d" x="3" y="37" width="42" height="4" rx="1" />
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

// x, width, height, colour, kind of decoration
const SPINES: [number, number, number, string, number][] = [
  [30, 26, 104, '#2c5344', 1], [57, 18, 88, '#d9a43b', 2], [76, 30, 116, '#7a2d4d', 3], [107, 15, 96, '#e6d7b4', 0], [123, 22, 96, '#e6d7b4', 4],
  [146, 24, 108, '#34546f', 1],
  [236, 20, 98, '#a2482f', 2], [257, 28, 112, '#8ea37b', 3], [286, 17, 90, '#33293f', 1], [304, 24, 102, '#d9a43b', 4], [329, 19, 84, '#2c5344', 0],
]
const INK: Record<string, string> = { '#e6d7b4': '#7b3b2a', '#d9a43b': '#5f2a26', '#8ea37b': '#23382c' }

export function Spines() {
  return (
    <svg className="spines" viewBox="0 0 380 134" aria-hidden="true">
      {SPINES.map(([x, w, h, fill, kind]) => {
        const ink = INK[fill] || '#f0dfba'
        const top = 124 - h
        return (
          <g key={x} fill={ink}>
            <rect x={x} y={top} width={w} height={h} rx="2" fill={fill} />
            {kind === 1 && <path d={`M${x} ${top + 12}h${w}v3h-${w}zM${x} ${top + h - 18}h${w}v3h-${w}z`} />}
            {kind === 2 && <circle cx={x + w / 2} cy={top + 18} r={w * 0.24} />}
            {kind === 3 && <rect x={x + 5} y={top + 16} width={w - 10} height={h * 0.42} rx="1" />}
            {kind === 4 && <path d={`M${x + w / 2 - 1.5} ${top + 14}h3v${h - 40}h-3z`} />}
            <rect x={x} y={top} width="2.5" height={h} rx="1" fill="#000" opacity=".18" />
          </g>
        )
      })}
      <g transform="rotate(-17 202 124)">
        <rect x="202" y="20" width="22" height="104" rx="2" fill="#c98f4e" />
        <path d="M202 34h22v3h-22zM202 40h22v1.5h-22z" fill="#5f2a26" />
      </g>
      <rect className="spines-board" y="124" width="380" height="7" rx="1" />
      <rect className="spines-lip" y="131" width="380" height="3" rx="1" />
    </svg>
  )
}

// A shelf with room on it.
export function BareShelf() {
  return (
    <svg className="spines bare" viewBox="0 0 380 134" aria-hidden="true">
      <rect x="40" y="34" width="22" height="90" rx="2" fill="#7a2d4d" />
      <path d="M40 48h22v3h-22zM40 104h22v3h-22z" fill="#f0dfba" />
      <g transform="rotate(-15 84 124)">
        <rect x="84" y="42" width="18" height="82" rx="2" fill="#d9a43b" />
        <circle cx="93" cy="58" r="4.5" fill="#5f2a26" />
      </g>
      <g className="bare-gap">
        <rect x="150" y="36" width="60" height="88" rx="3" />
        <rect x="222" y="36" width="60" height="88" rx="3" />
        <rect x="294" y="36" width="60" height="88" rx="3" />
      </g>
      <rect className="spines-board" y="124" width="380" height="7" rx="1" />
      <rect className="spines-lip" y="131" width="380" height="3" rx="1" />
    </svg>
  )
}

// The frame around everything that comes before the library.
export function Entrance({ wide, children }: { wide?: boolean; children: ReactNode }) {
  return (
    <main className={wide ? 'entrance wide' : 'entrance'}>
      <Spines />
      <div className="entrance-card">
        {children}
      </div>
    </main>
  )
}
