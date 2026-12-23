import { useEffect, useRef, type ReactNode } from 'react'
import { CloseIcon, DeviceIcon, FilmsIcon, HelpIcon, HomeIcon, LeaveIcon, Mark, RefreshIcon, SettingsIcon, ShowsIcon } from './icons'

export type Place = 'home' | 'films' | 'shows'

// Nav is the way around the app: a bar at the bottom of a phone, where the
// thumb is, and a rail at the left of anything wider. It is the same four
// buttons in the same order everywhere.
export function Nav({
  place,
  films,
  shows,
  settingsOpen,
  onGo,
  onSettings,
}: {
  place: Place
  films?: number
  shows?: number
  settingsOpen: boolean
  onGo: (p: Place) => void
  onSettings: () => void
}) {
  const here = (p: Place) => (place === p && !settingsOpen ? ('page' as const) : undefined)
  const many = (n?: number) => (n === undefined ? null : <span className="many"> ({n})</span>)
  return (
    <nav className="nav" aria-label="Main">
      <div className="nav-brand">
        <Mark />
        <span>Local Media</span>
      </div>
      <button className="nav-item" aria-current={here('home')} onClick={() => onGo('home')}>
        <HomeIcon />
        <span className="nav-word">Home</span>
      </button>
      <button className="nav-item" aria-current={here('films')} onClick={() => onGo('films')}>
        <FilmsIcon />
        <span className="nav-word">Films{many(films)}</span>
      </button>
      <button className="nav-item" aria-current={here('shows')} onClick={() => onGo('shows')}>
        <ShowsIcon />
        <span className="nav-word">Shows{many(shows)}</span>
      </button>
      <button className="nav-item" data-nav="settings" aria-expanded={settingsOpen} onClick={onSettings}>
        <SettingsIcon />
        <span className="nav-word">Settings</span>
      </button>
    </nav>
  )
}

// Sheet is a page laid over the library: Settings, or the address for
// other devices. It is put away by its Close button, by Escape, by a press
// beside it, or by the keyboard moving on into the library behind it.
export function Sheet({ title, onClose, children }: { title: string; onClose: (refocus: boolean) => void; children: ReactNode }) {
  const heading = useRef<HTMLHeadingElement | null>(null)
  const close = useRef(onClose)
  close.current = onClose
  useEffect(() => {
    heading.current?.focus({ preventScroll: true })
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && close.current(true)
    const onFocus = (e: FocusEvent) => {
      if ((e.target as HTMLElement).closest?.('main')) close.current(false)
    }
    document.addEventListener('keydown', onKey)
    document.addEventListener('focusin', onFocus)
    return () => {
      document.removeEventListener('keydown', onKey)
      document.removeEventListener('focusin', onFocus)
    }
  }, [title])
  return (
    <>
      <div className="scrim" onClick={() => onClose(true)} />
      <section className="sheet" aria-labelledby="sheet-title">
        <div className="sheet-head">
          <h1 id="sheet-title" tabIndex={-1} ref={heading}>
            {title}
          </h1>
          <button className="quiet" onClick={() => onClose(true)}>
            <CloseIcon />
            Close
          </button>
        </div>
        {children}
      </section>
    </>
  )
}

export function Connect({ urls }: { urls: string[] }) {
  return (
    <div className="connect" data-testid="connect">
      {urls.length === 0 ? (
        <p className="say attention">No home network address was found. Is this PC connected to your Wi-Fi or network?</p>
      ) : (
        <ol className="steps">
          <li>
            <h2>Be on the same Wi-Fi</h2>
            <p className="dim">The phone, tablet or TV has to be on your home network, like this PC.</p>
          </li>
          <li>
            <h2>Scan the code, or type this address</h2>
            {urls.map((u) => (
              <p className="addr" key={u}>
                {u}
              </p>
            ))}
            <img className="qr" src="/api/connect/qr.png?i=0" alt="QR code for the address above" />
            <p className="dim">The phone's camera reads the code. The address goes into the browser.</p>
          </li>
          <li>
            <h2>Sign in</h2>
            <p className="dim">Use the same user name and password.</p>
          </li>
        </ol>
      )}
      <p className="say">
        On an iPhone, the Share button in Safari has "Add to Home Screen", which gives Local Media its own icon.
      </p>
    </div>
  )
}

// Tools are the jobs that are done now and then, each with a line saying
// what it is for.
export function Tools({ isOwner, onConnect, onScan, onSignOut }: { isOwner: boolean; onConnect: () => void; onScan: () => void; onSignOut: () => void }) {
  return (
    <div className="tools">
      <button className="tool" onClick={onConnect}>
        <DeviceIcon />
        <span>
          <b>Open on another device</b>
          <span className="dim">Watch on a phone, tablet or TV</span>
        </span>
      </button>
      {isOwner && (
        <button className="tool" onClick={onScan}>
          <RefreshIcon />
          <span>
            <b>Look for new files</b>
            <span className="dim">After copying films into your folder</span>
          </span>
        </button>
      )}
      {isOwner && (
        <a className="tool" href="/api/support-bundle" download>
          <HelpIcon />
          <span>
            <b>Export support bundle</b>
            <span className="dim">A file to send when you ask for help</span>
          </span>
        </a>
      )}
      <button className="tool" onClick={onSignOut}>
        <LeaveIcon />
        <span>
          <b>Sign out</b>
          <span className="dim">On this device only</span>
        </span>
      </button>
    </div>
  )
}
