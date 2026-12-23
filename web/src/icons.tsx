import type { ReactNode } from 'react'

// Every drawing in the app is made here, as lines in the page itself:
// nothing is fetched. They only ever stand beside words, so a screen
// reader skips them.
function Line({ children }: { children: ReactNode }) {
  return (
    <svg className="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" focusable="false">
      {children}
    </svg>
  )
}

export const HomeIcon = () => (
  <Line>
    <path d="M4 11l8-7 8 7v8a1.500 1.500 0 0 1-1.500 1.500h-13A1.500 1.500 0 0 1 4 19z" />
    <path d="M9.500 20v-5.500h5V20" />
  </Line>
)
export const FilmsIcon = () => (
  <Line>
    <rect x="3" y="5" width="18" height="14" rx="2.500" />
    <path d="M8 5v14M16 5v14M3 12h5M16 12h5" />
  </Line>
)
export const ShowsIcon = () => (
  <Line>
    <rect x="3" y="8" width="18" height="12" rx="2.500" />
    <path d="M8 3l4 5 4-5" />
  </Line>
)
export const SettingsIcon = () => (
  <Line>
    <path d="M4 7h9M19 7h1M4 17h1M11 17h9" />
    <circle cx="16" cy="7" r="2.700" />
    <circle cx="8" cy="17" r="2.700" />
  </Line>
)
export const SearchIcon = () => (
  <Line>
    <circle cx="11" cy="11" r="6.500" />
    <path d="M16 16l4.500 4.500" />
  </Line>
)
export const CloseIcon = () => (
  <Line>
    <path d="M6 6l12 12M18 6L6 18" />
  </Line>
)
export const TickIcon = () => (
  <Line>
    <path d="M5 12.500l4.500 4.500L19 7.500" />
  </Line>
)
export const FolderIcon = () => (
  <Line>
    <path d="M3 7a2 2 0 0 1 2-2h4l2.500 2.500H19a2 2 0 0 1 2 2V17a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z" />
  </Line>
)
export const NextIcon = () => (
  <Line>
    <path d="M9 5l7 7-7 7" />
  </Line>
)
export const DeviceIcon = () => (
  <Line>
    <rect x="3" y="4" width="13" height="10" rx="2" />
    <path d="M6 18h6" />
    <rect x="15" y="10" width="6" height="10.500" rx="1.700" />
  </Line>
)
export const RefreshIcon = () => (
  <Line>
    <path d="M19.500 12a7.500 7.500 0 1 1-2.300-5.400" />
    <path d="M20 3v4.500h-4.500" />
  </Line>
)
export const HelpIcon = () => (
  <Line>
    <path d="M12 3v11M8 10.500l4 4 4-4" />
    <path d="M4 16v2.500A1.500 1.500 0 0 0 5.500 20h13a1.500 1.500 0 0 0 1.500-1.500V16" />
  </Line>
)
export const LeaveIcon = () => (
  <Line>
    <path d="M14 4H6.500A1.500 1.500 0 0 0 5 5.500v13A1.500 1.500 0 0 0 6.500 20H14" />
    <path d="M10.500 12H20M16.500 8l4 4-4 4" />
  </Line>
)
export const WarnIcon = () => (
  <Line>
    <path d="M12 4l9 16H3z" />
    <path d="M12 10v4.500M12 17.300v.1" />
  </Line>
)
export const PlayIcon = () => (
  <svg className="icon" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" focusable="false">
    <path d="M7 4.800c0-1.100 1.200-1.800 2.100-1.200l10.700 7.200c.8.500.8 1.800 0 2.300L9.100 20.400C8.200 21 7 20.300 7 19.200z" />
  </svg>
)

// The app's own mark: a sofa seen from behind, in front of a lit screen.
export function Mark() {
  return (
    <svg className="mark" viewBox="0 0 64 64" aria-hidden="true" focusable="false">
      <rect x="11" y="8" width="42" height="29" rx="5" fill="#fff6e6" />
      <Sofa />
    </svg>
  )
}

// The sofa by itself, on the same 64 by 64 grid as the mark.
function Sofa() {
  return (
    <>
      <path d="M12 56v4M52 56v4" stroke="#b9627a" strokeWidth="4" strokeLinecap="round" />
      <rect x="12" y="28" width="40" height="27" rx="7" fill="#ffa3b5" stroke="#11291f" strokeWidth="2.500" />
      <path d="M32 29.500v24" stroke="#11291f" strokeWidth="2" />
      <rect x="4" y="36" width="13" height="21" rx="6" fill="#ffa3b5" stroke="#11291f" strokeWidth="2.500" />
      <rect x="47" y="36" width="13" height="21" rx="6" fill="#ffa3b5" stroke="#11291f" strokeWidth="2.500" />
    </>
  )
}

// The room: what stands under the first pages (setup, sign-in, an empty
// library). The page's own card is the screen the sofa looks at.
export function Room() {
  return (
    <svg className="room" viewBox="0 0 900 250" aria-hidden="true" focusable="false" preserveAspectRatio="xMidYMax meet">
      <rect x="-2000" y="206" width="4900" height="60" fill="#0b1c15" />
      <g fill="none" stroke="#5d8374" strokeWidth="7" strokeLinecap="round">
        <path d="M793 206V88" />
        <path d="M765 207h56" />
      </g>
      <path d="M765 88l13-50h30l13 50z" fill="#fff6e6" />
      <g fill="#35594c">
        <path d="M86 208l8-44h40l8 44z" />
        <path d="M112 168c-6-40-34-54-50-56 2 30 16 52 50 56zM116 166c-4-54 14-84 34-94 10 36-2 72-34 94zM118 168c10-26 34-38 54-36-8 24-26 36-54 36z" />
      </g>
      <path d="M262 214v20M638 214v20" stroke="#b9627a" strokeWidth="13" strokeLinecap="round" />
      <g fill="#ffa3b5" stroke="#11291f" strokeWidth="6">
        <rect x="244" y="96" width="412" height="124" rx="34" />
        <path d="M450 99v118" />
        <rect x="204" y="132" width="76" height="94" rx="32" />
        <rect x="620" y="132" width="76" height="94" rx="32" />
      </g>
    </svg>
  )
}
